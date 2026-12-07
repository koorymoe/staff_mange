// Package payroll — الرواتب (قواعد الأموال ٧ — معتمدة 12-03). للمالك بس، والموظف يشوف راتبه وكشوفه هو.
// جداول منفصلة عن الأموال (٠.١): أي تسريب بالأموال ما يوصل هنا.
package payroll

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	_ "alamani/internal/apps/leaves" // ٧.٣ أيام «بلا راتب»
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/remotehours"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

type Service struct {
	DB     *sql.DB
	Remote *remotehours.Service
	Now    func() time.Time
}

func New(db *sql.DB, remote *remotehours.Service) *Service {
	return &Service{DB: db, Remote: remote, Now: time.Now}
}

type uerr = httpx.UserError

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

// thisMonth أول الشهر (بغداد) كتاريخ UTC.
func (s *Service) thisMonth() time.Time { return monthOf(s.now()) }

func monthOf(t time.Time) time.Time {
	d := clock.Day(t)
	return time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func parseMonth(m string) (time.Time, error) {
	t, err := time.Parse("2006-01", strings.TrimSpace(m))
	if err != nil {
		return t, uerr{Msg: "الشهر بصيغة 2026-12"}
	}
	return t, nil
}

func fmtMonth(t time.Time) string { return t.Format("2006-01") }

func reasonOK(r string) (string, error) {
	r = strings.TrimSpace(r)
	if l := utf8.RuneCountInString(r); l < 3 || l > 1000 {
		return "", uerr{Msg: "اكتب السبب"}
	}
	return r, nil
}

func (s *Service) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return dbErr(err)
	}
	return dbErr(tx.Commit())
}

func dbErr(err error) error {
	if err == nil {
		return nil
	}
	if i := strings.Index(err.Error(), "payroll: "); i >= 0 {
		return uerr{Msg: err.Error()[i+len("payroll: "):]}
	}
	if strings.Contains(err.Error(), "payroll_one_open_advance") {
		return uerr{Msg: "عندك سلفة مفتوحة — ماكو ثانية قبل ما تتسدد"}
	}
	if strings.Contains(err.Error(), "payroll_salary_no_overlap") {
		return uerr{Msg: "اكو راتب يتداخل ويا هالشهر"}
	}
	return err
}

// record (٧.١) التدقيق بلا مبالغ — الرواتب ما تطلع من جداولها.
func record(ctx context.Context, tx *sql.Tx, by core.Actor, ttype, id string, ch any, reason string) error {
	return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: ttype, TargetID: id, Changes: ch, Reason: reason}))
}

func notify(ctx context.Context, tx *sql.Tx, to, title, link, key string) error {
	return notifications.Notify(ctx, tx, notifications.New{AccountID: to, Category: "payroll", Title: title, Link: link, EventKey: key})
}

