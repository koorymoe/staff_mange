package payroll

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/finance"
	"alamani/internal/apps/purchasing"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

// ═══ المرحلة ب: ٧.٥ / ٧.١٠–٧.١٥ ═══

// bounds حدود شهر m بتوقيت بغداد.
func bounds(m time.Time) (time.Time, time.Time) {
	f := time.Date(m.Year(), m.Month(), 1, 0, 0, 0, 0, clock.Baghdad)
	return f, f.AddDate(0, 1, 0)
}

func daysIn(m time.Time) int { return m.AddDate(0, 1, -1).Day() }

type Config struct {
	MarginPct   float64    `json:"marginPct"`
	LeaderPct   float64    `json:"leaderPct"`
	TechPct     float64    `json:"techPct"`
	NoLeaderPct float64    `json:"noLeaderPct"`
	UpdatedBy   *string    `json:"updatedBy"`
	UpdatedAt   *time.Time `json:"updatedAt"`
}

func (s *Service) Config(ctx context.Context) (Config, error) {
	var c Config
	err := s.DB.QueryRowContext(ctx, `SELECT c.margin_pct::float8, c.leader_pct::float8, c.tech_pct::float8, c.noleader_pct::float8, a.display_name, c.updated_at
		FROM payroll_config c LEFT JOIN accounts a ON a.id = c.updated_by`).Scan(&c.MarginPct, &c.LeaderPct, &c.TechPct, &c.NoLeaderPct, &c.UpdatedBy, &c.UpdatedAt)
	return c, err
}

func pctOK(v float64, max float64) bool { return !math.IsNaN(v) && v >= 0 && v <= max }

// SetMargin (٧.١٤) نسبة ربح الشركة بالهدف.
func (s *Service) SetMargin(ctx context.Context, by core.Actor, pct float64) error {
	if !pctOK(pct, 500) {
		return uerr{Msg: "النسبة من 0 لـ500"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE payroll_config SET margin_pct = $1, updated_by = $2, updated_at = now()`, pct, by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, "payroll_config", "margin", map[string]any{"marginPct": pct}, "")
	})
}

type SplitIn struct {
	LeaderPct   float64 `json:"leaderPct"`
	TechPct     float64 `json:"techPct"`
	NoLeaderPct float64 `json:"noLeaderPct"`
}

// SetSplit (٧.١١) «توزيع الفلوس».
func (s *Service) SetSplit(ctx context.Context, by core.Actor, in SplitIn) error {
	if !pctOK(in.LeaderPct, 100) || !pctOK(in.TechPct, 100) || !pctOK(in.NoLeaderPct, 100) || in.LeaderPct+in.TechPct > 100 {
		return uerr{Msg: "كل نسبة من 0 لـ100، والليدر + الفنيين ما يعبرون 100"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE payroll_config SET leader_pct = $1, tech_pct = $2, noleader_pct = $3, updated_by = $4, updated_at = now()`,
			in.LeaderPct, in.TechPct, in.NoLeaderPct, by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, "payroll_config", "split", in, "")
	})
}

// ── ٧.١١ «الفلوس اللي دخّلها» ──

type BroughtRow struct {
	Amount int64 `json:"amount"`
	Jobs   int   `json:"jobs"`
}

