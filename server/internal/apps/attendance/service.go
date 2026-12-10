// Package attendance — الدوام: الجداول، العطل الرسمية، تسجيل الحضور، وحساب اليوم والشهر حسب القواعد المعتمدة.
package attendance

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lib/pq"

	"alamani/internal/apps/audit"
	"alamani/internal/apps/workflow"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
	"alamani/internal/platform/xlsx"
)

type Service struct {
	DB  *sql.DB
	Now func() time.Time
	// WF محرك الموافقات (لطلب تغيير الشفت — ١.٤).
	WF *workflow.Service
	// Leaves مصدر الإجازات المعتمدة (تطبيق leaves يربطه بـmain) — الدوام ما يعرف جداول الإجازات.
	Leaves LeaveSource
}

// LeaveSource الإجازات المعتمدة لموظف بفترة: يوم كامل (اسم النوع) وزمنية (ساعات) بالتاريخ "2026-12-01".
type LeaveSource interface {
	LeaveDays(ctx context.Context, accountID string, from, to time.Time) (full map[string]string, hours map[string]LeaveHours, err error)
}

func New(db *sql.DB, wf *workflow.Service) *Service { return &Service{DB: db, Now: time.Now, WF: wf} }

type uerr = httpx.UserError

var errNoEmployee = httpx.NotFound{Msg: "الموظف مو موجود"}

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

// ═══ الشهر ═══

// parseMonth "2026-12" ← أول يوم وآخر يوم (الشهر الميلادي — ٩.١). فاضي = الشهر الحالي.
func (s *Service) parseMonth(m string) (from, to time.Time, err error) {
	if m == "" {
		m = clock.Day(s.now()).Format("2006-01")
	}
	from, err = time.Parse("2006-01", m)
	if err != nil {
		return from, to, uerr{Msg: "الشهر بصيغة 2026-12"}
	}
	return from, from.AddDate(0, 1, -1), nil
}

type schedRow struct {
	Schedule
	From, To time.Time
	Open     bool
}

type MonthView struct {
	Month    string    `json:"month"`
	Days     []Day     `json:"days"`
	Summary  Summary   `json:"summary"`
	Schedule *Schedule `json:"schedule"` // جدوله اليوم
}

func (s *Service) schedules(ctx context.Context, accountID string, from, to time.Time) ([]schedRow, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT kind, COALESCE(shift, ''), COALESCE(start_min, 0), COALESCE(end_min, 0), days, valid_from, valid_to
		FROM attendance_schedules WHERE account_id = $1 AND valid_from <= $3 AND (valid_to IS NULL OR valid_to >= $2) ORDER BY valid_from`, accountID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []schedRow
	for rows.Next() {
		var r schedRow
		var vt sql.NullTime
		if err := rows.Scan(&r.Kind, &r.Shift, &r.Start, &r.End, &r.Days, &r.From, &vt); err != nil {
			return nil, err
		}
		r.To, r.Open = vt.Time, !vt.Valid
		out = append(out, r)
	}
	return out, rows.Err()
}

func scheduleOn(list []schedRow, d time.Time) *Schedule {
	for i := range list {
		r := &list[i]
		if !d.Before(r.From) && (r.Open || !d.After(r.To)) {
			sc := r.Schedule
			return &sc
		}
	}
	return nil
}

func (s *Service) holidays(ctx context.Context, from, to time.Time) (map[string]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT day, name_ar FROM attendance_holidays WHERE active AND day BETWEEN $1 AND $2`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var d time.Time
		var n string
		if err := rows.Scan(&d, &n); err != nil {
			return nil, err
		}
		out[clock.Format(d)] = n
	}
	return out, rows.Err()
}

