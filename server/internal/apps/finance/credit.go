package finance

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

// ═══ ٢ الآجل ═══

type Credit struct {
	ID        string     `json:"id"`
	BookingID string     `json:"bookingId"`
	Booking   string     `json:"booking"`
	Customer  string     `json:"customer"`
	Phone     string     `json:"phone"`
	Amount    int64      `json:"amount"`
	Paid      int64      `json:"paid"`
	Remaining int64      `json:"remaining"`
	Status    string     `json:"status"`
	AgeDays   int        `json:"ageDays"`
	Overdue   bool       `json:"overdue"`
	OpenedAt  time.Time  `json:"openedAt"`
	ClosedAt  *time.Time `json:"closedAt"`
	Payments  []CPay     `json:"payments,omitempty"`
}

type CPay struct {
	ID     string    `json:"id"`
	Amount int64     `json:"amount"`
	PaidOn time.Time `json:"paidOn"`
	Note   *string   `json:"note"`
	Status string    `json:"status"`
	Reason *string   `json:"reason"`
	By     string    `json:"by"`
}

const paidSQL = `(SELECT COALESCE(sum(p.amount), 0) FROM credit_payments p WHERE p.credit_id = c.id AND p.status = 'active')`

// Credits (٢.٢) open = المفتوح (الافتراضي) · paid · all.
func (s *Service) Credits(ctx context.Context, status string) ([]Credit, error) {
	where, order := `c.status = 'open'`, `c.opened_at` // المفتوح: الأقدم أول (المتأخر)
	switch status {
	case "paid":
		where, order = `c.status = 'paid'`, `c.opened_at DESC`
	case "all":
		where, order = `c.status <> 'void'`, `c.opened_at DESC`
	}
	return s.credits(ctx, where+` ORDER BY `+order+` LIMIT 500`)
}