// Brought الدالة الوحيدة (التقييم بعدين يستعملها): المستلم من الحجوزات المعتمدة ودفعات آجلها، على كادر الحجز بنسب التوزيع.
// الليدر نسبته · الفنيين يتقاسمون نسبتهم · بلا ليدر الفنيين يتقاسمون نسبة «بلا ليدر». ليدر بلا فنيين ياخذ نسبته بس.
func Brought(ctx context.Context, q querier, from, to time.Time, c Config) (map[string]BroughtRow, error) {
	rows, err := q.QueryContext(ctx, `WITH money AS (
			SELECT a.booking_id, a.received::float8 AS n FROM booking_audits a WHERE `+finance.ApprovedNow("a")+` AND a.received > 0 AND a.approved_at >= $1 AND a.approved_at < $2
			UNION ALL
			SELECT c.booking_id, p.amount::float8 FROM credit_payments p JOIN credits c ON c.id = p.credit_id
			WHERE p.status = 'active' AND p.paid_on >= $3::date AND p.paid_on < $4::date
		), crew AS (
			SELECT DISTINCT k.booking_id, k.account_id, k.role FROM booking_crew k WHERE k.removed_at IS NULL AND k.booking_id IN (SELECT booking_id FROM money)
		), cnt AS (
			SELECT booking_id, bool_or(role = 'leader') AS has_lead, count(*) FILTER (WHERE role = 'helper') AS techs FROM crew GROUP BY 1
		)
		SELECT c.account_id, round(sum(m.n * CASE WHEN c.role = 'leader' THEN $5::float8 WHEN k.has_lead THEN $6::float8 / k.techs ELSE $7::float8 / k.techs END / 100.0))::bigint,
			count(DISTINCT m.booking_id)::int
		FROM money m JOIN crew c ON c.booking_id = m.booking_id JOIN cnt k ON k.booking_id = m.booking_id GROUP BY 1`,
		from, to, from.Format("2006-01-02"), to.Format("2006-01-02"), c.LeaderPct, c.TechPct, c.NoLeaderPct)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]BroughtRow{}
	for rows.Next() {
		var id string
		var r BroughtRow
		if err := rows.Scan(&id, &r.Amount, &r.Jobs); err != nil {
			return nil, err
		}
		out[id] = r
	}
	return out, rows.Err()
}

// ── ٧.١٣ التصنيف ──

type Profile struct {
	AccountID    string  `json:"accountId"`
	Name         string  `json:"name"`
	Salary       int64   `json:"salary"`
	Kind         string  `json:"kind"`
	Shift        *string `json:"shift"`
	HoursPerDay  float64 `json:"hoursPerDay"`
	DaysPerMonth float64 `json:"daysPerMonth"`
	DailyTarget  *int64  `json:"dailyTarget"`
	Suggested    bool    `json:"suggested"` // ما محدد — مقترح من المنصب
}

var ProfileAr = map[string]string{"earner": "يدخّل فلوس", "admin": "إداري", "booking_admin": "إداري حجوزات"}