// Month دوام موظف لشهر — **نفس الحساب** للموظف نفسه وللمدير وللمراقب.
func (s *Service) Month(ctx context.Context, accountID, month string) (MonthView, error) {
	from, to, err := s.parseMonth(month)
	if err != nil {
		return MonthView{}, err
	}
	scs, err := s.schedules(ctx, accountID, from, to)
	if err != nil {
		return MonthView{}, err
	}
	hol, err := s.holidays(ctx, from, to)
	if err != nil {
		return MonthView{}, err
	}
	checks := map[string]time.Time{}
	rows, err := s.DB.QueryContext(ctx, `SELECT day, at FROM attendance_checkins WHERE account_id = $1 AND day BETWEEN $2 AND $3`, accountID, from, to)
	if err != nil {
		return MonthView{}, err
	}
	for rows.Next() {
		var d, t time.Time
		if err := rows.Scan(&d, &t); err != nil {
			rows.Close()
			return MonthView{}, err
		}
		checks[clock.Format(d)] = t
	}
	rows.Close()
	full, hours := map[string]string{}, map[string]LeaveHours{}
	if s.Leaves != nil {
		if full, hours, err = s.Leaves.LeaveDays(ctx, accountID, from, to); err != nil {
			return MonthView{}, err
		}
	}
	changed, err := s.approvedShifts(ctx, accountID, from, to)
	if err != nil {
		return MonthView{}, err
	}
	work, err := s.workDays(ctx, accountID, from, to)
	if err != nil {
		return MonthView{}, err
	}
	now := s.now()
	v := MonthView{Month: from.Format("2006-01"), Days: []Day{}}
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		key := clock.Format(d)
		in := DayInput{Date: d, Schedule: scheduleOn(scs, d), Holiday: hol[key], Leave: full[key], Now: now, HasWork: work[key]}
		// ١.٤ تغيير شفت معتمد لهاليوم: الحساب على الشفت الجديد (لو اليوم من أيام جدوله)
		if c, ok := changed[key]; ok && in.Schedule != nil && in.Schedule.Kind == KindFixed {
			c.Days = in.Schedule.Days
			in.Schedule = &c
		}
		if h, ok := hours[key]; ok {
			in.Hours = &h
		}
		if t, ok := checks[clock.Format(d)]; ok {
			in.CheckIn = &t
		}
		v.Days = append(v.Days, Compute(in))
	}
	v.Summary = Summarize(v.Days)
	today, err := s.schedules(ctx, accountID, clock.Day(now), clock.Day(now))
	if err != nil {
		return MonthView{}, err
	}
	v.Schedule = scheduleOn(today, clock.Day(now))
	return v, nil
}

// workDays (٢.٢) الأيام اللي الموظف بيها بكادر حجز (مثبّت أو انجز).
// الحجوزات والمشاريع فوگ الدوام بالترتيب — نقراهم بالجداول إذا موجودة (بلا استيراد).
func (s *Service) workDays(ctx context.Context, accountID string, from, to time.Time) (map[string]bool, error) {
	var hasB, hasP bool
	if err := s.DB.QueryRowContext(ctx, `SELECT to_regclass('booking_crew') IS NOT NULL, to_regclass('project_visit_crew') IS NOT NULL`).Scan(&hasB, &hasP); err != nil {
		return nil, err
	}
	out := map[string]bool{}
	var parts []string
	if hasB { // المرحّل للمشاريع: الكادر تحرر منه (الحجوزات C5) — ما يصير يوم شغل إله
		parts = append(parts, `SELECT b.appointment FROM booking_crew c JOIN bookings b ON b.id = c.booking_id
			WHERE c.account_id::text = $1 AND c.removed_at IS NULL AND b.status IN ('confirmed','in_progress','done','closed') AND b.holder <> 'projects' AND b.appointment BETWEEN $2 AND $3`)
	}
	// زيارات المشاريع: لحد ما تسجّل حضور الميدان (٢.٥ — MarkField) ما تنحسب، وإلا يطلع غايب وهو اشتغل (مراجعة 12-05)
	_ = hasP
	if len(parts) == 0 {
		return out, nil
	}
	rows, err := s.DB.QueryContext(ctx, strings.Join(parts, " UNION "), accountID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var d time.Time
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		out[clock.Format(d)] = true
	}
	return out, rows.Err()
}

