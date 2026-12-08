package payroll

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"time"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
	"alamani/internal/platform/xlsx"
)

// ═══ ٧.٣ الكشف الشهري: مسودة ← اعتماد المالك ← مقفول ═══
// الصافي = الأساسي − أيام «بلا راتب» (÷30) + أجر ساعات البيت (لحد الخطة) + الإضافات اليدوية − قسط السلفة.

type Slip struct {
	AccountID   string  `json:"accountId"`
	Name        string  `json:"name"`
	Salary      int64   `json:"salary"`
	UnpaidDays  float64 `json:"unpaidDays"`
	Unpaid      int64   `json:"unpaid"`
	RemoteHours float64 `json:"remoteHours"`
	RemoteRate  int64   `json:"remoteRate"`
	Remote      int64   `json:"remote"`
	Additions   int64   `json:"additions"`
	AdvanceID   *string `json:"advanceId,omitempty"`
	Advance     int64   `json:"advance"`
	Net         int64   `json:"net"`
}

type querier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// leaveDays أيام الإجازات المعتمدة اللي تطيح بشهر m (onlyUnpaid: «بلا راتب» بس — ٧.٣ / ٧.٧). الزمنية بالساعات ÷ 8.
func leaveDays(ctx context.Context, q querier, account string, m time.Time, onlyUnpaid bool) (float64, error) {
	end := m.AddDate(0, 1, -1)
	rows, err := q.QueryContext(ctx, `SELECT t.unit, r.start_date, r.end_date, r.amount::float8 FROM leave_requests r JOIN leave_types t ON t.id = r.type_id
		WHERE r.account_id::text = $1 AND r.status = 'approved' AND (t.unpaid OR NOT $4) AND r.start_date <= $3 AND r.end_date >= $2`, account, m, end, onlyUnpaid)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var days float64
	for rows.Next() {
		var unit string
		var st, en time.Time
		var amount float64
		if err := rows.Scan(&unit, &st, &en, &amount); err != nil {
			return 0, err
		}
		if unit == "hour" {
			days += amount / HoursPerDay
			continue
		}
		if st.Before(m) {
			st = m
		}
		if en.After(end) {
			en = end
		}
		days += math.Round(en.Sub(st).Hours()/24) + 1
	}
	return days, rows.Err()
}