// profiles الموظفين اللي إلهم راتب بشهر m ويا تصنيفهم (الافتراضي من المنصب: الفني والليدر يدخّلون، الباقي إداري).
func profiles(ctx context.Context, q querier, m time.Time) ([]Profile, error) {
	rows, err := q.QueryContext(ctx, `SELECT a.id, a.display_name, ps.amount, p.kind, p.shift, p.hours_per_day::float8, p.days_per_month::float8, p.daily_target,
		EXISTS (SELECT 1 FROM org_position_assignments x JOIN org_positions op ON op.id = x.position_id
			WHERE x.account_id = a.id AND x.active AND x.start_date <= $2 AND (x.end_date IS NULL OR x.end_date >= $1) AND op.kind_code IN ('technician','team_leader'))
		FROM accounts a JOIN payroll_salaries ps ON ps.account_id = a.id AND ps.valid_from <= $1 AND (ps.valid_to IS NULL OR ps.valid_to >= $1)
		LEFT JOIN payroll_profiles p ON p.account_id = a.id
		WHERE a.kind = 'staff' AND NOT a.is_owner ORDER BY a.display_name, a.id`, m, m.AddDate(0, 1, -1))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Profile{}
	for rows.Next() {
		var p Profile
		var kind sql.NullString
		var hours, days sql.NullFloat64
		var field bool
		if err := rows.Scan(&p.AccountID, &p.Name, &p.Salary, &kind, &p.Shift, &hours, &days, &p.DailyTarget, &field); err != nil {
			return nil, err
		}
		p.Kind, p.HoursPerDay, p.DaysPerMonth = kind.String, hours.Float64, days.Float64
		if !kind.Valid {
			p.Suggested, p.Kind, p.HoursPerDay, p.DaysPerMonth = true, "admin", 8, 26
			if field {
				p.Kind = "earner"
			}
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

type ProfileIn struct {
	Kind         string  `json:"kind"`
	Shift        string  `json:"shift"`
	HoursPerDay  float64 `json:"hoursPerDay"`
	DaysPerMonth float64 `json:"daysPerMonth"`
	DailyTarget  int64   `json:"dailyTarget"` // صفر = الحساب التلقائي
}

func (s *Service) SetProfile(ctx context.Context, by core.Actor, account string, in ProfileIn) error {
	if _, err := staff(ctx, s.DB, account); err != nil {
		return err
	}
	if _, ok := ProfileAr[in.Kind]; !ok {
		return uerr{Msg: "النوع: يدخّل فلوس، إداري، أو إداري حجوزات"}
	}
	var shift, daily any
	switch in.Shift {
	case "":
	case "morning", "evening":
		shift = in.Shift
	default:
		return uerr{Msg: "الشفت صباحي أو مسائي"}
	}
	if in.HoursPerDay < 1 || in.HoursPerDay > 16 || in.DaysPerMonth < 1 || in.DaysPerMonth > 31 {
		return uerr{Msg: "ساعات اليوم من 1 لـ16، وأيام الشهر من 1 لـ31"}
	}
	if in.DailyTarget < 0 {
		return uerr{Msg: "الهدف اليومي غلط"}
	}
	if in.DailyTarget > 0 {
		daily = in.DailyTarget
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO payroll_profiles (account_id, kind, shift, hours_per_day, days_per_month, daily_target, updated_by) VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (account_id) DO UPDATE SET kind = $2, shift = $3, hours_per_day = $4, days_per_month = $5, daily_target = $6, updated_by = $7, updated_at = now()`,
			account, in.Kind, shift, in.HoursPerDay, in.DaysPerMonth, daily, by.ID); err != nil {
			return err
		}
		return record(ctx, tx, by, "payroll_profile", account, map[string]any{"kind": in.Kind, "shift": in.Shift}, "")
	})
}

// ── أيام التوقف والمصاريف الثابتة ──

type Downtime struct {
	ID         string     `json:"id"`
	From       string     `json:"from"`
	To         string     `json:"to"`
	Reason     string     `json:"reason"`
	By         string     `json:"by"`
	StoppedAt  *time.Time `json:"stoppedAt"`
	StopReason *string    `json:"stopReason"`
}

func (s *Service) Downtimes(ctx context.Context) ([]Downtime, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT d.id, d.start_date, d.end_date, d.reason, a.display_name, d.stopped_at, d.stop_reason FROM payroll_downtime d JOIN accounts a ON a.id = d.created_by ORDER BY d.start_date DESC LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Downtime{}
	for rows.Next() {
		var d Downtime
		var f, t time.Time
		if err := rows.Scan(&d.ID, &f, &t, &d.Reason, &d.By, &d.StoppedAt, &d.StopReason); err != nil {
			return nil, err
		}
		d.From, d.To = clock.Format(f), clock.Format(t)
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Service) AddDowntime(ctx context.Context, by core.Actor, from, to, reason string) (string, error) {
	f, err1 := clock.ParseDay(from)
	t, err2 := clock.ParseDay(to)
	if err1 != nil || err2 != nil || t.Before(f) {
		return "", uerr{Msg: "الفترة غلط"}
	}
	reason, err := reasonOK(reason)
	if err != nil {
		return "", err
	}
	var id string
	err = s.tx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `INSERT INTO payroll_downtime (start_date, end_date, reason, created_by) VALUES ($1, $2, $3, $4) RETURNING id`, f, t, reason, by.ID).Scan(&id); err != nil {
			return err
		}
		return record(ctx, tx, by, "payroll_downtime", id, map[string]any{"from": from, "to": to}, reason)
	})
	return id, err
}

func (s *Service) StopDowntime(ctx context.Context, by core.Actor, id, reason string) error {
	reason, err := reasonOK(reason)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE payroll_downtime SET stopped_at = now(), stopped_by = $2, stop_reason = $3 WHERE id::text = $1 AND stopped_at IS NULL`, id, by.ID, reason)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return httpx.NotFound{Msg: "الفترة مو موجودة أو موقوفة"}
		}
		return record(ctx, tx, by, "payroll_downtime", id, map[string]any{"stopped": true}, reason)
	})
}

// downtimeDays أيام التوقف (اتحاد الفترات الفعالة) اللي تطيح بشهر m.
func downtimeDays(ctx context.Context, q querier, m time.Time) (int, error) {
	end := m.AddDate(0, 1, -1)
	rows, err := q.QueryContext(ctx, `SELECT start_date, end_date FROM payroll_downtime WHERE stopped_at IS NULL AND start_date <= $2 AND end_date >= $1`, m, end)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	days := map[int]bool{}
	for rows.Next() {
		var f, t time.Time
		if err := rows.Scan(&f, &t); err != nil {
			return 0, err
		}
		for d := f; !d.After(t); d = d.AddDate(0, 0, 1) {
			if !d.Before(m) && !d.After(end) {
				days[d.Day()] = true
			}
		}
	}
	return len(days), rows.Err()
}