// ═══ النطاق: الموظف بوحدة يغطيها نطاق اللي يشوف ═══

func (s *Service) covers(ctx context.Context, by core.Actor, sc core.Scope, accountID string) error {
	var kind string
	err := s.DB.QueryRowContext(ctx, `SELECT kind FROM accounts WHERE id::text = $1`, accountID).Scan(&kind)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && kind != "staff") {
		return errNoEmployee
	}
	if err != nil {
		return err
	}
	if sc.All || (sc.Self && accountID == by.ID) {
		return nil
	}
	var ok bool
	if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM org_effective_assignments($1) WHERE account_id = $2 AND unit_id = ANY($3::uuid[]))`,
		clock.Day(s.now()), accountID, pq.Array(sc.UnitIDs())).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return errNoEmployee
	}
	return nil
}

// AccountMonth شهر موظف للمدير (بنطاقه).
func (s *Service) AccountMonth(ctx context.Context, by core.Actor, sc core.Scope, accountID, month string) (MonthView, error) {
	if err := s.covers(ctx, by, sc, accountID); err != nil {
		return MonthView{}, err
	}
	return s.Month(ctx, accountID, month)
}

type TeamRow struct {
	AccountID string    `json:"accountId"`
	Name      string    `json:"name"`
	Units     []string  `json:"units"`
	Schedule  *Schedule `json:"schedule"`
	Summary   Summary   `json:"summary"`
	Today     *Day      `json:"today,omitempty"` // اليوم (بغداد) إذا الشهر المطلوب هو الشهر الحالي — لـ«حضور الموظفين اليوم»
}

// Team ملخص الشهر لكل الموظفين بنطاقه (ماسكين كرسي بوحداته اليوم؛ الشركة كلها = كل الموظفين الفعالين).
func (s *Service) Team(ctx context.Context, sc core.Scope, month string) ([]TeamRow, error) {
	if _, _, err := s.parseMonth(month); err != nil {
		return nil, err
	}
	if sc.Empty() {
		return []TeamRow{}, nil
	}
	q := `SELECT a.id, a.display_name, COALESCE(array_agg(DISTINCT u.name_ar) FILTER (WHERE u.name_ar IS NOT NULL), '{}')
		FROM accounts a
		LEFT JOIN org_effective_assignments($1) e ON e.account_id = a.id
		LEFT JOIN org_units u ON u.id = e.unit_id
		WHERE a.kind = 'staff' AND a.active AND NOT a.is_owner`
	args := []any{clock.Day(s.now())}
	if !sc.All {
		q += ` AND a.id IN (SELECT account_id FROM org_effective_assignments($1) WHERE unit_id = ANY($2::uuid[]))`
		args = append(args, pq.Array(sc.UnitIDs()))
	}
	rows, err := s.DB.QueryContext(ctx, q+` GROUP BY a.id ORDER BY a.display_name`, args...)
	if err != nil {
		return nil, err
	}
	var out []TeamRow
	for rows.Next() {
		var t TeamRow
		var units pq.StringArray
		if err := rows.Scan(&t.AccountID, &t.Name, &units); err != nil {
			rows.Close()
			return nil, err
		}
		t.Units = units
		out = append(out, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		v, err := s.Month(ctx, out[i].AccountID, month)
		if err != nil {
			return nil, err
		}
		out[i].Summary, out[i].Schedule = v.Summary, v.Schedule
		today := clock.Day(s.now()).Format("2006-01-02")
		for k := range v.Days {
			if v.Days[k].Date == today {
				d := v.Days[k]
				out[i].Today = &d
			}
		}
	}
	if out == nil {
		out = []TeamRow{}
	}
	return out, nil
}

// ═══ تسجيل الحضور ═══

type CheckInResult struct {
	CheckedIn bool       `json:"checkedIn"`
	At        *time.Time `json:"at"`
	Source    string     `json:"source,omitempty"`
	Note      string     `json:"note,omitempty"`
}

func hostOnly(ip string) string {
	if h, _, err := net.SplitHostPort(ip); err == nil {
		return h
	}
	return strings.TrimSpace(ip)
}

func (s *Service) today(ctx context.Context, accountID string) (*CheckInResult, error) {
	var at time.Time
	var src string
	day, err := s.dutyDay(ctx, accountID, s.now())
	if err != nil {
		return nil, err
	}
	err = s.DB.QueryRowContext(ctx, `SELECT at, source FROM attendance_checkins WHERE account_id = $1 AND day = $2`, accountID, day).Scan(&at, &src)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &CheckInResult{CheckedIn: true, At: &at, Source: src}, nil
}

// CheckIn (٢.١) أول اتصال من شبكة الشركة باليوم = الحضور. برّا الشبكة ما يسجل (ويرجع السبب بلا خطأ).
func (s *Service) CheckIn(ctx context.Context, by core.Actor, ip string) (CheckInResult, error) {
	if r, err := s.today(ctx, by.ID); err != nil || r != nil {
		if r == nil {
			return CheckInResult{}, err
		}
		return *r, err
	}
	ip = hostOnly(ip)
	if net.ParseIP(ip) == nil {
		return CheckInResult{Note: "ما گدرنا نعرف عنوانك"}, nil
	}
	var onNet bool
	if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM attendance_networks WHERE active AND $1::inet <<= cidr)`, ip).Scan(&onNet); err != nil {
		return CheckInResult{}, err
	}
	if !onNet {
		return CheckInResult{Note: "مو على شبكة الشركة — الحضور بالمكتب من شبكة الشركة، والميدان من أول شغلة بيومك"}, nil
	}
	if err := s.record(ctx, s.DB, by.ID, "network", ip, ""); err != nil {
		return CheckInResult{}, err
	}
	r, err := s.today(ctx, by.ID)
	if err != nil || r == nil {
		return CheckInResult{}, err
	}
	return *r, nil
}