// lateUnpaid مراجعة 12-04 (٧.٣): أيام «بلا راتب» من أشهر **مقفولة** انوافق عليها بعد قفل كشفها — تنخصم بكشف شهر الموافقة (m).
// بدونه الإجازة المعلّقة وقت القفل (أو بأثر رجعي) ما تنخصم أبداً.
func lateUnpaid(ctx context.Context, q querier, account string, m time.Time) (float64, error) {
	rows, err := q.QueryContext(ctx, `SELECT t.unit, r.start_date, r.end_date, r.amount::float8, r.decided_at FROM leave_requests r JOIN leave_types t ON t.id = r.type_id
		WHERE r.account_id::text = $1 AND r.status = 'approved' AND t.unpaid AND r.start_date < $2
		  AND (r.decided_at AT TIME ZONE 'Asia/Baghdad') >= $2 AND (r.decided_at AT TIME ZONE 'Asia/Baghdad') < $3`, account, m, m.AddDate(0, 1, 0))
	if err != nil {
		return 0, err
	}
	type lv struct {
		unit    string
		st, en  time.Time
		amount  float64
		decided time.Time
	}
	var list []lv
	for rows.Next() {
		var x lv
		if err := rows.Scan(&x.unit, &x.st, &x.en, &x.amount, &x.decided); err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, x)
	}
	rows.Close()
	var days float64
	for _, x := range list {
		for k := time.Date(x.st.Year(), x.st.Month(), 1, 0, 0, 0, 0, time.UTC); k.Before(m) && !k.After(x.en); k = k.AddDate(0, 1, 0) {
			var locked bool
			if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM payroll_runs WHERE month = $1 AND status = 'locked' AND locked_at < $2)`, k, x.decided).Scan(&locked); err != nil {
				return 0, err
			}
			if !locked {
				continue // الشهر بعده مسودة/ما انحسب = ينحسب بكشفه هو
			}
			if x.unit == "hour" {
				days += x.amount / HoursPerDay
				continue
			}
			a, b := x.st, x.en
			if a.Before(k) {
				a = k
			}
			if e := k.AddDate(0, 1, -1); b.After(e) {
				b = e
			}
			days += math.Round(b.Sub(a).Hours()/24) + 1
		}
	}
	return days, nil
}

// compute يحسب كشف شهر m من المصادر (بلا ما يكتب شي). exceptRun: كشف الشهر نفسه ما ينحسب بالمدفوع من السلفة.
func (s *Service) compute(ctx context.Context, q querier, m time.Time) ([]Slip, error) {
	rows, err := q.QueryContext(ctx, `SELECT a.id, a.display_name FROM accounts a WHERE a.kind = 'staff' AND NOT a.is_owner AND (
		EXISTS (SELECT 1 FROM payroll_salaries p WHERE p.account_id = a.id AND p.valid_from <= $1 AND (p.valid_to IS NULL OR p.valid_to >= $1))
		OR EXISTS (SELECT 1 FROM remote_plans p WHERE p.account_id = a.id AND p.valid_from <= $1 AND (p.valid_to IS NULL OR p.valid_to >= $1))
		OR EXISTS (SELECT 1 FROM payroll_adjustments x WHERE x.account_id = a.id AND x.month = $1 AND x.voided_at IS NULL)
		OR EXISTS (SELECT 1 FROM payroll_advances v WHERE v.account_id = a.id AND v.status = 'active' AND v.start_month <= $1))
		ORDER BY a.display_name, a.id`, m)
	if err != nil {
		return nil, err
	}
	var out []Slip
	for rows.Next() {
		var sl Slip
		if err := rows.Scan(&sl.AccountID, &sl.Name); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, sl)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		sl := &out[i]
		if sl.Salary, err = salaryAt(ctx, q, sl.AccountID, m); err != nil {
			return nil, err
		}
		if sl.UnpaidDays, err = leaveDays(ctx, q, sl.AccountID, m, true); err != nil {
			return nil, err
		}
		late, lerr := lateUnpaid(ctx, q, sl.AccountID, m)
		if lerr != nil {
			return nil, lerr
		}
		// مراجعة 12-04 (ثانية): السقف (30) لأيام هذا الشهر بس — المتأخرة من شهر مقفول تنضاف فوگه، والمبلغ سقفه الراتب (تحت)
		sl.UnpaidDays = math.Round((math.Min(sl.UnpaidDays, UnpaidDivisor)+late)*100) / 100 // نفس دقة العمود (numeric 6,2)
		sl.Unpaid = int64(math.Round(float64(sl.Salary) * sl.UnpaidDays / UnpaidDivisor))
		if sl.Unpaid > sl.Salary {
			sl.Unpaid = sl.Salary
		}
		if s.Remote != nil {
			p, err := s.Remote.PayableFor(ctx, sl.AccountID, m)
			if err != nil {
				return nil, err
			}
			sl.RemoteHours, sl.RemoteRate, sl.Remote = p.Hours, p.Rate, p.Amount
		}
		if err := q.QueryRowContext(ctx, `SELECT COALESCE(sum(amount), 0) FROM payroll_adjustments WHERE account_id::text = $1 AND month = $2 AND voided_at IS NULL`, sl.AccountID, m).Scan(&sl.Additions); err != nil {
			return nil, err
		}
		gross := sl.Salary - sl.Unpaid + sl.Remote + sl.Additions
		var adv string
		var amount, inst, paid int64
		err := q.QueryRowContext(ctx, `SELECT a.id, a.amount, a.installment,
			(SELECT COALESCE(sum(sl.advance), 0) FROM payroll_slips sl JOIN payroll_runs r ON r.id = sl.run_id AND r.status = 'locked' AND r.month <> $2 WHERE sl.advance_id = a.id)
			FROM payroll_advances a WHERE a.account_id::text = $1 AND a.status = 'active' AND a.start_month <= $2`, sl.AccountID, m).Scan(&adv, &amount, &inst, &paid)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if err == nil {
			// مراجعة 12-04 (ثانية): المدفوع = كل الكشوف المقفولة غير هذا الشهر (مو اللي قبله بس) — شهر أقدم بلا كشف ينحسب بعد ما انقفل اللي بعده ما يخصم أكثر من السلفة
			// القسط، أو الباقي إذا أقل — وما يخلّي الصافي تحت الصفر (ماكو دين بالكشف)
			d := min(inst, amount-paid, max(gross, 0))
			if d > 0 {
				sl.AdvanceID, sl.Advance = &adv, d
			}
		}
		sl.Net = gross - sl.Advance
	}
	if out == nil {
		out = []Slip{}
	}
	return out, nil
}

type Run struct {
	ID         string     `json:"id"`
	Month      string     `json:"month"`
	Status     string     `json:"status"`
	ComputedAt time.Time  `json:"computedAt"`
	LockedAt   *time.Time `json:"lockedAt"`
	LockedBy   *string    `json:"lockedBy"`
	People     int        `json:"people"`
	Total      int64      `json:"total"`
}

func (s *Service) Runs(ctx context.Context) ([]Run, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT r.id, r.month, r.status, r.computed_at, r.locked_at, a.display_name,
		(SELECT count(*) FROM payroll_slips sl WHERE sl.run_id = r.id), (SELECT COALESCE(sum(net), 0) FROM payroll_slips sl WHERE sl.run_id = r.id)
		FROM payroll_runs r LEFT JOIN accounts a ON a.id = r.locked_by ORDER BY r.month DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Run{}
	for rows.Next() {
		var r Run
		var m time.Time
		if err := rows.Scan(&r.ID, &m, &r.Status, &r.ComputedAt, &r.LockedAt, &r.LockedBy, &r.People, &r.Total); err != nil {
			return nil, err
		}
		r.Month = fmtMonth(m)
		out = append(out, r)
	}
	return out, rows.Err()
}

type Adjustment struct {
	ID         string     `json:"id"`
	AccountID  string     `json:"accountId"`
	Name       string     `json:"name"`
	Month      string     `json:"month"`
	Kind       string     `json:"kind"`
	KindAr     string     `json:"kindAr"`
	Amount     int64      `json:"amount"`
	RefMonth   *string    `json:"refMonth"`
	Reason     string     `json:"reason"`
	By         string     `json:"by"`
	At         time.Time  `json:"at"`
	VoidedAt   *time.Time `json:"voidedAt"`
	VoidReason *string    `json:"voidReason"`
}

func (s *Service) adjustments(ctx context.Context, where string, args ...any) ([]Adjustment, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT x.id, x.account_id, a.display_name, x.month, x.kind, x.amount, x.ref_month, x.reason, b.display_name, x.created_at, x.voided_at, x.void_reason
		FROM payroll_adjustments x JOIN accounts a ON a.id = x.account_id JOIN accounts b ON b.id = x.created_by WHERE `+where+` ORDER BY a.display_name, x.created_at`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Adjustment{}
	for rows.Next() {
		var x Adjustment
		var m time.Time
		var ref sql.NullTime
		if err := rows.Scan(&x.ID, &x.AccountID, &x.Name, &m, &x.Kind, &x.Amount, &ref, &x.Reason, &x.By, &x.At, &x.VoidedAt, &x.VoidReason); err != nil {
			return nil, err
		}
		x.Month, x.KindAr = fmtMonth(m), KindAr[x.Kind]
		if ref.Valid {
			v := fmtMonth(ref.Time)
			x.RefMonth = &v
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

type MonthView struct {
	Month       string       `json:"month"`
	Run         *Run         `json:"run"`
	Slips       []Slip       `json:"slips"` // المحفوظة (أو تقدير إذا ماكو كشف)
	Estimate    bool         `json:"estimate"`
	Adjustments []Adjustment `json:"adjustments"`
	CanDraft    bool         `json:"canDraft"`
	Why         string       `json:"why,omitempty"` // ليش ما ينسحب بعد
}

func (s *Service) savedSlips(ctx context.Context, run string) ([]Slip, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT sl.account_id, a.display_name, sl.salary, sl.unpaid_days::float8, sl.unpaid, sl.remote_hours::float8, sl.remote_rate, sl.remote, sl.additions, sl.advance_id, sl.advance, sl.net
		FROM payroll_slips sl JOIN accounts a ON a.id = sl.account_id WHERE sl.run_id::text = $1 ORDER BY a.display_name, a.id`, run)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Slip{}
	for rows.Next() {
		var x Slip
		if err := rows.Scan(&x.AccountID, &x.Name, &x.Salary, &x.UnpaidDays, &x.Unpaid, &x.RemoteHours, &x.RemoteRate, &x.Remote, &x.Additions, &x.AdvanceID, &x.Advance, &x.Net); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// draftable (٧.٣) الكشف ينسحب بعد ما يخلص الشهر، وبعد ما تنسكر فترة ساعات البيت.
func (s *Service) draftable(ctx context.Context, m time.Time) (bool, string, error) {
	if !m.Before(s.thisMonth()) {
		return false, "الشهر بعده ما خلص", nil
	}
	if s.Remote != nil {
		closed, at, err := s.Remote.MonthClosed(ctx, m)
		if err != nil {
			return false, "", err
		}
		if !closed {
			return false, "فترة ساعات البيت تنسكر " + at.Format("2006-01-02 15:04"), nil
		}
	}
	return true, "", nil
}

func (s *Service) runOf(ctx context.Context, q querier, m time.Time) (*Run, error) {
	var r Run
	var mm time.Time
	err := q.QueryRowContext(ctx, `SELECT r.id, r.month, r.status, r.computed_at, r.locked_at, a.display_name FROM payroll_runs r LEFT JOIN accounts a ON a.id = r.locked_by WHERE r.month = $1`, m).
		Scan(&r.ID, &mm, &r.Status, &r.ComputedAt, &r.LockedAt, &r.LockedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	r.Month = fmtMonth(mm)
	return &r, err
}

// Month (المالك) كشف شهر: المحفوظ، أو تقدير من هسه إذا بعده ما انسحب.
func (s *Service) Month(ctx context.Context, month string) (MonthView, error) {
	m, err := parseMonth(month)
	if err != nil {
		return MonthView{}, err
	}
	v := MonthView{Month: fmtMonth(m)}
	if v.Run, err = s.runOf(ctx, s.DB, m); err != nil {
		return v, err
	}
	if v.Run != nil {
		v.Slips, err = s.savedSlips(ctx, v.Run.ID)
	} else {
		v.Estimate = true
		v.Slips, err = s.compute(ctx, s.DB, m)
	}
	if err != nil {
		return v, err
	}
	for _, x := range v.Slips {
		if v.Run != nil {
			v.Run.People++
			v.Run.Total += x.Net
		}
	}
	if v.Adjustments, err = s.adjustments(ctx, `x.month = $1`, m); err != nil {
		return v, err
	}
	if v.Run == nil || v.Run.Status == "draft" {
		v.CanDraft, v.Why, err = s.draftable(ctx, m)
	}
	return v, err
}

// Draft (٧.٣) يسحب (أو يعيد حساب) مسودة شهر. المقفول ما ينعاد.
func (s *Service) Draft(ctx context.Context, by core.Actor, month string) error {
	m, err := parseMonth(month)
	if err != nil {
		return err
	}
	return s.draft(ctx, by, m)
}

func (s *Service) draft(ctx context.Context, by core.Actor, m time.Time) error {
	ok, why, err := s.draftable(ctx, m)
	if err != nil {
		return err
	}
	if !ok {
		return uerr{Msg: why}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var creator any
		if by.ID != "" {
			creator = by.ID
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO payroll_runs (month, created_by) VALUES ($1, $2) ON CONFLICT (month) DO NOTHING`, m, creator); err != nil {
			return err
		}
		var id, st string
		if err := tx.QueryRowContext(ctx, `SELECT id, status FROM payroll_runs WHERE month = $1 FOR UPDATE`, m).Scan(&id, &st); err != nil {
			return err
		}
		if st == "locked" {
			return uerr{Msg: "الكشف مقفول — التصحيح بكشف الشهر الجاي"}
		}
		slips, err := s.compute(ctx, tx, m)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM payroll_slips WHERE run_id = $1`, id); err != nil {
			return err
		}
		for _, x := range slips {
			if _, err := tx.ExecContext(ctx, `INSERT INTO payroll_slips (run_id, account_id, salary, unpaid_days, unpaid, remote_hours, remote_rate, remote, additions, advance_id, advance, net)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
				id, x.AccountID, x.Salary, x.UnpaidDays, x.Unpaid, x.RemoteHours, x.RemoteRate, x.Remote, x.Additions, x.AdvanceID, x.Advance, x.Net); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE payroll_runs SET computed_at = now() WHERE id = $1`, id); err != nil {
			return err
		}
		if by.ID == "" {
			return nil
		}
		return record(ctx, tx, by, "payroll_run", id, map[string]any{"month": fmtMonth(m), "draft": true, "people": len(slips)}, "")
	})
}

func sameSlips(a, b []Slip) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		x.Name, y.Name = "", ""
		if (x.AdvanceID == nil) != (y.AdvanceID == nil) || (x.AdvanceID != nil && *x.AdvanceID != *y.AdvanceID) {
			return false
		}
		x.AdvanceID, y.AdvanceID = nil, nil
		if x != y {
			return false
		}
	}
	return true
}

// Lock (٧.٣) اعتماد المالك ← مقفول. إذا تغير أي مصدر من آخر حساب (إجازة، إضافة، ساعات…) يرفض: أعد الحساب وشوفه أول.
func (s *Service) Lock(ctx context.Context, by core.Actor, month string) error {
	m, err := parseMonth(month)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var id, st string
		err := tx.QueryRowContext(ctx, `SELECT id, status FROM payroll_runs WHERE month = $1 FOR UPDATE`, m).Scan(&id, &st)
		if errors.Is(err, sql.ErrNoRows) {
			return uerr{Msg: "اسحب المسودة أول"}
		}
		if err != nil {
			return err
		}
		if st == "locked" {
			return uerr{Msg: "الكشف مقفول من قبل"}
		}
		// بالترتيب: قسط السلفة ينحسب من الكشوف المقفولة اللي قبله — كشف أقدم مفتوح = يگدر ينخصم أكثر من السلفة
		var older sql.NullTime
		if err := tx.QueryRowContext(ctx, `SELECT max(month) FROM payroll_runs WHERE month < $1 AND status = 'draft'`, m).Scan(&older); err != nil {
			return err
		}
		if older.Valid {
			return uerr{Msg: "اعتمد كشف " + fmtMonth(older.Time) + " أول (الكشوف تنقفل بالترتيب)"}
		}
		saved, err := s.savedSlips(ctx, id)
		if err != nil {
			return err
		}
		fresh, err := s.compute(ctx, tx, m)
		if err != nil {
			return err
		}
		if !sameSlips(saved, fresh) {
			return uerr{Msg: "الأرقام تغيرت من آخر حساب — أعد حساب المسودة وشوفها قبل الاعتماد"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE payroll_runs SET status = 'locked', locked_by = $2, locked_at = now() WHERE id = $1`, id, by.ID); err != nil {
			return err
		}
		// السلفة اللي اكتملت أقساطها تتسدد
		if _, err := tx.ExecContext(ctx, `UPDATE payroll_advances a SET status = 'settled' WHERE a.status = 'active'
			AND a.amount <= (SELECT COALESCE(sum(sl.advance), 0) FROM payroll_slips sl JOIN payroll_runs r ON r.id = sl.run_id AND r.status = 'locked' WHERE sl.advance_id = a.id)`); err != nil {
			return err
		}
		for _, x := range saved {
			if err := notify(ctx, tx, x.AccountID, "كشف راتبك لشهر "+fmtMonth(m)+" انقفل", "/me/salary", "payslip:"+fmtMonth(m)); err != nil {
				return err
			}
		}
		return record(ctx, tx, by, "payroll_run", id, map[string]any{"month": fmtMonth(m), "locked": true, "people": len(saved)}, "")
	})
}