type FixedCost struct {
	ID     string    `json:"id"`
	Name   string    `json:"nameAr"`
	Amount int64     `json:"amount"`
	From   string    `json:"from"`
	To     *string   `json:"to"`
	Reason string    `json:"reason"`
	By     string    `json:"by"`
	At     time.Time `json:"at"`
}

func (s *Service) FixedCosts(ctx context.Context) ([]FixedCost, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT f.id, f.name_ar, f.amount, f.valid_from, f.valid_to, f.reason, a.display_name, f.created_at
		FROM payroll_fixed_costs f JOIN accounts a ON a.id = f.created_by ORDER BY f.valid_to IS NOT NULL, f.name_ar, f.valid_from DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FixedCost{}
	for rows.Next() {
		var x FixedCost
		var f time.Time
		var t sql.NullTime
		if err := rows.Scan(&x.ID, &x.Name, &x.Amount, &f, &t, &x.Reason, &x.By, &x.At); err != nil {
			return nil, err
		}
		x.From = fmtMonth(f)
		if t.Valid {
			v := fmtMonth(t.Time)
			x.To = &v
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

type FixedIn struct {
	NameAr string `json:"nameAr"`
	Amount int64  `json:"amount"`
	From   string `json:"from"`
	Reason string `json:"reason"`
}

func (s *Service) AddFixedCost(ctx context.Context, by core.Actor, in FixedIn) (string, error) {
	in.NameAr = strings.Join(strings.Fields(in.NameAr), " ")
	if l := utf8.RuneCountInString(in.NameAr); l < 2 || l > 80 {
		return "", uerr{Msg: "اكتب اسم المصروف"}
	}
	if in.Amount <= 0 || in.Amount > MaxCost { // C52: سقف حتى المجموع ما يفيض
		return "", uerr{Msg: "المبلغ أكبر من صفر ومعقول"}
	}
	from, err := parseMonth(in.From)
	if err != nil {
		return "", err
	}
	if in.Reason, err = reasonOK(in.Reason); err != nil {
		return "", err
	}
	var id string
	err = s.tx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `INSERT INTO payroll_fixed_costs (name_ar, amount, valid_from, reason, created_by) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			in.NameAr, in.Amount, from, in.Reason, by.ID).Scan(&id); err != nil {
			return err
		}
		return record(ctx, tx, by, "payroll_fixed_cost", id, map[string]any{"name": in.NameAr, "from": in.From}, in.Reason)
	})
	return id, err
}

// StopFixedCost يوقفه بآخر شهر last (ما يتعدل — الجديد يتسجل لحاله).
func (s *Service) StopFixedCost(ctx context.Context, by core.Actor, id, last string) error {
	m, err := parseMonth(last)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE payroll_fixed_costs SET valid_to = $2 WHERE id::text = $1 AND valid_to IS NULL AND valid_from <= $2`, id, m.AddDate(0, 1, -1))
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return uerr{Msg: "المصروف موقوف، أو الشهر قبل بدايته"}
		}
		return record(ctx, tx, by, "payroll_fixed_cost", id, map[string]any{"last": last}, "")
	})
}

func fixedOf(ctx context.Context, q querier, m time.Time) (int64, error) {
	var v int64
	err := q.QueryRowContext(ctx, `SELECT COALESCE(sum(amount), 0) FROM payroll_fixed_costs WHERE valid_from <= $1 AND (valid_to IS NULL OR valid_to >= $1)`, m).Scan(&v)
	return v, err
}

// ── ٧.١٠ الأهداف ──

type Target struct {
	Profile
	KindAr      string  `json:"kindAr"`
	LeaveDays   float64 `json:"leaveDays"`
	WorkDays    float64 `json:"workDays"`
	Overhead    int64   `json:"overhead"`   // حصته من رواتب الإداريين ومصاريف الشهر
	ShiftShare  int64   `json:"shiftShare"` // حصته من إداريي حجوزات شفته
	Target      int64   `json:"target"`
	Daily       int64   `json:"daily"`
	Hourly      int64   `json:"hourly"`
	Manual      bool    `json:"manual"`
	Brought     int64   `json:"brought"`
	Jobs        int     `json:"jobs"`
	Pct         float64 `json:"pct"`
	Remaining   int64   `json:"remaining"`
	Forecast    int64   `json:"forecast"`
	DailyNeeded int64   `json:"dailyNeeded"`
}