// NightGrace بعد نهاية شفت يعبر نص الليل (أو ينتهي 24:00): الاتصال خلال هالمدة يُحسب لليوم اللي بدا بيه الشفت (٤.٤).
const NightGrace = 120

// dutyDay مراجعة 12-04 (٢.١، ٤.٤): يوم الدوام اللي ينحسب إله الاتصال — بعد نص الليل وشفت أمس يعبر الليل (أو ينتهي 24:00) وبعده ما خلص + مهلة = أمس.
func (s *Service) dutyDay(ctx context.Context, accountID string, now time.Time) (time.Time, error) {
	d := clock.Day(now)
	y := d.AddDate(0, 0, -1)
	list, err := s.schedules(ctx, accountID, y, d)
	if err != nil {
		return d, err
	}
	// مراجعة 12-04 (ثانية): نفس جدول الشهر — تبديل الشفت الموافَق عليه يغيّر شفت ذاك اليوم (١.٤، ت٤١)
	changed, err := s.approvedShifts(ctx, accountID, y, d)
	if err != nil {
		return d, err
	}
	eff := func(day time.Time) *Schedule {
		sc := scheduleOn(list, day)
		if c, ok := changed[clock.Format(day)]; ok && sc != nil && sc.Kind == KindFixed {
			c.Days = sc.Days
			return &c
		}
		return sc
	}
	sc := eff(y)
	if sc == nil || sc.Kind != KindFixed || (sc.End > sc.Start && sc.End < 1440) {
		return d, nil
	}
	end := sc.End % 1440 // الدقيقة بعد نص الليل اللي ينتهي بيها الشفت
	b := now.In(clock.Baghdad)
	min := b.Hour()*60 + b.Minute()
	if min >= end { // الشفت الليلي خلص: إذا اليوم عنده شفت يبدي بالسماح، الاتصال لليوم (شفت صبح بعد تبديل)
		if t := eff(d); t != nil && t.Kind == KindFixed && t.Days&(1<<uint(d.Weekday())) != 0 && t.Start <= end+NightGrace && t.Start < 1440 && (t.End > t.Start) {
			return d, nil
		}
	}
	if min < end+NightGrace {
		return y, nil
	}
	return d, nil
}