// Sweep (٧.٣ «بأول الشهر ينسحب مسودة») — الفاحص: الشهر اللي فات بلا كشف وفترته انسكرت ← مسودة وإشعار للمالك.
func (s *Service) Sweep(ctx context.Context) (bool, error) {
	m := s.thisMonth().AddDate(0, -1, 0)
	r, err := s.runOf(ctx, s.DB, m)
	if err != nil || r != nil {
		return false, err
	}
	if ok, _, err := s.draftable(ctx, m); err != nil || !ok {
		return false, err
	}
	if err := s.draft(ctx, core.Actor{}, m); err != nil {
		return false, err
	}
	return true, s.tx(ctx, func(tx *sql.Tx) error {
		return notifyOwners(ctx, tx, "مسودة كشف الرواتب لشهر "+fmtMonth(m)+" جاهزة — راجعها واعتمدها", "/admin/payroll?month="+fmtMonth(m), "payroll_draft:"+fmtMonth(m))
	})
}

// ═══ الإضافات اليدوية والتصحيح ═══

type AdjustmentIn struct {
	AccountID string `json:"accountId"`
	Month     string `json:"month"`
	Kind      string `json:"kind"`
	Amount    int64  `json:"amount"`
	RefMonth  string `json:"refMonth"`
	Reason    string `json:"reason"`
}

