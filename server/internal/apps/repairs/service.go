// Package repairs — صيانة الأجهزة بالورشة (rules/REPAIRS.md — ت٧٢، مثل القديم «صيانة الاجهزة»):
// الزبون يجيب جهازه (كاميرا، إنذار، بصمة…) ← نسجّله بموعد ← نستلمه ← نسلّمه ويا شنو انسوى، أو إلغاء بسبب.
package repairs

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/apps/customers"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

type Service struct {
	DB  *sql.DB
	Now func() time.Time
}

func New(db *sql.DB) *Service { return &Service{DB: db, Now: time.Now} }

type uerr = httpx.UserError

var errNo = httpx.NotFound{Msg: "التذكرة مو موجودة"}

// LateDays ٢.٣ الجهاز عندنا أكثر من أسبوع = متأخر.
const LateDays = 7

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

func (s *Service) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

type In struct {
	CustomerID  string `json:"customerId"`
	Device      string `json:"device"`
	Serial      string `json:"serial"`
	Problem     string `json:"problem"`
	Appointment string `json:"appointment"`
}

func opt(s string) any {
	if s = strings.TrimSpace(s); s == "" {
		return nil
	}
	return s
}

// Create ١ تذكرة جديدة لزبون فعّال (مو مدموج).
func (s *Service) Create(ctx context.Context, by core.Actor, in In) (string, string, error) {
	in.Device, in.Problem, in.Serial = strings.TrimSpace(in.Device), strings.TrimSpace(in.Problem), strings.TrimSpace(in.Serial)
	if l := utf8.RuneCountInString(in.Device); l < 2 || l > 120 {
		return "", "", uerr{Msg: "اكتب نوع الجهاز (مثلاً: كاميرا هيك فيجن)"}
	}
	if l := utf8.RuneCountInString(in.Problem); l < 3 || l > 1000 {
		return "", "", uerr{Msg: "اكتب المشكلة"}
	}
	if utf8.RuneCountInString(in.Serial) > 80 {
		return "", "", uerr{Msg: "السيريال طويل"}
	}
	var appt any
	if in.Appointment != "" {
		d, err := clock.ParseDay(in.Appointment)
		if err != nil {
			return "", "", uerr{Msg: "الموعد لازم تاريخ"}
		}
		if d.Before(clock.Day(s.now())) {
			return "", "", uerr{Msg: "الموعد فات"}
		}
		appt = clock.Format(d)
	}
	var id, code string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var ok bool // FOR SHARE: الدمج أو الإيقاف بنفس اللحظة ينتظر (مراجعة 12-04)
		err := tx.QueryRowContext(ctx, `SELECT active AND merged_into IS NULL FROM customers WHERE id::text = $1 FOR SHARE`, in.CustomerID).Scan(&ok)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if !ok {
			return uerr{Msg: "اختار الزبون"}
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO repair_tickets (customer_id, device, serial, problem, appointment, created_by, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id, code`,
			in.CustomerID, in.Device, opt(in.Serial), in.Problem, appt, by.ID, s.now()).Scan(&id, &code); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "repair_ticket", TargetID: id, Changes: map[string]any{"code": code, "customer": in.CustomerID, "device": in.Device}}))
	})
	return id, code, err
}

type StepIn struct {
	Step string `json:"step"` // receive · deliver · cancel
	Note string `json:"note"` // deliver: شنو انسوى · cancel: السبب
}

// Step ٢ استلمنا ← سلّمنا (ويا شنو انسوى)، أو إلغاء بسبب (قبل التسليم).
func (s *Service) Step(ctx context.Context, by core.Actor, id string, in StepIn) error {
	in.Note = strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(in.Note) > 1000 {
		return uerr{Msg: "الملاحظة طويلة"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var st string
		err := tx.QueryRowContext(ctx, `SELECT status FROM repair_tickets WHERE id::text = $1 FOR UPDATE`, id).Scan(&st)
		if errors.Is(err, sql.ErrNoRows) {
			return errNo
		}
		if err != nil {
			return err
		}
		now := s.now()
		var q string
		args := []any{id, now, by.ID}
		switch in.Step {
		case "receive":
			if st != "new" {
				return uerr{Msg: "الجهاز مستلم أو التذكرة مسكّرة"}
			}
			q = `UPDATE repair_tickets SET status = 'received', received_at = $2, received_by = $3 WHERE id::text = $1`
		case "deliver":
			if st != "received" {
				return uerr{Msg: "ما نسلّم جهاز ما استلمناه"}
			}
			if utf8.RuneCountInString(in.Note) < 3 {
				return uerr{Msg: "اكتب شنو انسوى بالجهاز"}
			}
			q = `UPDATE repair_tickets SET status = 'delivered', delivered_at = $2, delivered_by = $3, work_done = $4 WHERE id::text = $1`
			args = append(args, in.Note)
		case "cancel":
			// مراجعة 12-04: الإلغاء قبل الاستلام بس — الجهاز اللي عندنا يرجع للزبون بـ«تسليم» ويا الملاحظة (ما ينضاع أثره)
			if st != "new" {
				return uerr{Msg: "الجهاز عندنا — رجّعه للزبون بـ«تسليم» واكتب ليش ما تصلّح"}
			}
			if utf8.RuneCountInString(in.Note) < 5 {
				return uerr{Msg: "اكتب سبب الإلغاء — 5 أحرف على الأقل"}
			}
			q = `UPDATE repair_tickets SET status = 'cancelled', cancelled_at = $2, cancelled_by = $3, cancel_reason = $4 WHERE id::text = $1`
			args = append(args, in.Note)
		default:
			return uerr{Msg: "الخطوة: استلام، تسليم، أو إلغاء"}
		}
		if _, err := tx.ExecContext(ctx, q, args...); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "repair_ticket", TargetID: id, Changes: map[string]any{"step": in.Step}, Reason: in.Note}))
	})
}

type Ticket struct {
	ID          string     `json:"id"`
	Code        string     `json:"code"`
	CustomerID  string     `json:"customerId"`
	Customer    string     `json:"customer"`
	CustCode    string     `json:"customerCode"`
	Phone       string     `json:"phone"`
	Device      string     `json:"device"`
	Serial      *string    `json:"serial"`
	Problem     string     `json:"problem"`
	Appointment *string    `json:"appointment"`
	Status      string     `json:"status"`
	By          string     `json:"by"`
	At          time.Time  `json:"at"`
	ReceivedAt  *time.Time `json:"receivedAt"`
	DeliveredAt *time.Time `json:"deliveredAt"`
	WorkDone    *string    `json:"workDone"`
	CancelledAt *time.Time `json:"cancelledAt"`
	Reason      *string    `json:"cancelReason"`
	Late        bool       `json:"late"`
	Missed      bool       `json:"missed"` // موعد جلب الجهاز فات وما وصل
}

// List ٢ المفتوحة كلها (المتأخر أول)، والمسكّرة آخر 60 يوم. q: رقم التذكرة، الجهاز، السيريال، الزبون أو هاتفه.
func (s *Service) List(ctx context.Context, q string) ([]Ticket, error) {
	q = strings.TrimSpace(q)
	rows, err := s.DB.QueryContext(ctx, `SELECT t.id, t.code, c.id, c.name, c.code, c.phone, t.device, t.serial, t.problem, to_char(t.appointment, 'YYYY-MM-DD'), t.status, a.display_name, t.created_at,
			t.received_at, t.delivered_at, t.work_done, t.cancelled_at, t.cancel_reason, t.status = 'received' AND t.received_at < $1, COALESCE(t.status = 'new' AND t.appointment < $4::date, false) -- بلا موعد = مو فايت (C21)
		FROM repair_tickets t JOIN customers c ON c.id = t.customer_id JOIN accounts a ON a.id = t.created_by
		WHERE (t.status IN ('new','received') OR COALESCE(t.delivered_at, t.cancelled_at) > $2 OR t.code = upper($3))
		  AND ($3 = '' OR t.code ILIKE '%'||$5||'%' OR t.device ILIKE '%'||$5||'%' OR t.serial ILIKE '%'||$5||'%' OR c.name ILIKE '%'||$5||'%' OR c.phone LIKE '%'||$5||'%')
		ORDER BY (t.status IN ('new','received')) DESC, t.status = 'received' AND t.received_at < $1 DESC, t.created_at DESC LIMIT 300`,
		s.now().AddDate(0, 0, -LateDays), s.now().AddDate(0, 0, -60), q, clock.Day(s.now()), httpx.LikeEscape(q)) // L28: البحث حرفي
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Ticket{}
	for rows.Next() {
		var t Ticket
		if err := rows.Scan(&t.ID, &t.Code, &t.CustomerID, &t.Customer, &t.CustCode, &t.Phone, &t.Device, &t.Serial, &t.Problem, &t.Appointment, &t.Status, &t.By, &t.At,
			&t.ReceivedAt, &t.DeliveredAt, &t.WorkDone, &t.CancelledAt, &t.Reason, &t.Late, &t.Missed); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

type Cust struct {
	ID    string `json:"id"`
	Code  string `json:"code"`
	Name  string `json:"name"`
	Phone string `json:"phone"`
}

// Customers ١ بحث الزبون للتسجيل بس: الاسم أو الكود (3 حروف+)، أو الهاتف **بالضبط**؛ والهاتف يطلع آخر 4 أرقام بس.
// مراجعة 12-04: مثل الجودة — جزء من الرقم چان يخلي الورشة تمشي على كل أرقام الزبائن.
func (s *Service) Customers(ctx context.Context, q string) ([]Cust, error) {
	q = strings.TrimSpace(q)
	out := []Cust{}
	if utf8.RuneCountInString(q) < 3 {
		return out, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, code, name, '…' || right(phone, 4) FROM customers WHERE active AND merged_into IS NULL
		AND (name ILIKE '%'||$1||'%' OR code ILIKE '%'||$1||'%' OR ($2 <> '' AND (phone = $2 OR phone2 = $2))) ORDER BY name LIMIT 15`, httpx.LikeEscape(q), customers.NormalizePhone(q))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var c Cust
		if err := rows.Scan(&c.ID, &c.Code, &c.Name, &c.Phone); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