func (s *Service) record(ctx context.Context, x audit.Execer, accountID, source, ip, ref string) error {
	return s.recordAt(ctx, x, accountID, source, ip, ref, s.now())
}

func (s *Service) recordAt(ctx context.Context, x audit.Execer, accountID, source, ip, ref string, now time.Time) error {
	day, err := s.dutyDay(ctx, accountID, now)
	if err != nil {
		return err
	}
	nz := func(v string) any {
		if v == "" {
			return nil
		}
		return v
	}
	_, err = x.ExecContext(ctx, `INSERT INTO attendance_checkins (account_id, day, at, source, ip, ref) VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (account_id, day) DO NOTHING`, accountID, day, now, source, nz(ip), nz(ref))
	return err
}

// MarkField (٢.٥) للتطبيقات: أول شغلة للموظف الميداني باليوم = حضوره. داخل معاملة اللي يناديه؛ المكرر ما يأثر.
func (s *Service) MarkField(ctx context.Context, x audit.Execer, accountID, ref string) error {
	return s.record(ctx, x, accountID, "field", "", ref)
}

// MarkFieldAt مثل MarkField بوقت الشغلة نفسها (مراحل الحجز تنرفع بلا نت وتتزامن بعدين — اليوم يوم الشغلة مو يوم المزامنة).
func (s *Service) MarkFieldAt(ctx context.Context, x audit.Execer, accountID, ref string, at time.Time) error {
	if at.After(s.now()) {
		at = s.now()
	}
	return s.recordAt(ctx, x, accountID, "field", "", ref, at)
}

// ═══ الجداول ═══

type ScheduleRow struct {
	ID        string    `json:"id"`
	Schedule            // kind, shift, start, end, days
	From      string    `json:"from"`
	To        *string   `json:"to"`
	Reason    string    `json:"reason"`
	CreatedAt time.Time `json:"createdAt"`
}