// AddAdjustment (٧.٢ / ٧.٣ / ٧.٦ / ٧.٩) إضافة يدوية بسبب. ماكو غرامات: السالب بس تصحيح لشهر مقفول، وينزل بشهر بعده.
func (s *Service) AddAdjustment(ctx context.Context, by core.Actor, in AdjustmentIn) (string, error) {
	if _, err := staff(ctx, s.DB, in.AccountID); err != nil {
		return "", err
	}
	m, err := parseMonth(in.Month)
	if err != nil {
		return "", err
	}
	if _, ok := KindAr[in.Kind]; !ok {
		return "", uerr{Msg: "نوع الإضافة غلط"}
	}
	if in.Amount == 0 || (in.Kind != "correction" && in.Amount < 0) {
		return "", uerr{Msg: "المبلغ أكبر من صفر (السالب بس بالتصحيح)"}
	}
	if in.Amount > MaxPay || in.Amount < -MaxPay { // مراجعة الهجوم C52: بلا سقف چان يفيض الصافي (سالب و500)
		return "", uerr{Msg: "المبلغ كبير بشكل مو معقول — تأكد من الرقم"}
	}
	var ref any
	if in.Kind == "correction" {
		r, err := parseMonth(in.RefMonth)
		if err != nil {
			return "", uerr{Msg: "التصحيح لأي شهر؟"}
		}
		if !r.Before(m) {
			return "", uerr{Msg: "التصحيح ينزل بشهر بعد الشهر المقفول"}
		}
		ref = r
	}
	if in.Reason, err = reasonOK(in.Reason); err != nil {
		return "", err
	}
	var id string
	err = s.tx(ctx, func(tx *sql.Tx) error {
		// يستنى أي اعتماد شغال لنفس الشهر (Lock ماسك الكشف FOR UPDATE) — بعده الـtrigger يشوف «مقفول» ويرفض
		if _, err := tx.ExecContext(ctx, `SELECT 1 FROM payroll_runs WHERE month = $1 FOR SHARE`, m); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO payroll_adjustments (account_id, month, kind, amount, ref_month, reason, created_by) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
			in.AccountID, m, in.Kind, in.Amount, ref, in.Reason, by.ID).Scan(&id); err != nil {
			return err
		}
		return record(ctx, tx, by, "payroll_adjustment", id, map[string]any{"account": in.AccountID, "month": fmtMonth(m), "kind": in.Kind}, in.Reason)
	})
	return id, err
}

