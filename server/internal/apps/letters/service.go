// Package letters — الكتب الرسمية (rules/LETTERS.md — مسودة ت٦٣ على القديم EmployeeLetter):
// الموظف يقدّم كتاب رسمي موجّه لجهة بالإدارة، والإدارة توافق أو ترفض بسبب، والموافق عليه ينطبع بترويسة.
package letters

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

// Addressees ١.١ الجهات (نفس القديم).
var Addressees = []string{
	"السيد المدير المحترم",
	"السيد المالك المحترم",
	"السيد مدير الموارد البشرية المحترم",
	"السيد المسؤول المالي المحترم",
	"السيد مسؤول الوحدة المحترم",
}

type Service struct {
	DB  *sql.DB
	Now func() time.Time
}

func New(db *sql.DB) *Service { return &Service{DB: db, Now: time.Now} }

type uerr = httpx.UserError

var errNo = httpx.NotFound{Msg: "الكتاب مو موجود"}

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

func notify(ctx context.Context, tx *sql.Tx, to []string, except, title, link, key string) error {
	for _, a := range to {
		if a == except {
			continue
		}
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: a, Category: "letter", Title: title, Link: link, EventKey: key + ":" + a}); err != nil {
			return err
		}
	}
	return nil
}

// deciders ٢ حاملين letters.decide والمالك.
func (s *Service) deciders(ctx context.Context, tx *sql.Tx) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT a.id FROM accounts a WHERE a.kind = 'staff' AND a.active
		AND (a.is_owner OR EXISTS (SELECT 1 FROM authz_live_grants(a.id, $1) g WHERE g.action = $2 AND g.scope_type = 'global')) ORDER BY a.id`, clock.Day(s.now()), string(ActDecide))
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

type In struct {
	AddressedTo string `json:"addressedTo"`
	Subject     string `json:"subject"`
	Body        string `json:"body"`
}

// Send ١ الموظف يقدّم — الإدارة تتبلّغ فوراً. المنصب يوم التقديم ينحفظ للترويسة.
func (s *Service) Send(ctx context.Context, by core.Actor, in In) (string, error) {
	in.Subject, in.Body, in.AddressedTo = strings.TrimSpace(in.Subject), strings.TrimSpace(in.Body), strings.TrimSpace(in.AddressedTo)
	if l := utf8.RuneCountInString(in.Subject); l < 3 || l > 200 {
		return "", uerr{Msg: "اكتب موضوع الكتاب"}
	}
	if l := utf8.RuneCountInString(in.Body); l < 10 || l > 5000 {
		return "", uerr{Msg: "اكتب تفاصيل الكتاب — سطر واحد ما يوضّح شي للإدارة"}
	}
	if in.AddressedTo == "" {
		in.AddressedTo = Addressees[0]
	}
	ok := false
	for _, a := range Addressees {
		ok = ok || a == in.AddressedTo
	}
	if !ok {
		return "", uerr{Msg: "الجهة مو من القائمة"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var id, code, name string
	if err := tx.QueryRowContext(ctx, `INSERT INTO employee_letters (account_id, addressed_to, subject, body, job_title, created_at)
		VALUES ($1, $2, $3, $4, (SELECT string_agg(DISTINCT p.name_ar, ' / ') FROM org_effective_assignments($6::date) ea JOIN org_positions p ON p.id = ea.position_id WHERE ea.account_id = $1), $5)
		RETURNING id, code, (SELECT display_name FROM accounts WHERE id = $1)`, by.ID, in.AddressedTo, in.Subject, in.Body, s.now(), clock.Day(s.now())).Scan(&id, &code, &name); err != nil {
		return "", err
	}
	to, err := s.deciders(ctx, tx)
	if err != nil {
		return "", err
	}
	if err := notify(ctx, tx, to, by.ID, fmt.Sprintf("📄 كتاب %s من %s: %s", code, name, in.Subject), "/admin/letters", "letter:"+id); err != nil {
		return "", err
	}
	return id, tx.Commit()
}

// Decide ٢.١ موافقة أو رفض بسبب (5 أحرف+) — الموظف يتبلّغ. ما يحسم كتابه.
func (s *Service) Decide(ctx context.Context, by core.Actor, id string, approve bool, note string) error {
	note = strings.TrimSpace(note)
	if !approve && utf8.RuneCountInString(note) < 5 {
		return uerr{Msg: "اكتب سبب الرفض — الموظف لازم يعرف ليش"}
	}
	if utf8.RuneCountInString(note) > 2000 {
		return uerr{Msg: "الملاحظة طويلة"}
	}
	status := "rejected"
	if approve {
		status = "approved"
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var acc, code, subject, cur string
	err = tx.QueryRowContext(ctx, `SELECT account_id, code, subject, status FROM employee_letters WHERE id::text = $1 FOR UPDATE`, id).Scan(&acc, &code, &subject, &cur)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && acc == by.ID) {
		return errNo
	}
	if err != nil {
		return err
	}
	if cur != "pending" {
		return uerr{Msg: "الكتاب انحسم"}
	}
	var n any
	if note != "" {
		n = note
	}
	if _, err := tx.ExecContext(ctx, `UPDATE employee_letters SET status = $2, decision_note = $3, decided_by = $4, decided_at = $5 WHERE id::text = $1`, id, status, n, by.ID, s.now()); err != nil {
		return err
	}
	msg := "✅ انوافق على كتابك " + code + ": " + subject
	if !approve {
		msg = "❌ انرفض كتابك " + code + ": " + subject
	}
	if note != "" {
		msg += " — " + note
	}
	if err := notify(ctx, tx, []string{acc}, "", msg, "/me/letters", "letter:"+id+":"+status); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActDecide, TargetType: "employee_letter", TargetID: id, Changes: map[string]any{"status": status}, Reason: note})); err != nil {
		return err
	}
	return tx.Commit()
}

// Withdraw ١.٢ صاحبه يسحبه وهو معلّق.
func (s *Service) Withdraw(ctx context.Context, by core.Actor, id string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE employee_letters SET status = 'withdrawn', decided_by = $2, decided_at = $3 WHERE id::text = $1 AND account_id = $2 AND status = 'pending'`, id, by.ID, s.now())
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errNo
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActSend, TargetType: "employee_letter", TargetID: id, Changes: map[string]any{"status": "withdrawn"}})); err != nil {
		return err
	}
	return tx.Commit()
}