func (s *Service) credits(ctx context.Context, tail string, args ...any) ([]Credit, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT c.id, c.booking_id, b.code, cu.name, cu.phone, c.amount, `+paidSQL+`, c.status,
		GREATEST(0, ($1::date - (c.opened_at AT TIME ZONE 'Asia/Baghdad')::date)), f.credit_overdue_days, c.opened_at, c.closed_at
		FROM credits c JOIN bookings b ON b.id = c.booking_id JOIN customers cu ON cu.id = c.customer_id CROSS JOIN finance_config f
		WHERE `+tail, append([]any{s.today()}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Credit{}
	for rows.Next() {
		var c Credit
		var limit int
		if err := rows.Scan(&c.ID, &c.BookingID, &c.Booking, &c.Customer, &c.Phone, &c.Amount, &c.Paid, &c.Status, &c.AgeDays, &limit, &c.OpenedAt, &c.ClosedAt); err != nil {
			return nil, err
		}
		c.Remaining = c.Amount - c.Paid
		c.Overdue = c.Status == "open" && c.AgeDays >= limit
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) CreditDetail(ctx context.Context, id string) (Credit, error) {
	// مراجعة 12-04: بالمعرّف مباشرة (القائمة إلها حد 500 — الأحدث چان يطلع «مو موجود»)
	list, err := s.credits(ctx, `c.status <> 'void' AND c.id::text = $2`, id)
	if err != nil {
		return Credit{}, err
	}
	for _, c := range list {
		if c.ID == id {
			rows, err := s.DB.QueryContext(ctx, `SELECT p.id, p.amount, p.paid_on, p.note, p.status, p.reason, a.display_name FROM credit_payments p JOIN accounts a ON a.id = p.by_id
				WHERE p.credit_id::text = $1 ORDER BY p.paid_on, p.at`, id)
			if err != nil {
				return c, err
			}
			defer rows.Close()
			c.Payments = []CPay{}
			for rows.Next() {
				var p CPay
				if err := rows.Scan(&p.ID, &p.Amount, &p.PaidOn, &p.Note, &p.Status, &p.Reason, &p.By); err != nil {
					return c, err
				}
				c.Payments = append(c.Payments, p)
			}
			return c, rows.Err()
		}
	}
	return Credit{}, httpx.NotFound{Msg: "الآجل مو موجود"}
}

type PayIn struct {
	Amount int64  `json:"amount"`
	PaidOn string `json:"paidOn"`
	Note   string `json:"note"`
}

// Pay (٢.١) دفعة على الآجل — جزئية أو كاملة، ما تعبر الباقي. التسديد الكامل يسكّر الآجل.
func (s *Service) Pay(ctx context.Context, by core.Actor, id string, in PayIn) error {
	in.Note = strings.TrimSpace(in.Note)
	day, err := clock.ParseDay(in.PaidOn)
	if err != nil || day.After(s.today()) {
		return uerr{Msg: "تاريخ الدفعة غلط (ما يكون بالمستقبل)"}
	}
	if in.Amount <= 0 || utf8.RuneCountInString(in.Note) > 500 {
		return uerr{Msg: "المبلغ أكبر من صفر"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var amount, paid int64
		var st string
		var opened time.Time
		// مراجعة الهجوم C1: القفل أول وبعدين المجموع بجملة ثانية — بنفس الجملة المجموع ينحسب من لقطة قبل انتظار القفل
		// فدفعتين بنفس اللحظة تعبر الباقي
		err := tx.QueryRowContext(ctx, `SELECT c.amount, c.status, c.opened_at FROM credits c WHERE c.id::text = $1 FOR UPDATE`, id).Scan(&amount, &st, &opened)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.NotFound{Msg: "الآجل مو موجود"}
		}
		if err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(sum(amount), 0) FROM credit_payments WHERE credit_id::text = $1 AND status = 'active'`, id).Scan(&paid); err != nil {
			return err
		}
		if st != "open" {
			return uerr{Msg: "الآجل مو مفتوح"}
		}
		if day.Before(clock.Day(opened)) { // مراجعة 12-04: دفعة قبل ما ينفتح الآجل تنقل الإيراد لشهر فات
			return uerr{Msg: "تاريخ الدفعة قبل ما ينفتح الآجل (" + clock.Format(clock.Day(opened)) + ")"}
		}
		if in.Amount > amount-paid {
			return uerr{Msg: fmt.Sprintf("الباقي %d بس", amount-paid)}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO credit_payments (credit_id, amount, paid_on, note, by_id) VALUES ($1, $2, $3, $4, $5)`, id, in.Amount, day, nz(in.Note), by.ID); err != nil {
			return err
		}
		if paid+in.Amount == amount {
			if _, err := tx.ExecContext(ctx, `UPDATE credits SET status = 'paid', closed_at = now() WHERE id::text = $1`, id); err != nil {
				return err
			}
		}
		return record(ctx, tx, by, ActAudit, "credit", id, in, "")
	})
}

// CancelPayment دفعة غلط تتلغى بسبب (ما تنحذف)، والآجل المسدد يرجع مفتوح.
func (s *Service) CancelPayment(ctx context.Context, by core.Actor, payment, reason string) error {
	reason, err := reasonOK(reason)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		// مراجعة 12-04: الآجل ينقفل أول (نفس ترتيب Pay) — بدونه دفعة جديدة بنفس اللحظة تسكّره «مسدد» وبيه باقي
		var credit string
		err := tx.QueryRowContext(ctx, `SELECT c.id FROM credits c JOIN credit_payments p ON p.credit_id = c.id WHERE p.id::text = $1 FOR UPDATE OF c`, payment).Scan(&credit)
		if errors.Is(err, sql.ErrNoRows) {
			return uerr{Msg: "الدفعة مو موجودة أو ملغية"}
		}
		if err != nil {
			return err
		}
		err = tx.QueryRowContext(ctx, `UPDATE credit_payments SET status = 'cancelled', reason = $2 WHERE id::text = $1 AND status = 'active' RETURNING credit_id`, payment, reason).Scan(&credit)
		if errors.Is(err, sql.ErrNoRows) {
			return uerr{Msg: "الدفعة مو موجودة أو ملغية"}
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE credits SET status = 'open', closed_at = NULL WHERE id = $1 AND status = 'paid'`, credit); err != nil {
			return err
		}
		return record(ctx, tx, by, ActAudit, "credit", credit, map[string]any{"cancel_payment": payment}, reason)
	})
}

