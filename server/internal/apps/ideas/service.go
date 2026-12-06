// Package ideas — «عندي فكرة» (rules/IDEAS.md — مسودة ت٦٢ على قرار دازاي 11-21، كايزن):
// الموظف يقترح تحسين لشغله، ومسؤول وحدته يرد خلال 48 ساعة: نطبقها / نجربها / لا وليش.
// بلا رد 48 ساعة تصعد للمالك. «نطبقها» = شغل إضافي (+2) بتقييم صاحبها.
package ideas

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

// ReplyWithin ٢.١ الرد خلال 48 ساعة.
const ReplyWithin = 48 * time.Hour

// AcceptedPoints ٣ الفكرة اللي تنطبق = شغل إضافي بتقييم صاحبها (القديم: نقطتين).
const AcceptedPoints = 2

var CategoryAr = map[string]string{"time": "⏱️ وقت", "money": "💰 فلوس", "quality": "⭐ جودة", "safety": "🦺 سلامة", "other": "💡 ثاني"}
var StatusAr = map[string]string{"new": "تنتظر الرد", "trying": "🧪 نجربها", "accepted": "✅ نطبقها", "rejected": "❌ لا"}

type Service struct {
	DB  *sql.DB
	Eng interface {
		ScopeFor(ctx context.Context, a core.Actor, code core.Action) (core.Scope, error)
	}
	Now func() time.Time
}

func New(db *sql.DB, eng interface {
	ScopeFor(ctx context.Context, a core.Actor, code core.Action) (core.Scope, error)
}) *Service {
	return &Service{DB: db, Eng: eng, Now: time.Now}
}

type uerr = httpx.UserError

var errNo = httpx.NotFound{Msg: "الفكرة مو موجودة"}

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

func (s *Service) today() time.Time { return clock.Day(s.now()) }

// inScope شرط SQL: صاحب الفكرة بوحدات النطاق (المالك = الكل).
func (s *Service) inScope(sc core.Scope, col string, args *[]any) string {
	if sc.All {
		return "true"
	}
	*args = append(*args, pq.Array(sc.UnitIDs()), s.today())
	n := len(*args)
	return fmt.Sprintf(`%s IN (SELECT account_id FROM org_effective_assignments($%d::date) WHERE unit_id = ANY($%d::uuid[]))`, col, n, n-1)
}

func notify(ctx context.Context, tx *sql.Tx, to []string, except, title, link, key string, high bool) error {
	for _, a := range to {
		if a == except {
			continue
		}
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: a, Category: "idea", Title: title, Link: link, High: high, EventKey: key + ":" + a}); err != nil {
			return err
		}
	}
	return nil
}

// reviewers ٢.١ اللي يردون على أفكار هالموظف: حاملين ideas.review اللي نطاقهم يغطي وحدته (بلا هو نفسه).
func (s *Service) reviewers(ctx context.Context, tx *sql.Tx, acc string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT a.id FROM accounts a WHERE a.kind = 'staff' AND a.active AND NOT a.is_owner AND a.id::text <> $1
		AND EXISTS (SELECT 1 FROM authz_live_grants(a.id, $2) g WHERE g.action = $3)`, acc, s.today(), string(ActReview))
	if err != nil {
		return nil, err
	}
	var cands []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return nil, err
		}
		cands = append(cands, v)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []string
	for _, c := range cands {
		sc, err := s.Eng.ScopeFor(ctx, core.Actor{ID: c, Kind: core.Staff}, ActReview)
		if err != nil {
			return nil, err
		}
		if sc.All { // نطاق عام يغطي الكل (مراجعة الهجوم C20: چان SELECT true ويا بارامتر زايد = 500)
			out = append(out, c)
			continue
		}
		args := []any{acc}
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT `+s.inScope(sc, "$1::uuid", &args), args...).Scan(&ok); err != nil {
			return nil, err
		}
		if ok {
			out = append(out, c)
		}
	}
	return out, nil
}

func (s *Service) owners(ctx context.Context, tx *sql.Tx) ([]string, error) {
	var out []string
	err := tx.QueryRowContext(ctx, `SELECT COALESCE(array_agg(id::text ORDER BY id), '{}') FROM accounts WHERE is_owner AND active`).Scan(pq.Array(&out))
	return out, err
}

type In struct {
	Text     string `json:"text"`
	Category string `json:"category"`
}