func (s *Service) VoidAdjustment(ctx context.Context, by core.Actor, id, reason string) error {
	reason, err := reasonOK(reason)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE payroll_adjustments SET voided_at = now(), voided_by = $2, void_reason = $3 WHERE id::text = $1 AND voided_at IS NULL`, id, by.ID, reason)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return httpx.NotFound{Msg: "الإضافة مو موجودة أو ملغية"}
		}
		return record(ctx, tx, by, "payroll_adjustment", id, map[string]any{"voided": true}, reason)
	})
}

// ═══ «راتبي» (٧.١): الموظف يشوف راتبه وكشوفه المقفولة هو بس ═══

type MySlip struct {
	Month       string       `json:"month"`
	Slip        Slip         `json:"slip"`
	Adjustments []Adjustment `json:"adjustments"`
}

type Mine struct {
	Salary   *int64    `json:"salary"` // null = ما مسجل إله راتب هالشهر (مو صفر مزيف)
	Next     *Salary   `json:"next"`
	Slips    []MySlip  `json:"slips"`
	Advances []Advance `json:"advances"`
	Max      int       `json:"maxInstallments"`
}

func (s *Service) Mine(ctx context.Context, by core.Actor) (Mine, error) {
	out := Mine{Slips: []MySlip{}, Max: MaxInstallments}
	m := s.thisMonth()
	cur, err := salaryAt(ctx, s.DB, by.ID, m)
	if err != nil {
		return out, err
	}
	if cur > 0 { // payroll_salaries.amount > 0 دايماً، فالصفر = ماكو سجل
		out.Salary = &cur
	}
	var n Salary
	var from time.Time
	err = s.DB.QueryRowContext(ctx, `SELECT amount, valid_from FROM payroll_salaries WHERE account_id = $1 AND valid_from > $2 ORDER BY valid_from LIMIT 1`, by.ID, m).Scan(&n.Amount, &from)
	if err == nil {
		n.From = fmtMonth(from)
		out.Next = &n
	} else if !errors.Is(err, sql.ErrNoRows) {
		return out, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT r.id, r.month FROM payroll_runs r WHERE r.status = 'locked' AND EXISTS (SELECT 1 FROM payroll_slips sl WHERE sl.run_id = r.id AND sl.account_id = $1) ORDER BY r.month DESC LIMIT 24`, by.ID)
	if err != nil {
		return out, err
	}
	type rm struct {
		id string
		m  time.Time
	}
	var runs []rm
	for rows.Next() {
		var x rm
		if err := rows.Scan(&x.id, &x.m); err != nil {
			rows.Close()
			return out, err
		}
		runs = append(runs, x)
	}
	rows.Close()
	for _, r := range runs {
		var sl Slip
		if err := s.DB.QueryRowContext(ctx, `SELECT sl.salary, sl.unpaid_days::float8, sl.unpaid, sl.remote_hours::float8, sl.remote_rate, sl.remote, sl.additions, sl.advance, sl.net
			FROM payroll_slips sl WHERE sl.run_id = $1 AND sl.account_id = $2`, r.id, by.ID).
			Scan(&sl.Salary, &sl.UnpaidDays, &sl.Unpaid, &sl.RemoteHours, &sl.RemoteRate, &sl.Remote, &sl.Additions, &sl.Advance, &sl.Net); err != nil {
			return out, err
		}
		adj, err := s.adjustments(ctx, `x.account_id = $1 AND x.month = $2 AND x.voided_at IS NULL`, by.ID, r.m)
		if err != nil {
			return out, err
		}
		out.Slips = append(out.Slips, MySlip{Month: fmtMonth(r.m), Slip: sl, Adjustments: adj})
	}
	out.Advances, err = s.advances(ctx, `a.account_id = $1`, by.ID)
	return out, err
}