// Sweep (٢.٢) الآجل المفتوح أكثر من credit_overdue_days ← المحاسبين، مرة وحدة لكل آجل.
func (s *Service) Sweep(ctx context.Context) (int, error) {
	n := 0
	err := s.tx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT c.id, b.code, c.amount - `+paidSQL+` FROM credits c JOIN bookings b ON b.id = c.booking_id CROSS JOIN finance_config f
			WHERE c.status = 'open' AND c.opened_at < $1::timestamptz - make_interval(days => f.credit_overdue_days)`, s.now())
		if err != nil {
			return err
		}
		type due struct {
			id, code string
			left     int64
		}
		var list []due
		for rows.Next() {
			var d due
			if err := rows.Scan(&d.id, &d.code, &d.left); err != nil {
				rows.Close()
				return err
			}
			list = append(list, d)
		}
		rows.Close()
		if len(list) == 0 {
			return nil
		}
		to, err := s.holders(ctx, tx, ActAudit)
		if err != nil {
			return err
		}
		for _, d := range list {
			if err := notifyAll(ctx, tx, to, fmt.Sprintf("آجل متأخر: الحجز %s باقي %d", d.code, d.left), "/admin/credits", "fin-overdue:"+d.id); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	return n, err
}

// ═══ ٦.١ الإيراد — المقبوض فعلاً، تعريف واحد ═══

type Revenue struct {
	From          string        `json:"from"`
	To            string        `json:"to"`
	Bookings      int64         `json:"bookings"` // مستلم الحجوزات المدققة المعتمدة (بيوم الاعتماد)
	Credit        int64         `json:"credit"`   // دفعات الآجل (بيوم الدفع)
	Projects      int64         `json:"projects"` // دفعات المشاريع المؤكدة (بيوم الدفع)
	Total         int64         `json:"total"`
	ByCoordinator []Coordinator `json:"byCoordinator"` // ٦.٢ الحجوزات حسب المنسق اللي ثبّتها
}

type Coordinator struct {
	Name     string `json:"name"`
	Amount   int64  `json:"amount"`
	Bookings int    `json:"bookings"`
}

// ApprovedNow شرط «التدقيق المعتمد لجولة الحجز الحالية» على alias التدقيق — الحجز المنعاد فتحه (جولة جديدة) ينسحب اعتماده
// من الإيراد وأهداف الكادر والتقييم لحد ما ينعاد تدقيقه ويتعتمد (مراجعة الهجوم C38). كل من يجمع المستلم المعتمد يستعمله.
func ApprovedNow(a string) string {
	return a + `.status = 'approved' AND ` + a + `.round = (SELECT rb.round FROM bookings rb WHERE rb.id = ` + a + `.booking_id)`
}

var currentApproved = ApprovedNow("ba")

// RevenueOf الدالة الوحيدة للإيراد — كل تقرير يستعملها. الملغي واللي بالانتظار ما ينحسب أبداً.
func RevenueOf(ctx context.Context, x interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, from, to time.Time) (bookings, credit, projects int64, err error) {
	err = x.QueryRowContext(ctx, `SELECT
		(SELECT COALESCE(sum(ba.received), 0) FROM booking_audits ba WHERE `+currentApproved+` AND ba.approved_at >= $1 AND ba.approved_at < $2),
		(SELECT COALESCE(sum(p.amount), 0) FROM credit_payments p WHERE p.status = 'active' AND p.paid_on >= $3::date AND p.paid_on < $4::date),
		(SELECT COALESCE(sum(y.amount), 0) FROM project_payments y WHERE y.status = 'confirmed' AND y.paid_on >= $3::date AND y.paid_on < $4::date)`,
		from, to, from.In(clock.Baghdad).Format("2006-01-02"), to.In(clock.Baghdad).Format("2006-01-02")).
		Scan(&bookings, &credit, &projects)
	return
}

func (s *Service) Revenue(ctx context.Context, from, to string) (Revenue, error) {
	r := Revenue{From: from, To: to, ByCoordinator: []Coordinator{}}
	f, t, err := dayRange(from, to)
	if err != nil {
		return r, err
	}
	if r.Bookings, r.Credit, r.Projects, err = RevenueOf(ctx, s.DB, f, t); err != nil {
		return r, err
	}
	r.Total = r.Bookings + r.Credit + r.Projects
	// مراجعة 12-04 (ثانية): دفعات الآجل تروح لنفس المنسّق اللي ثبّت الحجز (٦.٢ — چانت تطلع من الصفوف فما تطابق المجموع)،
	// والتجميع بالحساب مو بالاسم (اسمين متشابهين چانوا ينجمعون)
	rows, err := s.DB.QueryContext(ctx, `WITH src AS (
			SELECT ba.booking_id, ba.received AS amt, 1 AS n FROM booking_audits ba WHERE `+currentApproved+` AND ba.approved_at >= $1 AND ba.approved_at < $2
			UNION ALL
			SELECT c.booking_id, p.amount, 0 FROM credit_payments p JOIN credits c ON c.id = p.credit_id
			WHERE p.status = 'active' AND p.paid_on >= $3::date AND p.paid_on < $4::date),
		who AS (SELECT src.amt, src.n, (SELECT e.by_id FROM booking_events e WHERE e.booking_id = src.booking_id AND e.to_status = 'confirmed' AND e.data ? 'crew' ORDER BY e.id DESC LIMIT 1) AS by_id FROM src)
		SELECT COALESCE(a.display_name, 'بلا تثبيت'), sum(who.amt), sum(who.n)::int
		FROM who LEFT JOIN accounts a ON a.id = who.by_id GROUP BY who.by_id, a.display_name ORDER BY 2 DESC`,
		f, t, f.In(clock.Baghdad).Format("2006-01-02"), t.In(clock.Baghdad).Format("2006-01-02"))
	if err != nil {
		return r, err
	}
	defer rows.Close()
	for rows.Next() {
		var c Coordinator
		if err := rows.Scan(&c.Name, &c.Amount, &c.Bookings); err != nil {
			return r, err
		}
		r.ByCoordinator = append(r.ByCoordinator, c)
	}
	return r, rows.Err()
}

// ═══ الإعدادات ═══

type Config struct {
	CreditOverdueDays int   `json:"creditOverdueDays"`
	ExpenseLimit      int64 `json:"expenseLimit"` // ٣.٢ رئيس الحسابات لحد هنا
	VoucherLimit      int64 `json:"voucherLimit"` // ٥.٢ الحسابات لحد هنا
}

func (s *Service) Config(ctx context.Context) (Config, error) {
	var c Config
	err := s.DB.QueryRowContext(ctx, `SELECT credit_overdue_days, expense_limit, voucher_limit FROM finance_config WHERE id = 1`).Scan(&c.CreditOverdueDays, &c.ExpenseLimit, &c.VoucherLimit)
	return c, err
}

func (s *Service) SetConfig(ctx context.Context, by core.Actor, c Config) error {
	if c.CreditOverdueDays < 1 || c.CreditOverdueDays > 365 {
		return uerr{Msg: "الأيام من 1 لـ365"}
	}
	if c.ExpenseLimit < 0 || c.VoucherLimit < 0 {
		return uerr{Msg: "السقوف ما تكون بالسالب"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE finance_config SET credit_overdue_days = $1, expense_limit = $3, voucher_limit = $4, updated_by = $2, updated_at = now() WHERE id = 1`, c.CreditOverdueDays, by.ID, c.ExpenseLimit, c.VoucherLimit); err != nil {
			return err
		}
		return record(ctx, tx, by, ActSettings, "finance_config", "1", c, "")
	})
}
