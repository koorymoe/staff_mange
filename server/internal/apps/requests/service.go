// Package requests — «رفع طلب للمدير» (rules/REQUESTS.md): أي موظف يرفع ملاحظة أو نقص أو طلب للمدير بالنظام
// بدل ما يدزه برا، والمدير يرد (انعمل / مرفوض بسبب) والموظف يتبلّغ. اللي بلا رد 48 ساعة يتذكّر.
package requests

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
)

// RemindAfter ٢.٣ بلا رد 48 ساعة ← تذكير (وكل 48 ساعة بعدها).
const RemindAfter = 48 * time.Hour

type Service struct {
	DB  *sql.DB
	Now func() time.Time
}

func New(db *sql.DB) *Service { return &Service{DB: db, Now: time.Now} }

type uerr = httpx.UserError

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

var PriorityAr = map[string]string{"normal": "عادي", "high": "مهم", "urgent": "عاجل"}

// inbox حاملين صندوق المدير اليوم + المالك.
func (s *Service) inbox(ctx context.Context, tx *sql.Tx) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT a.id FROM accounts a WHERE a.kind = 'staff' AND a.active
		AND (a.is_owner OR EXISTS (SELECT 1 FROM authz_live_grants(a.id, $1) g WHERE g.action = $2 AND g.scope_type = 'global')) ORDER BY a.id`, clock.Day(s.now()), string(ActInbox))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func notify(ctx context.Context, tx *sql.Tx, to []string, except, title, link, key string, high bool) error {
	for _, a := range to {
		if a == except {
			continue
		}
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: a, Category: "manager_request", Title: title, Link: link, High: high, EventKey: key + ":" + a}); err != nil {
			return err
		}
	}
	return nil
}

type In struct {
	Title    string `json:"title"`
	Details  string `json:"details"`
	Priority string `json:"priority"`
}

func (s *Service) Send(ctx context.Context, by core.Actor, in In) (string, error) {
	in.Title, in.Details = strings.TrimSpace(in.Title), strings.TrimSpace(in.Details)
	if l := utf8.RuneCountInString(in.Title); l < 3 || l > 200 {
		return "", uerr{Msg: "اكتب عنوان للطلب (3–200 حرف)"}
	}
	if utf8.RuneCountInString(in.Details) > 4000 {
		return "", uerr{Msg: "الطلب طويل هواية — اختصره"}
	}
	if in.Priority == "" {
		in.Priority = "normal"
	}
	if PriorityAr[in.Priority] == "" {
		return "", uerr{Msg: "الأولوية: عادي، مهم، عاجل"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var id, name string
	var number int
	var details any
	if in.Details != "" {
		details = in.Details
	}
	if err := tx.QueryRowContext(ctx, `INSERT INTO manager_requests (requester_id, title, details, priority, created_at) VALUES ($1, $2, $3, $4, $5)
		RETURNING id, number, (SELECT display_name FROM accounts WHERE id = $1)`, by.ID, in.Title, details, in.Priority, s.now()).Scan(&id, &number, &name); err != nil {
		return "", err
	}
	to, err := s.inbox(ctx, tx)
	if err != nil {
		return "", err
	}
	icon := map[string]string{"normal": "📨", "high": "📨❗", "urgent": "🚨"}[in.Priority]
	if err := notify(ctx, tx, to, by.ID, fmt.Sprintf("%s طلب #%d من %s: %s", icon, number, name, in.Title), "/admin/requests", "mreq:"+id, in.Priority != "normal"); err != nil {
		return "", err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActSend, TargetType: "manager_request", TargetID: id, Changes: map[string]any{"number": number, "priority": in.Priority}})); err != nil {
		return "", err
	}
	return id, tx.Commit()
}

// Handle (٢.٢) المدير يحسم: انعمل (والرد اختياري) أو مرفوض (بسبب يوصل للموظف).
func (s *Service) Handle(ctx context.Context, by core.Actor, id, status, reply string) error {
	reply = strings.TrimSpace(reply)
	if status != "done" && status != "rejected" {
		return uerr{Msg: "الحسم: انعمل أو مرفوض"}
	}
	if status == "rejected" && utf8.RuneCountInString(reply) < 3 {
		return uerr{Msg: "اكتب سبب الرفض حتى يوصل للموظف"}
	}
	if utf8.RuneCountInString(reply) > 2000 {
		return uerr{Msg: "الرد طويل"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var requester, title string
	var number int
	var rp any
	if reply != "" {
		rp = reply
	}
	// مراجعة الهجوم C53: محد يحسم طلبه هو (إلا المالك) — يروح لباقي الصندوق
	err = tx.QueryRowContext(ctx, `UPDATE manager_requests SET status = $2, reply = $3, handled_by = $4, handled_at = now() WHERE id::text = $1 AND status = 'open'
		AND (requester_id <> $4 OR $5) RETURNING requester_id, title, number`, id, status, rp, by.ID, by.IsOwner).Scan(&requester, &title, &number)
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.NotFound{Msg: "الطلب مو موجود أو انحسم"}
	}
	if err != nil {
		return err
	}
	msg := fmt.Sprintf("✅ طلبك #%d «%s» انعمل", number, title)
	if status == "rejected" {
		msg = fmt.Sprintf("❌ طلبك #%d «%s» انرفض", number, title)
	}
	if reply != "" {
		msg += ": " + reply
	}
	if err := notify(ctx, tx, []string{requester}, "", msg, "/me/requests", "mreq:"+id+":"+status, false); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActInbox, TargetType: "manager_request", TargetID: id, Changes: map[string]any{"status": status}, Reason: reply})); err != nil {
		return err
	}
	return tx.Commit()
}

// Withdraw (٢.٤) صاحبه يسحبه وهو مفتوح.
func (s *Service) Withdraw(ctx context.Context, by core.Actor, id string) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE manager_requests SET status = 'withdrawn', handled_by = $2, handled_at = now() WHERE id::text = $1 AND requester_id = $2 AND status = 'open'`, id, by.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return httpx.NotFound{Msg: "الطلب مو موجود أو انحسم"}
	}
	return nil
}