// ═══ الإكسل (٧.٣) ═══

func (s *Service) Export(ctx context.Context, month string) ([]xlsx.Sheet, error) {
	v, err := s.Month(ctx, month)
	if err != nil {
		return nil, err
	}
	if v.Run == nil {
		return nil, uerr{Msg: "ماكو كشف لهالشهر"}
	}
	name := "الكشف"
	if v.Run.Status != "locked" {
		name = "الكشف (مسودة)"
	}
	sum := xlsx.Sheet{Name: name, Header: []string{"الموظف", "الراتب", "أيام بلا راتب", "خصم بلا راتب", "ساعات البيت", "سعر الساعة", "أجر البيت", "الإضافات", "قسط السلفة", "الصافي"}}
	var total int64
	for _, x := range v.Slips {
		sum.Rows = append(sum.Rows, []any{x.Name, x.Salary, x.UnpaidDays, x.Unpaid, x.RemoteHours, x.RemoteRate, x.Remote, x.Additions, x.Advance, x.Net})
		total += x.Net
	}
	sum.Rows = append(sum.Rows, []any{"المجموع", "", "", "", "", "", "", "", "", total})
	adj := xlsx.Sheet{Name: "الإضافات", Header: []string{"الموظف", "النوع", "المبلغ", "تصحيح شهر", "السبب", "منو", "ملغية"}}
	for _, a := range v.Adjustments {
		ref, void := "", ""
		if a.RefMonth != nil {
			ref = *a.RefMonth
		}
		if a.VoidReason != nil {
			void = *a.VoidReason
		}
		adj.Rows = append(adj.Rows, []any{a.Name, a.KindAr, a.Amount, ref, a.Reason, a.By, void})
	}
	return []xlsx.Sheet{sum, adj}, nil
}