func (s *Service) Schedules(ctx context.Context, by core.Actor, sc core.Scope, accountID string) ([]ScheduleRow, error) {
	if err := s.covers(ctx, by, sc, accountID); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, kind, COALESCE(shift, ''), COALESCE(start_min, 0), COALESCE(end_min, 0), days, valid_from, valid_to, reason, created_at
		FROM attendance_schedules WHERE account_id = $1 ORDER BY valid_from DESC`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ScheduleRow{}
	for rows.Next() {
		var r ScheduleRow
		var f time.Time
		var t sql.NullTime
		if err := rows.Scan(&r.ID, &r.Kind, &r.Shift, &r.Start, &r.End, &r.Days, &f, &t, &r.Reason, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.From = clock.Format(f)
		if t.Valid {
			v := clock.Format(t.Time)
			r.To = &v
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

type NewSchedule struct {
	Kind   string `json:"kind"`
	Shift  string `json:"shift"`
	Start  string `json:"start"` // "08:00"
	End    string `json:"end"`   // "16:00" — "24:00" = نص الليل
	Days   []int  `json:"days"`  // 0=الأحد … 6=السبت؛ فاضي = كل الأيام
	From   string `json:"from"`  // يسري من (اليوم أو بعده)
	Reason string `json:"reason"`
}

func minutes(v string, max int) (int, bool) {
	t, err := time.Parse("15:04", v)
	if v == "24:00" {
		return 1440, max >= 1440
	}
	if err != nil {
		return 0, false
	}
	m := t.Hour()*60 + t.Minute()
	return m, m <= max
}

// SetSchedule يحط جدول جديد من تاريخ: القديم يتسكّر باليوم اللي قبله. ما يرجع للماضي.
func (s *Service) SetSchedule(ctx context.Context, by core.Actor, sc core.Scope, accountID string, in NewSchedule) (string, error) {
	if accountID == by.ID && !sc.All && !by.IsOwner { // مراجعة 12-04: جدوله هو يحطه مسؤوله (ما يخلي نفسه «مرن» فما يتأخر ولا يغيب)
		return "", uerr{Msg: "جدولك يحطه مسؤولك"}
	}
	if err := s.covers(ctx, by, sc, accountID); err != nil {
		return "", err
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(in.Reason) < 3 {
		return "", uerr{Msg: "اكتب سبب الجدول"}
	}
	from, err := clock.ParseDay(in.From)
	if err != nil {
		return "", uerr{Msg: "تاريخ السريان بصيغة 2026-12-01"}
	}
	if from.Before(clock.Day(s.now())) {
		return "", uerr{Msg: "الجدول ما يرجع للماضي — يسري من اليوم أو بعده"}
	}
	days := 0
	for _, d := range in.Days {
		if d < 0 || d > 6 {
			return "", uerr{Msg: "الأيام من 0 (الأحد) لـ6 (السبت)"}
		}
		days |= 1 << d
	}
	if days == 0 {
		days = AllDays
	}
	var shift, start, end any
	switch in.Kind {
	case KindFixed:
		st, ok1 := minutes(in.Start, 1439)
		en, ok2 := minutes(in.End, 1440)
		if !ok1 || !ok2 || en == 0 || st == en {
			return "", uerr{Msg: "الساعات بصيغة 08:00 (النهاية لحد 24:00)، والبداية غير النهاية"}
		}
		if in.Shift != "morning" && in.Shift != "evening" {
			return "", uerr{Msg: "الشفت: صباحي أو مسائي"}
		}
		shift, start, end = in.Shift, st, en
	case KindFlexible:
	default:
		return "", uerr{Msg: "نوع الدوام: ثابت أو مرن"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	// القفل على الموظف حتى ما يندخل جدولين سوا
	if _, err := tx.ExecContext(ctx, `SELECT 1 FROM accounts WHERE id = $1 FOR UPDATE`, accountID); err != nil {
		return "", err
	}
	var later bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM attendance_schedules WHERE account_id = $1 AND valid_from >= $2)`, accountID, from).Scan(&later); err != nil {
		return "", err
	}
	if later {
		return "", uerr{Msg: "اكو جدول يسري من هالتاريخ أو بعده — اختار تاريخ بعده"}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE attendance_schedules SET valid_to = $2 WHERE account_id = $1 AND valid_from < $3 AND (valid_to IS NULL OR valid_to >= $3)`,
		accountID, from.AddDate(0, 0, -1), from); err != nil {
		return "", err
	}
	var id string
	if err := tx.QueryRowContext(ctx, `INSERT INTO attendance_schedules (account_id, kind, shift, start_min, end_min, days, valid_from, reason, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`, accountID, in.Kind, shift, start, end, days, from, in.Reason, by.ID).Scan(&id); err != nil {
		if strings.Contains(err.Error(), "للموظفين بس") {
			return "", uerr{Msg: "الجدول للموظفين بس"}
		}
		return "", err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActSchedules, TargetType: "attendance_schedule", TargetID: id,
		Changes: map[string]any{"account": accountID, "kind": in.Kind, "shift": in.Shift, "start": in.Start, "end": in.End, "days": days, "from": in.From}, Reason: in.Reason})); err != nil {
		return "", err
	}
	return id, tx.Commit()
}

// ═══ العطل الرسمية وشبكة الشركة ═══

type Holiday struct {
	ID     string  `json:"id"`
	Day    string  `json:"day"`
	NameAr string  `json:"nameAr"`
	Active bool    `json:"active"`
	Reason *string `json:"reason,omitempty"`
}

func (s *Service) Holidays(ctx context.Context, year int) ([]Holiday, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, day, name_ar, active, reason FROM attendance_holidays WHERE extract(year FROM day) = $1 ORDER BY day, active DESC`, year)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Holiday{}
	for rows.Next() {
		var h Holiday
		var d time.Time
		if err := rows.Scan(&h.ID, &d, &h.NameAr, &h.Active, &h.Reason); err != nil {
			return nil, err
		}
		h.Day = clock.Format(d)
		out = append(out, h)
	}
	return out, rows.Err()
}