// Submit ١ الموظف يقترح — مسؤولين وحدته يتبلّغون (وإذا ماكو أحد: المالك).
func (s *Service) Submit(ctx context.Context, by core.Actor, in In) (string, error) {
	in.Text = strings.TrimSpace(in.Text)
	if l := utf8.RuneCountInString(in.Text); l < 10 || l > 3000 {
		return "", uerr{Msg: "اكتب فكرتك بوضوح (10 حروف على الأقل)"}
	}
	if CategoryAr[in.Category] == "" {
		in.Category = "other"
	}
	if by.IsOwner {
		return "", uerr{Msg: "المالك يقرر الأفكار — ما يقترح على نفسه"} // مراجعة 12-04: المالك ما ينحسب
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var id, name string
	var number int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO employee_ideas (account_id, text, category, created_at) VALUES ($1, $2, $3, $4)
		RETURNING id, number, (SELECT display_name FROM accounts WHERE id = $1)`, by.ID, in.Text, in.Category, s.now()).Scan(&id, &number, &name); err != nil {
		return "", err
	}
	to, err := s.reviewers(ctx, tx, by.ID)
	if err != nil {
		return "", err
	}
	if len(to) == 0 {
		if to, err = s.owners(ctx, tx); err != nil {
			return "", err
		}
	}
	short := []rune(in.Text)
	if len(short) > 60 {
		short = append(short[:60], '…')
	}
	if err := notify(ctx, tx, to, by.ID, fmt.Sprintf("💡 فكرة #%d من %s: %s — ردّ خلال 48 ساعة", number, name, string(short)), "/admin/ideas", "idea:"+id, false); err != nil {
		return "", err
	}
	return id, tx.Commit()
}

// Decide ٢.١ الرد: نطبقها / نجربها / لا (وليش). «نجربها» ترجع تنحسم بعدين. ما يرد على فكرته.
func (s *Service) Decide(ctx context.Context, by core.Actor, sc core.Scope, id, status, reply string) error {
	reply = strings.TrimSpace(reply)
	if status != "accepted" && status != "trying" && status != "rejected" {
		return uerr{Msg: "الرد: نطبقها، نجربها، أو لا"}
	}
	if status == "rejected" && utf8.RuneCountInString(reply) < 3 {
		return uerr{Msg: "اكتب ليش لا — الموظف لازم يعرف السبب"}
	}
	if utf8.RuneCountInString(reply) > 2000 {
		return uerr{Msg: "الرد طويل"}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	args := []any{id}
	var acc, text, cur string
	var number int64
	err = tx.QueryRowContext(ctx, `SELECT account_id, text, status, number FROM employee_ideas WHERE id::text = $1 AND `+s.inScope(sc, "account_id", &args)+` FOR UPDATE`, args...).Scan(&acc, &text, &cur, &number)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && acc == by.ID) {
		return errNo
	}
	if err != nil {
		return err
	}
	if cur != "new" && cur != "trying" {
		return uerr{Msg: "الفكرة انحسمت: " + StatusAr[cur]}
	}
	if cur == status {
		return uerr{Msg: "هي أصلاً " + StatusAr[cur]}
	}
	var rp any
	if reply != "" {
		rp = reply
	}
	if _, err := tx.ExecContext(ctx, `UPDATE employee_ideas SET status = $2, reply = $3, decided_by = $4, decided_at = $5 WHERE id::text = $1`, id, status, rp, by.ID, s.now()); err != nil {
		return err
	}
	short := []rune(text)
	if len(short) > 40 {
		short = append(short[:40], '…')
	}
	if status == "accepted" {
		// ٣ شغل إضافي بشهر القرار — لحد سقف الشهر (+5)
		month := time.Date(s.now().In(clock.Baghdad).Year(), s.now().In(clock.Baghdad).Month(), 1, 0, 0, 0, 0, time.UTC)
		// مراجعة 12-04: قفل للموظف والشهر حتى قبولين بنفس اللحظة ما يعبرون السقف
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('extra:' || $1 || ':' || $2))`, acc, clock.Format(month)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO eval_extra_work (account_id, month, points, reason, granted_by)
			SELECT $1, $2, LEAST($3, 5 - COALESCE((SELECT sum(points) FROM eval_extra_work WHERE account_id = $1 AND month = $2), 0)), $4, $5
			WHERE COALESCE((SELECT sum(points) FROM eval_extra_work WHERE account_id = $1 AND month = $2), 0) < 5`,
			acc, month, AcceptedPoints, "💡 فكرة انطبقت: "+string(short), by.ID); err != nil {
			if strings.Contains(err.Error(), "+5") {
				return uerr{Msg: "الشغل الإضافي لهالموظف وصل سقف الشهر — جرّب مرة ثانية"}
			}
			return err
		}
	}
	msg := fmt.Sprintf("💡 فكرتك #%d: %s", number, StatusAr[status])
	if reply != "" {
		msg += " — " + reply
	}
	if err := notify(ctx, tx, []string{acc}, "", msg, "/me/ideas", fmt.Sprintf("idea:%s:%s", id, status), false); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActReview, TargetType: "employee_idea", TargetID: id, Changes: map[string]any{"status": status}, Reason: reply})); err != nil {
		return err
	}
	return tx.Commit()
}

// Escalate ٢.٢ اللي ما انرد عليها 48 ساعة ← المالك (مرة وحدة).
func (s *Service) Escalate(ctx context.Context) (int, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `UPDATE employee_ideas i SET escalated_at = $2 FROM accounts a WHERE a.id = i.account_id AND i.status = 'new'
		AND i.escalated_at IS NULL AND i.created_at < $1 RETURNING i.id, i.number, a.display_name`, s.now().Add(-ReplyWithin), s.now())
	if err != nil {
		return 0, err
	}
	type late struct {
		id, name string
		number   int64
	}
	var list []late
	for rows.Next() {
		var l late
		if err := rows.Scan(&l.id, &l.number, &l.name); err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(list) == 0 {
		return 0, err
	}
	to, err := s.owners(ctx, tx)
	if err != nil {
		return 0, err
	}
	for _, l := range list {
		if err := notify(ctx, tx, to, "", fmt.Sprintf("⏰ فكرة #%d من %s بلا رد 48 ساعة", l.number, l.name), "/admin/ideas", "idea:"+l.id+":late", true); err != nil {
			return 0, err
		}
	}
	return len(list), tx.Commit()
}

type Idea struct {
	ID        string     `json:"id"`
	Number    int64      `json:"number"`
	AccountID string     `json:"accountId"`
	Name      string     `json:"name"`
	Text      string     `json:"text"`
	Category  string     `json:"category"`
	Status    string     `json:"status"`
	Reply     *string    `json:"reply"`
	DecidedBy *string    `json:"decidedBy"`
	DecidedAt *time.Time `json:"decidedAt"`
	Late      bool       `json:"late"`
	CreatedAt time.Time  `json:"createdAt"`
}

func (s *Service) list(ctx context.Context, where string, args ...any) ([]Idea, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT i.id, i.number, i.account_id, a.display_name, i.text, i.category, i.status, i.reply, d.display_name, i.decided_at, i.created_at
		FROM employee_ideas i JOIN accounts a ON a.id = i.account_id LEFT JOIN accounts d ON d.id = i.decided_by WHERE `+where+`
		ORDER BY (i.status IN ('new','trying')) DESC, i.created_at DESC LIMIT 300`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Idea{}
	for rows.Next() {
		var x Idea
		if err := rows.Scan(&x.ID, &x.Number, &x.AccountID, &x.Name, &x.Text, &x.Category, &x.Status, &x.Reply, &x.DecidedBy, &x.DecidedAt, &x.CreatedAt); err != nil {
			return nil, err
		}
		x.Late = x.Status == "new" && s.now().Sub(x.CreatedAt) > ReplyWithin
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Service) Mine(ctx context.Context, by core.Actor) ([]Idea, error) {
	return s.list(ctx, `i.account_id = $1`, by.ID)
}

// Queue ٢ أفكار موظفين وحداته: المفتوحة كلها والمحسومة آخر 60 يوم (بلا أفكاره هو).
func (s *Service) Queue(ctx context.Context, by core.Actor, sc core.Scope) ([]Idea, error) {
	args := []any{by.ID, s.now()}
	return s.list(ctx, `i.account_id <> $1 AND (i.status IN ('new','trying') OR i.decided_at > $2::timestamptz - interval '60 days') AND `+s.inScope(sc, "i.account_id", &args), args...)
}