type Targets struct {
	Month        string    `json:"month"`
	MarginPct    float64   `json:"marginPct"`
	DowntimeDays int       `json:"downtimeDays"`
	Elapsed      float64   `json:"elapsed"` // كم مضى من الشهر (0–1)
	Finance      int64     `json:"finance"` // مصاريف الشهر اللي فات من الأموال (٧.١٤)
	Fixed        int64     `json:"fixed"`   // المصاريف الثابتة لهالشهر
	AdminSal     int64     `json:"adminSalaries"`
	Pool         int64     `json:"pool"` // المجموع اللي يتوزع
	Earners      []Target  `json:"earners"`
	Others       []Profile `json:"others"` // الإداريين (ما إلهم هدف)
	TotalTarget  int64     `json:"totalTarget"`
	TotalBrought int64     `json:"totalBrought"`
}

// Targets (٧.١٠) نفس حساب القديم: أيام شغله = أيامه − إجازاته − التوقف (بنسبة أيامه) · وزنه = راتبه × ساعاته
// · هدفه = (راتبه + حصته بالوزن من [رواتب الإداريين + مصاريف الشهر] + حصته من إداريي حجوزات شفته) × (1 + نسبة الربح).
func (s *Service) Targets(ctx context.Context, month string) (Targets, error) {
	m, err := parseMonth(month)
	if err != nil {
		return Targets{}, err
	}
	return s.targets(ctx, m)
}

func (s *Service) targets(ctx context.Context, m time.Time) (Targets, error) {
	out := Targets{Month: fmtMonth(m), Earners: []Target{}, Others: []Profile{}}
	cfg, err := s.Config(ctx)
	if err != nil {
		return out, err
	}
	out.MarginPct = cfg.MarginPct
	ps, err := profiles(ctx, s.DB, m)
	if err != nil {
		return out, err
	}
	if out.DowntimeDays, err = downtimeDays(ctx, s.DB, m); err != nil {
		return out, err
	}
	pf, pt := bounds(m.AddDate(0, -1, 0))
	c, err := finance.CostsOf(ctx, s.DB, pf, pt)
	if err != nil {
		return out, err
	}
	out.Finance = c.Expenses + c.Vouchers + c.Petty
	if out.Fixed, err = fixedOf(ctx, s.DB, m); err != nil {
		return out, err
	}
	from, to := bounds(m)
	brought, err := Brought(ctx, s.DB, from, to, cfg)
	if err != nil {
		return out, err
	}
	now := s.now()
	switch {
	case !now.Before(to):
		out.Elapsed = 1
	case now.After(from):
		out.Elapsed = now.Sub(from).Seconds() / to.Sub(from).Seconds()
	}
	dim := float64(daysIn(m))
	pool := float64(out.Finance + out.Fixed)
	shiftPool := map[string]float64{}
	for _, p := range ps {
		switch {
		case p.Kind == "earner":
			continue
		case p.Kind == "booking_admin" && p.Shift != nil:
			shiftPool[*p.Shift] += float64(p.Salary)
		default:
			pool += float64(p.Salary)
			out.AdminSal += p.Salary
		}
		out.Others = append(out.Others, p)
	}
	type row struct {
		t Target
		w float64
	}
	var rows []row
	var wAll float64
	wShift := map[string]float64{}
	for _, p := range ps {
		if p.Kind != "earner" {
			continue
		}
		leave, err := leaveDays(ctx, s.DB, p.AccountID, m, false)
		if err != nil {
			return out, err
		}
		dt := float64(out.DowntimeDays) * p.DaysPerMonth / dim
		wd := math.Max(1, p.DaysPerMonth-leave-dt)
		w := float64(p.Salary) * p.HoursPerDay * wd
		wAll += w
		if p.Shift != nil {
			wShift[*p.Shift] += w
		}
		rows = append(rows, row{t: Target{Profile: p, KindAr: ProfileAr[p.Kind], LeaveDays: math.Round(leave*100) / 100, WorkDays: math.Round(wd*10) / 10}, w: w})
	}
	// شفت بيه إداري حجوزات وماكو بيه أحد يدخّل ← راتبه يتوزع على الكل
	for sh, v := range shiftPool {
		if wShift[sh] == 0 {
			pool += v
			out.AdminSal += int64(v)
			delete(shiftPool, sh)
		}
	}
	out.Pool = int64(math.Round(pool))
	for _, r := range rows {
		t := r.t
		var over, share float64
		if wAll > 0 {
			over = pool * r.w / wAll
		}
		if t.Shift != nil && wShift[*t.Shift] > 0 {
			share = shiftPool[*t.Shift] * r.w / wShift[*t.Shift]
		}
		t.Overhead, t.ShiftShare = int64(math.Round(over)), int64(math.Round(share))
		t.Target = int64(math.Round((float64(t.Salary) + over + share) * (1 + cfg.MarginPct/100)))
		t.Daily = int64(math.Round(float64(t.Target) / t.WorkDays))
		if t.DailyTarget != nil { // الهدف اليومي اليدوي يغلب
			t.Daily, t.Target, t.Manual = *t.DailyTarget, int64(math.Round(float64(*t.DailyTarget)*t.WorkDays)), true
		}
		t.Hourly = int64(math.Round(float64(t.Daily) / t.HoursPerDay))
		b := brought[t.AccountID]
		t.Brought, t.Jobs = b.Amount, b.Jobs
		if t.Target > 0 {
			t.Pct = math.Round(float64(t.Brought)*1000/float64(t.Target)) / 10
		}
		t.Remaining = max(0, t.Target-t.Brought)
		if out.Elapsed > 0 {
			t.Forecast = int64(math.Round(float64(t.Brought) / out.Elapsed))
		}
		if left := t.WorkDays * (1 - out.Elapsed); left >= 1 {
			t.DailyNeeded = int64(math.Round(float64(t.Remaining) / left))
		} else {
			t.DailyNeeded = t.Remaining
		}
		out.TotalTarget += t.Target
		out.TotalBrought += t.Brought
		out.Earners = append(out.Earners, t)
	}
	return out, nil
}