func (s *Service) AddHoliday(ctx context.Context, by core.Actor, day, name string) (string, error) {
	d, err := clock.ParseDay(day)
	if err != nil {
		return "", uerr{Msg: "التاريخ بصيغة 2026-12-25"}
	}
	name = strings.Join(strings.Fields(name), " ")
	if l := utf8.RuneCountInString(name); l < 2 || l > 80 {
		return "", uerr{Msg: "اسم العطلة من 2 لـ80 حرف"}
	}
	return s.add(ctx, by, "attendance_holiday", `INSERT INTO attendance_holidays (day, name_ar, created_by) VALUES ($1, $2, $3) RETURNING id`,
		"اكو عطلة بنفس اليوم", map[string]any{"day": day, "name": name}, d, name, by.ID)
}

type Network struct {
	ID     string  `json:"id"`
	CIDR   string  `json:"cidr"`
	Label  string  `json:"label"`
	Active bool    `json:"active"`
	Reason *string `json:"reason,omitempty"`
}

func (s *Service) Networks(ctx context.Context) ([]Network, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, cidr::text, label, active, reason FROM attendance_networks ORDER BY active DESC, created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Network{}
	for rows.Next() {
		var n Network
		if err := rows.Scan(&n.ID, &n.CIDR, &n.Label, &n.Active, &n.Reason); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Service) AddNetwork(ctx context.Context, by core.Actor, cidr, label string) (string, error) {
	cidr = strings.TrimSpace(cidr)
	if ip := net.ParseIP(cidr); ip != nil {
		if ip.To4() != nil {
			cidr += "/32"
		} else {
			cidr += "/128"
		}
	}
	_, n, err := net.ParseCIDR(cidr)
	if err != nil {
		return "", uerr{Msg: "العنوان بصيغة 203.0.113.7 أو 203.0.113.0/24"}
	}
	if ones, bits := n.Mask.Size(); bits-ones > 16 {
		return "", uerr{Msg: "الشبكة واسعة هواية (أكبر من /16) — هاي مو شبكة مكتب"}
	}
	label = strings.Join(strings.Fields(label), " ")
	if l := utf8.RuneCountInString(label); l < 2 || l > 80 {
		return "", uerr{Msg: "الوصف من 2 لـ80 حرف (مثلاً: إنترنت المكتب الرئيسي)"}
	}
	return s.add(ctx, by, "attendance_network", `INSERT INTO attendance_networks (cidr, label, created_by) VALUES ($1, $2, $3) RETURNING id`,
		"الشبكة مضافة أصلاً", map[string]any{"cidr": n.String(), "label": label}, n.String(), label, by.ID)
}

func (s *Service) add(ctx context.Context, by core.Actor, ttype, q, dup string, changes any, args ...any) (string, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var id string
	if err := tx.QueryRowContext(ctx, q, args...).Scan(&id); err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return "", uerr{Msg: dup}
		}
		return "", err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActCalendar, TargetType: ttype, TargetID: id, Changes: changes})); err != nil {
		return "", err
	}
	return id, tx.Commit()
}