// Sweep (٢.٣) المفتوح بلا رد 48 ساعة ← تذكير للصندوق، وكل 48 ساعة بعدها.
func (s *Service) Sweep(ctx context.Context) (int, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	cut := s.now().Add(-RemindAfter)
	rows, err := tx.QueryContext(ctx, `UPDATE manager_requests m SET reminded_at = $2 FROM accounts a WHERE a.id = m.requester_id AND m.status = 'open'
		AND m.created_at < $1 AND (m.reminded_at IS NULL OR m.reminded_at < $1) RETURNING m.id, m.number, m.title, a.display_name, m.requester_id`, cut, s.now())
	if err != nil {
		return 0, err
	}
	type st struct {
		id, title, name, by string
		number              int
	}
	var list []st
	for rows.Next() {
		var x st
		if err := rows.Scan(&x.id, &x.number, &x.title, &x.name, &x.by); err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, x)
	}
	rows.Close()
	if len(list) == 0 {
		return 0, tx.Commit()
	}
	to, err := s.inbox(ctx, tx)
	if err != nil {
		return 0, err
	}
	for _, x := range list {
		if err := notify(ctx, tx, to, x.by, fmt.Sprintf("⏰ طلب #%d من %s بلا رد من يومين: %s", x.number, x.name, x.title), "/admin/requests", fmt.Sprintf("mreq:%s:remind:%d", x.id, s.now().Unix()/int64(RemindAfter/time.Second)), true); err != nil {
			return 0, err
		}
	}
	return len(list), tx.Commit()
}

type Request struct {
	ID          string     `json:"id"`
	Number      int        `json:"number"`
	RequesterID string     `json:"requesterId"`
	Requester   string     `json:"requester"`
	Title       string     `json:"title"`
	Details     *string    `json:"details"`
	Priority    string     `json:"priority"`
	Status      string     `json:"status"`
	Reply       *string    `json:"reply"`
	HandledBy   *string    `json:"handledBy"`
	HandledAt   *time.Time `json:"handledAt"`
	CreatedAt   time.Time  `json:"createdAt"`
	Stale       bool       `json:"stale"`
}

func (s *Service) list(ctx context.Context, where string, args ...any) ([]Request, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT m.id, m.number, m.requester_id, a.display_name, m.title, m.details, m.priority, m.status, m.reply, h.display_name, m.handled_at, m.created_at
		FROM manager_requests m JOIN accounts a ON a.id = m.requester_id LEFT JOIN accounts h ON h.id = m.handled_by WHERE `+where+`
		ORDER BY (m.status = 'open') DESC, CASE m.priority WHEN 'urgent' THEN 0 WHEN 'high' THEN 1 ELSE 2 END, m.created_at DESC LIMIT 300`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Request{}
	for rows.Next() {
		var r Request
		if err := rows.Scan(&r.ID, &r.Number, &r.RequesterID, &r.Requester, &r.Title, &r.Details, &r.Priority, &r.Status, &r.Reply, &r.HandledBy, &r.HandledAt, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.Stale = r.Status == "open" && s.now().Sub(r.CreatedAt) > RemindAfter
		out = append(out, r)
	}
	return out, rows.Err()
}

// Mine (٢.٤) طلباته هو.
func (s *Service) Mine(ctx context.Context, by core.Actor) ([]Request, error) {
	return s.list(ctx, `m.requester_id = $1`, by.ID)
}

// Inbox (٢.٢) المفتوح كله، والمحسوم آخر 60 يوم — بلا طلباته هو (C53؛ هذني بـ«طلباتي»)، إلا المالك.
func (s *Service) Inbox(ctx context.Context, by core.Actor) ([]Request, error) {
	return s.list(ctx, `(m.status = 'open' OR m.handled_at > $1::timestamptz - interval '60 days') AND (m.requester_id <> $2 OR $3)`, s.now(), by.ID, by.IsOwner)
}