// ── ٧.١٥ «هدفي والفريق» — بلا أسماء ولا مبالغ الغير ──

// MineTarget هدف الموظف نفسه: الراتب والحصص null (للمالك بس) — مو صفر (مراجعة الهجوم L1).
type MineTarget struct {
	Target
	Salary     *int64 `json:"salary"`
	Overhead   *int64 `json:"overhead"`
	ShiftShare *int64 `json:"shiftShare"`
}

type MyTarget struct {
	Month   string      `json:"month"`
	Earner  bool        `json:"earner"`
	Mine    *MineTarget `json:"mine,omitempty"`
	TeamPct *float64    `json:"teamPct"` // مجموع اللي دخّلوه ÷ مجموع الأهداف — null بالفريق الصغير
	Rank    int         `json:"rank"`
	Of      int         `json:"of"`
	Pcts    []float64   `json:"pcts"` // نسب الكل من الأعلى — بلا أسماء
}

func (s *Service) MyTarget(ctx context.Context, by core.Actor, month string) (MyTarget, error) {
	m := s.thisMonth()
	if month != "" {
		var err error
		if m, err = parseMonth(month); err != nil {
			return MyTarget{}, err
		}
	}
	ts, err := s.targets(ctx, m)
	if err != nil {
		return MyTarget{}, err
	}
	out := MyTarget{Month: ts.Month, Pcts: []float64{}, Of: len(ts.Earners)}
	if ts.TotalTarget > 0 {
		v := math.Round(float64(ts.TotalBrought)*1000/float64(ts.TotalTarget)) / 10
		out.TeamPct = &v
	}
	sorted := append([]Target(nil), ts.Earners...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Pct > sorted[j].Pct })
	for i, t := range sorted {
		out.Pcts = append(out.Pcts, t.Pct)
		if t.AccountID == by.ID {
			mine := MineTarget{Target: t} // الراتب والحصص للمالك — الهدف يكفي (null مو صفر)
			out.Mine, out.Earner, out.Rank = &mine, true, i+1
		}
	}
	if len(ts.Earners) < 3 { // فريق صغير: النسبة الكلية ونسب الزملاء تكشف مبالغهم (٧.١٥ «بلا مبالغ»)
		out.TeamPct, out.Pcts = nil, []float64{}
	}
	return out, nil
}

// ── ٧.١٢ صافي ربح الشركة ──