func notifyOwners(ctx context.Context, tx *sql.Tx, title, link, key string) error {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM accounts WHERE is_owner AND active`)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		if err := notify(ctx, tx, id, title, link, key); err != nil {
			return err
		}
	}
	return rows.Err()
}

// staff الموظف (مو المالك — ٧.١ المالك ما إله راتب بالكشف).
func staff(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id string) (string, error) {
	var name string
	err := q.QueryRowContext(ctx, `SELECT display_name FROM accounts WHERE id::text = $1 AND kind = 'staff' AND NOT is_owner`, id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", httpx.NotFound{Msg: "الموظف مو موجود"}
	}
	return name, err
}

// lastLocked آخر شهر كشفه مقفول (أو صفر).
func lastLocked(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}) (time.Time, error) {
	var m sql.NullTime
	err := q.QueryRowContext(ctx, `SELECT max(month) FROM payroll_runs WHERE status = 'locked'`).Scan(&m)
	return m.Time, err
}

// MaxPay سقف الراتب والإضافة الوحدة (مليار) — MaxCost سقف المصروف الثابت (مراجعة الهجوم C52).
const (
	MaxPay  = 1_000_000_000
	MaxCost = 999_999_999_999
)

// holdRuns مراجعة الهجوم C51: يمسك كشوف الشهر from وبعده FOR SHARE — يستنى أي اعتماد شغال،
// فـlastLocked بعده يشوف القفل الجديد (چان يقرا «مو مقفول» والاعتماد بالنص فيبقى الكشف المقفول بالرقم القديم).
// ترتيب الأقفال بكل الرواتب: payroll_runs أول قفل بالمعاملة، وبعده الحساب/السلفة/الإضافة.
func holdRuns(ctx context.Context, tx *sql.Tx, from time.Time) error {
	_, err := tx.ExecContext(ctx, `SELECT 1 FROM payroll_runs WHERE month >= $1 FOR SHARE`, from)
	return err
}

// ═══ ٧.٢ الراتب الثابت ═══

type Salary struct {
	ID     string    `json:"id"`
	Amount int64     `json:"amount"`
	From   string    `json:"from"`
	To     *string   `json:"to"`
	Reason string    `json:"reason"`
	By     string    `json:"by"`
	At     time.Time `json:"at"`
}

type StaffSalary struct {
	AccountID string  `json:"accountId"`
	Name      string  `json:"name"`
	Active    bool    `json:"active"`
	Current   *int64  `json:"current"`
	Next      *Salary `json:"next"` // راتب جديد من شهر جاي
}

// Salaries كل الموظفين ويا راتبهم هالشهر والمجدول.
func (s *Service) Salaries(ctx context.Context) ([]StaffSalary, error) {
	m := s.thisMonth()
	rows, err := s.DB.QueryContext(ctx, `SELECT a.id, a.display_name, a.active,
		(SELECT p.amount FROM payroll_salaries p WHERE p.account_id = a.id AND p.valid_from <= $1 AND (p.valid_to IS NULL OR p.valid_to >= $1)),
		n.id, n.amount, n.valid_from, n.reason, b.display_name, n.created_at
		FROM accounts a
		LEFT JOIN LATERAL (SELECT * FROM payroll_salaries p WHERE p.account_id = a.id AND p.valid_from > $1 ORDER BY p.valid_from LIMIT 1) n ON true
		LEFT JOIN accounts b ON b.id = n.created_by
		WHERE a.kind = 'staff' AND NOT a.is_owner AND (a.active OR EXISTS (SELECT 1 FROM payroll_salaries p WHERE p.account_id = a.id))
		ORDER BY a.active DESC, a.display_name`, m)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StaffSalary{}
	for rows.Next() {
		var r StaffSalary
		var nid, nreason, nby sql.NullString
		var namount sql.NullInt64
		var nfrom, nat sql.NullTime
		if err := rows.Scan(&r.AccountID, &r.Name, &r.Active, &r.Current, &nid, &namount, &nfrom, &nreason, &nby, &nat); err != nil {
			return nil, err
		}
		if nid.Valid {
			r.Next = &Salary{ID: nid.String, Amount: namount.Int64, From: fmtMonth(nfrom.Time), Reason: nreason.String, By: nby.String, At: nat.Time}
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Service) SalaryHistory(ctx context.Context, account string) ([]Salary, error) {
	if _, err := staff(ctx, s.DB, account); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT p.id, p.amount, p.valid_from, p.valid_to, p.reason, a.display_name, p.created_at
		FROM payroll_salaries p JOIN accounts a ON a.id = p.created_by WHERE p.account_id::text = $1 ORDER BY p.valid_from DESC`, account)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Salary{}
	for rows.Next() {
		var x Salary
		var from time.Time
		var to sql.NullTime
		if err := rows.Scan(&x.ID, &x.Amount, &from, &to, &x.Reason, &x.By, &x.At); err != nil {
			return nil, err
		}
		x.From = fmtMonth(from)
		if to.Valid {
			v := fmtMonth(to.Time)
			x.To = &v
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

type SalaryIn struct {
	Amount int64  `json:"amount"`
	From   string `json:"from"` // 2026-12
	Reason string `json:"reason"`
}

// SetSalary (٧.٢) راتب من شهر: اللي قبله يتسكّر بآخر الشهر اللي قبله. الشهر المقفول ما يتغير.
func (s *Service) SetSalary(ctx context.Context, by core.Actor, account string, in SalaryIn) error {
	if _, err := staff(ctx, s.DB, account); err != nil {
		return err
	}
	from, err := parseMonth(in.From)
	if err != nil {
		return err
	}
	if in.Amount <= 0 || in.Amount > MaxPay {
		return uerr{Msg: "الراتب غلط"}
	}
	if in.Reason, err = reasonOK(in.Reason); err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		// ترتيب الأقفال (C51 جولة ٣): الكشوف أول وبعدين الحساب — مثل الاعتماد (الكشف ثم إشعار الحساب)، وإلا deadlock
		if err := holdRuns(ctx, tx, from); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `SELECT 1 FROM accounts WHERE id = $1 FOR UPDATE`, account); err != nil {
			return err
		}
		locked, err := lastLocked(ctx, tx)
		if err != nil {
			return err
		}
		if !from.After(locked) {
			return uerr{Msg: "كشف " + fmtMonth(locked) + " مقفول — الراتب من الشهر اللي بعده"}
		}
		var later bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM payroll_salaries WHERE account_id = $1 AND valid_from >= $2)`, account, from).Scan(&later); err != nil {
			return err
		}
		if later {
			return uerr{Msg: "اكو راتب من هالشهر أو بعده"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE payroll_salaries SET valid_to = $2 WHERE account_id = $1 AND (valid_to IS NULL OR valid_to >= $3)`, account, from.AddDate(0, 0, -1), from); err != nil {
			return err
		}
		var id string
		if err := tx.QueryRowContext(ctx, `INSERT INTO payroll_salaries (account_id, amount, valid_from, reason, created_by) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			account, in.Amount, from, in.Reason, by.ID).Scan(&id); err != nil {
			return err
		}
		return record(ctx, tx, by, "salary", id, map[string]any{"account": account, "from": in.From}, in.Reason)
	})
}

// salaryAt راتب الموظف بشهر m (صفر إذا ماكو).
func salaryAt(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, account string, m time.Time) (int64, error) {
	var v int64
	err := q.QueryRowContext(ctx, `SELECT amount FROM payroll_salaries WHERE account_id::text = $1 AND valid_from <= $2 AND (valid_to IS NULL OR valid_to >= $2)`, account, m).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return v, err
}