type Letter struct {
	ID           string     `json:"id"`
	Code         string     `json:"code"`
	AccountID    string     `json:"accountId"`
	Name         string     `json:"name"`
	JobTitle     *string    `json:"jobTitle"`
	AddressedTo  string     `json:"addressedTo"`
	Subject      string     `json:"subject"`
	Body         string     `json:"body"`
	Status       string     `json:"status"`
	DecisionNote *string    `json:"decisionNote"`
	DecidedBy    *string    `json:"decidedBy"`
	DecidedAt    *time.Time `json:"decidedAt"`
	CreatedAt    time.Time  `json:"createdAt"`
}

func (s *Service) list(ctx context.Context, where string, args ...any) ([]Letter, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT l.id, l.code, l.account_id, a.display_name, l.job_title, l.addressed_to, l.subject, l.body, l.status, l.decision_note,
			CASE WHEN l.status = 'withdrawn' THEN NULL ELSE d.display_name END, l.decided_at, l.created_at
		FROM employee_letters l JOIN accounts a ON a.id = l.account_id LEFT JOIN accounts d ON d.id = l.decided_by WHERE `+where+`
		ORDER BY (l.status = 'pending') DESC, l.created_at DESC LIMIT 300`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Letter{}
	for rows.Next() {
		var x Letter
		if err := rows.Scan(&x.ID, &x.Code, &x.AccountID, &x.Name, &x.JobTitle, &x.AddressedTo, &x.Subject, &x.Body, &x.Status, &x.DecisionNote, &x.DecidedBy, &x.DecidedAt, &x.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Service) Mine(ctx context.Context, by core.Actor) ([]Letter, error) {
	return s.list(ctx, `l.account_id = $1`, by.ID)
}

// Inbox ٢ المعلّق كله والمحسوم آخر 90 يوم (بلا المسحوب ولا كتبه هو).
func (s *Service) Inbox(ctx context.Context, by core.Actor) ([]Letter, error) {
	return s.list(ctx, `l.account_id <> $1 AND l.status <> 'withdrawn' AND (l.status = 'pending' OR l.decided_at > $2::timestamptz - interval '90 days')`, by.ID, s.now())
}