// Stop يوقف عطلة أو شبكة (بسبب).
func (s *Service) Stop(ctx context.Context, by core.Actor, table, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < 3 {
		return uerr{Msg: "اكتب سبب الإيقاف"}
	}
	ttype := map[string]string{"attendance_holidays": "attendance_holiday", "attendance_networks": "attendance_network"}[table]
	if ttype == "" {
		return errors.New("attendance: جدول مو معروف")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE `+table+` SET active = false, deactivated_at = now(), deactivated_by = $2, reason = $3 WHERE id::text = $1 AND active`, id, by.ID, reason)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return httpx.NotFound{Msg: "مو موجود أو موقوف"}
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActCalendar, TargetType: ttype, TargetID: id,
		Changes: map[string]any{"active": []bool{true, false}}, Reason: reason})); err != nil {
		return err
	}
	return tx.Commit()
}

// ═══ الإكسل (٩.٢): دوام كل موظف مقابل جدوله، يوم يوم — نفس أرقام الشاشة ═══

var statusAr = map[string]string{StPresent: "حاضر", StLate: "متأخر", StAbsent: "غايب", StLeave: "إجازة", StHoliday: "عطلة رسمية",
	StFree: "مرن — ما داوم", StPending: "بعده", StUpcoming: "", StOff: "مو من أيامه", StNoSchedule: "بلا جدول"}
var weekdayAr = []string{"الأحد", "الاثنين", "الثلاثاء", "الأربعاء", "الخميس", "الجمعة", "السبت"}

func clockText(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.In(clock.Baghdad).Format("15:04")
}

// Export الشهر لكل الموظفين بنطاقه (أو موظف واحد إذا account مو فاضي): ورقة الملخص وورقة يوم بيوم.
func (s *Service) Export(ctx context.Context, by core.Actor, sc core.Scope, month, account string) ([]xlsx.Sheet, error) {
	var rows []TeamRow
	if account != "" {
		if err := s.covers(ctx, by, sc, account); err != nil {
			return nil, err
		}
		var name string
		if err := s.DB.QueryRowContext(ctx, `SELECT display_name FROM accounts WHERE id = $1`, account).Scan(&name); err != nil {
			return nil, err
		}
		rows = []TeamRow{{AccountID: account, Name: name}}
	} else {
		var err error
		if rows, err = s.Team(ctx, sc, month); err != nil {
			return nil, err
		}
	}
	sum := xlsx.Sheet{Name: "الملخص", Header: []string{"الموظف", "الوحدة", "أيام الدوام", "حاضر", "متأخر", "دقائق التأخير", "غايب", "إجازة", "عطلة رسمية", "مرن ما داوم"}}
	days := xlsx.Sheet{Name: "يوم بيوم", Header: []string{"الموظف", "التاريخ", "اليوم", "الشفت", "الحالة", "الحضور", "الانصراف", "التأخير (دقيقة)", "العطلة/الإجازة"}}
	for _, r := range rows {
		v, err := s.Month(ctx, r.AccountID, month)
		if err != nil {
			return nil, err
		}
		m := v.Summary
		sum.Rows = append(sum.Rows, []any{r.Name, strings.Join(r.Units, "، "), m.Workdays, m.Present, m.Late, m.LateMin, m.Absent, m.Leave, m.Holiday, m.Free})
		for _, d := range v.Days {
			if d.Status == StUpcoming {
				continue
			}
			dt, _ := clock.ParseDay(d.Date)
			shift := map[string]string{"morning": "صباحي", "evening": "مسائي"}[d.Shift]
			note := d.Holiday
			if note == "" {
				note = d.Leave
			}
			if d.OutsideShift && note == "" {
				note = "حضر بعد نهاية الشفت — الانصراف مو معروف"
			}
			days.Rows = append(days.Rows, []any{r.Name, d.Date, weekdayAr[dt.Weekday()], shift, statusAr[d.Status], clockText(d.CheckIn), clockText(d.CheckOut), d.LateMin, note})
		}
	}
	return []xlsx.Sheet{sum, days}, nil
}