type Profit struct {
	Month           string `json:"month"`
	Bookings        int64  `json:"bookings"`
	Credit          int64  `json:"credit"`
	Projects        int64  `json:"projects"`
	Revenue         int64  `json:"revenue"`
	Salaries        int64  `json:"salaries"`     // إجمالي الكشف (قبل قسط السلفة)
	SalaryStatus    string `json:"salaryStatus"` // locked · draft · estimate
	Expenses        int64  `json:"expenses"`
	Vouchers        int64  `json:"vouchers"`
	ProjectVouchers int64  `json:"projectVouchers"`
	Petty           int64  `json:"petty"`
	Purchases       int64  `json:"purchases"`
	Fixed           int64  `json:"fixed"`
	Costs           int64  `json:"costs"`
	Net             int64  `json:"net"`
}

func (s *Service) Profit(ctx context.Context, month string) (Profit, error) {
	m, err := parseMonth(month)
	if err != nil {
		return Profit{}, err
	}
	p := Profit{Month: fmtMonth(m)}
	from, to := bounds(m)
	if p.Bookings, p.Credit, p.Projects, err = finance.RevenueOf(ctx, s.DB, from, to); err != nil {
		return p, err
	}
	p.Revenue = p.Bookings + p.Credit + p.Projects
	r, err := s.runOf(ctx, s.DB, m)
	if err != nil {
		return p, err
	}
	if r != nil {
		p.SalaryStatus = r.Status
		err = s.DB.QueryRowContext(ctx, `SELECT COALESCE(sum(net + advance), 0) FROM payroll_slips WHERE run_id = $1`, r.ID).Scan(&p.Salaries)
	} else {
		p.SalaryStatus = "estimate"
		var slips []Slip
		if slips, err = s.compute(ctx, s.DB, m); err == nil {
			for _, x := range slips {
				p.Salaries += x.Net + x.Advance
			}
		}
	}
	if err != nil {
		return p, err
	}
	c, err := finance.CostsOf(ctx, s.DB, from, to)
	if err != nil {
		return p, err
	}
	p.Expenses, p.Vouchers, p.ProjectVouchers, p.Petty = c.Expenses, c.Vouchers, c.ProjectVouchers, c.Petty
	if p.Purchases, err = purchasing.SpendOf(ctx, s.DB, from, to); err != nil {
		return p, err
	}
	if p.Fixed, err = fixedOf(ctx, s.DB, m); err != nil {
		return p, err
	}
	p.Costs = p.Salaries + p.Expenses + p.Vouchers + p.ProjectVouchers + p.Petty + p.Purchases + p.Fixed
	p.Net = p.Revenue - p.Costs
	return p, nil
}

// ── ٧.١ المحاسب: مجموع الرواتب بلا أسماء ──

type Totals struct {
	Month  string `json:"month"`
	Status string `json:"status"` // none · estimate · draft · locked
	People *int   `json:"people"` // null بلا كشف ولا رواتب — مو صفر (مراجعة الهجوم L1)
	Gross  *int64 `json:"gross"`
	Net    *int64 `json:"net"`
}

func (s *Service) Totals(ctx context.Context, month string) (Totals, error) {
	m, err := parseMonth(month)
	if err != nil {
		return Totals{}, err
	}
	t := Totals{Month: fmtMonth(m), Status: "none"}
	var people int
	var gross, net int64
	err = s.DB.QueryRowContext(ctx, `SELECT r.status, count(sl.id), COALESCE(sum(sl.net + sl.advance), 0), COALESCE(sum(sl.net), 0)
		FROM payroll_runs r LEFT JOIN payroll_slips sl ON sl.run_id = r.id WHERE r.month = $1 GROUP BY r.status`, m).Scan(&t.Status, &people, &gross, &net)
	if errors.Is(err, sql.ErrNoRows) {
		// قبول النظام (٧.١٥): بلا كشف = نفس «تقدير» صافي الربح (٧.١٢) — المحاسب والمالك يشوفون نفس الرقم للشهر.
		// ماكو رواتب بالشهر أصلاً = يبقى null (مو صفر).
		var slips []Slip
		if slips, err = s.compute(ctx, s.DB, m); err != nil || len(slips) == 0 {
			return t, err
		}
		people = len(slips)
		for _, x := range slips {
			gross += x.Net + x.Advance
			net += x.Net
		}
		t.Status = "estimate"
	}
	if err != nil {
		return t, err
	}
	t.People, t.Gross, t.Net = &people, &gross, &net
	return t, nil
}
