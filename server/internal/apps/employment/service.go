// Package employment — عقود الموظفين (rules/EMPLOYMENT.md — ت٧١، على قرار (ع) 11-08 «محد چان يذكّر بانتهاء العقود»):
// البداية والنهاية (أو مفتوح)، التجديد عقد جديد، والغلط يلغى بسبب. قبل الانتهاء بشهر تنبيه، وأسبوعياً اللي بلا عقد.
package employment

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/apps/notifications"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"

	"github.com/lib/pq"
)

type Service struct {
	DB  *sql.DB
	Now func() time.Time
}

func New(db *sql.DB) *Service { return &Service{DB: db, Now: time.Now} }

type uerr = httpx.UserError

var KindAr = map[string]string{"probation": "تجربة", "fixed": "محدد المدة", "open": "مفتوح (بلا نهاية)"}

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

type Row struct {
	AccountID  string  `json:"accountId"`
	Name       string  `json:"name"`
	ContractID *string `json:"contractId"`
	Kind       *string `json:"kind"`
	Starts     *string `json:"startsOn"`
	Ends       *string `json:"endsOn"`
	Next       *string `json:"nextStarts"`
	Hired      *string `json:"hiredOn"`
	Status     string  `json:"status"`
	DaysLeft   *int    `json:"daysLeft"`
}

// List ٢ كل الموظفين الفعّالين (بلا المالك) وحالة عقودهم اليوم.
func (s *Service) List(ctx context.Context) ([]Row, error) {
	day := clock.Day(s.now())
	rows, err := s.DB.QueryContext(ctx, `SELECT st.account_id, a.display_name, st.contract_id, st.kind, to_char(st.starts_on, 'YYYY-MM-DD'), to_char(st.ends_on, 'YYYY-MM-DD'),
			to_char(st.next_starts, 'YYYY-MM-DD'), to_char(st.hired_on, 'YYYY-MM-DD'), st.status, st.ends_on - $1::date
		FROM employment_status($1) st JOIN accounts a ON a.id = st.account_id
		ORDER BY CASE st.status WHEN 'expiring' THEN 0 WHEN 'expired' THEN 1 WHEN 'none' THEN 2 WHEN 'upcoming' THEN 3 ELSE 4 END, st.ends_on NULLS LAST, a.display_name`, day)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Row{}
	for rows.Next() {
		var r Row
		if err := rows.Scan(&r.AccountID, &r.Name, &r.ContractID, &r.Kind, &r.Starts, &r.Ends, &r.Next, &r.Hired, &r.Status, &r.DaysLeft); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

type Contract struct {
	ID         string     `json:"id"`
	Kind       string     `json:"kind"`
	Starts     string     `json:"startsOn"`
	Ends       *string    `json:"endsOn"`
	Note       *string    `json:"note"`
	By         string     `json:"by"`
	At         time.Time  `json:"at"`
	VoidedAt   *time.Time `json:"voidedAt"`
	VoidedBy   *string    `json:"voidedBy"`
	VoidReason *string    `json:"voidReason"`
}

func staffOK(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, acc string) error {
	var ok bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id::text = $1 AND kind = 'staff' AND NOT is_owner)`, acc).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return httpx.NotFound{Msg: "الموظف مو موجود"}
	}
	return nil
}

// History ٢ عقود الموظف كلها (ويا الملغية).
func (s *Service) History(ctx context.Context, acc string) ([]Contract, error) {
	if err := staffOK(ctx, s.DB, acc); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT c.id, c.kind, to_char(c.starts_on, 'YYYY-MM-DD'), to_char(c.ends_on, 'YYYY-MM-DD'), c.note, b.display_name, c.created_at, c.voided_at, v.display_name, c.void_reason
		FROM employment_contracts c JOIN accounts b ON b.id = c.created_by LEFT JOIN accounts v ON v.id = c.voided_by
		WHERE c.account_id::text = $1 ORDER BY c.starts_on DESC, c.created_at DESC`, acc)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Contract{}
	for rows.Next() {
		var c Contract
		if err := rows.Scan(&c.ID, &c.Kind, &c.Starts, &c.Ends, &c.Note, &c.By, &c.At, &c.VoidedAt, &c.VoidedBy, &c.VoidReason); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

type In struct {
	Kind   string `json:"kind"`
	Starts string `json:"startsOn"`
	Ends   string `json:"endsOn"`
	Note   string `json:"note"`
}

// Add ١ عقد جديد (أول عقد أو تجديد) — ما يتداخل ويا عقد ثاني.
func (s *Service) Add(ctx context.Context, by core.Actor, acc string, in In) (string, error) {
	if _, ok := KindAr[in.Kind]; !ok {
		return "", uerr{Msg: "نوع العقد: تجربة، محدد المدة، أو مفتوح"}
	}
	st, err := clock.ParseDay(in.Starts)
	if err != nil {
		return "", uerr{Msg: "تاريخ البداية لازم"}
	}
	// مراجعة الهجوم L55: تواريخ معقولة — 1900→9999 چان «ساري» للأبد وتنبيه الانتهاء ما يوصل
	if today := clock.Day(s.now()); st.Year() < 2000 || st.After(today.AddDate(1, 0, 0)) {
		return "", uerr{Msg: "تاريخ البداية من 2000 لحد سنة من اليوم"}
	}
	var end any
	if in.Kind == "open" {
		if in.Ends != "" {
			return "", uerr{Msg: "العقد المفتوح بلا تاريخ نهاية"}
		}
	} else {
		e, err := clock.ParseDay(in.Ends)
		if err != nil {
			return "", uerr{Msg: "تاريخ النهاية لازم (أو اختار «مفتوح»)"}
		}
		if e.Before(st) {
			return "", uerr{Msg: "النهاية قبل البداية"}
		}
		if e.After(st.AddDate(5, 0, 0)) {
			return "", uerr{Msg: "العقد المحدد لحد 5 سنين (الأطول = «مفتوح»)"}
		}
		end = clock.Format(e)
	}
	in.Note = strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(in.Note) > 500 {
		return "", uerr{Msg: "الملاحظة طويلة"}
	}
	var note any
	if in.Note != "" {
		note = in.Note
	}
	var id string
	err = s.tx(ctx, func(tx *sql.Tx) error {
		if err := staffOK(ctx, tx, acc); err != nil {
			return err
		}
		err := tx.QueryRowContext(ctx, `INSERT INTO employment_contracts (account_id, kind, starts_on, ends_on, note, created_by, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
			acc, in.Kind, clock.Format(st), end, note, by.ID, s.now()).Scan(&id)
		var pe *pq.Error
		if errors.As(err, &pe) && pe.Constraint == "employment_no_overlap" {
			return uerr{Msg: "يتداخل ويا عقد ثاني إله — التجديد يبدي من اليوم اللي بعد نهاية العقد الحالي"}
		}
		if err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "employment_contract", TargetID: id,
			Changes: map[string]any{"account": acc, "kind": in.Kind, "starts": clock.Format(st), "ends": end}}))
	})
	return id, err
}

// Void ١.٣ يلغي عقد انسجل غلط — بسبب (5 أحرف+)، ويبقى بالسجل.
func (s *Service) Void(ctx context.Context, by core.Actor, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < 5 {
		return uerr{Msg: "اكتب سبب الإلغاء — 5 أحرف على الأقل"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE employment_contracts SET voided_at = $2, voided_by = $3, void_reason = $4 WHERE id::text = $1 AND voided_at IS NULL`, id, s.now(), by.ID, reason)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return httpx.NotFound{Msg: "العقد مو موجود أو ملغى"}
		}
		return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActManage, TargetType: "employment_contract", TargetID: id, Changes: map[string]any{"voided": true}, Reason: reason}))
	})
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

// Sweep ٣ التنبيهات: ينتهي خلال 30 يوم بلا تجديد ← حاملين الصلاحية والمالك، مرة لكل تاريخ نهاية؛
// وأول دورة بكل أسبوع: عدد اللي بلا عقد (بلا أسماء بالعنوان — الأسماء بالصفحة).
func (s *Service) Sweep(ctx context.Context) (expiring, missing int, err error) {
	now := s.now()
	day := clock.Day(now)
	err = s.tx(ctx, func(tx *sql.Tx) error {
		// المستلمين: المالك وحاملين المنحة العامة بس — مثل الراوتر (مراجعة 12-04: المنحة بنطاق وحدة چانت توصلها أسماء)
		rows, err := tx.QueryContext(ctx, `SELECT DISTINCT a.id FROM accounts a WHERE a.kind = 'staff' AND a.active AND (a.is_owner
			OR EXISTS (SELECT 1 FROM authz_live_grants(a.id, $1) g WHERE g.action = $2 AND g.scope_type = 'global'))`, day, string(ActManage))
		if err != nil {
			return err
		}
		var to []string
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				rows.Close()
				return err
			}
			to = append(to, v)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		type exp struct{ acc, name, end string }
		var list []exp
		er, err := tx.QueryContext(ctx, `SELECT st.account_id, a.display_name, to_char(st.ends_on, 'YYYY-MM-DD') FROM employment_status($1) st JOIN accounts a ON a.id = st.account_id WHERE st.status = 'expiring'`, day)
		if err != nil {
			return err
		}
		for er.Next() {
			var x exp
			if err := er.Scan(&x.acc, &x.name, &x.end); err != nil {
				er.Close()
				return err
			}
			list = append(list, x)
		}
		er.Close()
		if err := er.Err(); err != nil {
			return err
		}
		for _, x := range list {
			end, _ := clock.ParseDay(x.end)
			days := int(end.Sub(day).Hours() / 24)
			// ٣.١ مرة لكل تاريخ نهاية، ومرة ثانية «مهم» بآخر أسبوع (مراجعة 12-04: چان التنبيه المهم ما يطلع أبداً)
			key := "employment:expiring:" + x.acc + ":" + x.end
			if days <= 7 {
				key += ":week"
			}
			for _, r := range to {
				if err := notifications.Notify(ctx, tx, notifications.New{AccountID: r, Category: "employment", High: days <= 7,
					Title: fmt.Sprintf("📅 عقد %s ينتهي %s (بعد %d يوم) — جدّده أو قرر", x.name, x.end, days), Link: "/admin/employment",
					EventKey: key + ":" + r}); err != nil {
					return err
				}
			}
		}
		expiring = len(list)
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM employment_status($1) WHERE status IN ('none','expired')`, day).Scan(&missing); err != nil {
			return err
		}
		if missing > 0 {
			y, w := day.ISOWeek()
			for _, r := range to {
				if err := notifications.Notify(ctx, tx, notifications.New{AccountID: r, Category: "employment",
					Title: fmt.Sprintf("📅 %d موظف بلا عقد ساري — سجّل عقودهم", missing), Link: "/admin/employment",
					EventKey: fmt.Sprintf("employment:missing:%d-%02d:%s", y, w, r)}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return
}
