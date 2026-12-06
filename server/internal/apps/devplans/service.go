// Package devplans — تطوير الوحدة (rules/DEVPLANS.md — ت٧٠ على قرار دازاي 10-30):
// مدير الوحدة يكتب خطة وحدته الشهرية (تشخيص، مشاكل بخطة حل، وتطوير — كل بند بموعد ومسؤول) ويرفعها لمدير إدارته،
// اللي يعتمدها أو يرجّعها بملاحظة. المعتمدة تتابع تقدّم بنودها.
package devplans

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

type Scoper interface {
	ScopeFor(ctx context.Context, a core.Actor, code core.Action) (core.Scope, error)
}

type Service struct {
	DB  *sql.DB
	Eng Scoper
	Now func() time.Time
}

func New(db *sql.DB, eng Scoper) *Service { return &Service{DB: db, Eng: eng, Now: time.Now} }

type uerr = httpx.UserError

var errNo = httpx.NotFound{Msg: "الخطة مو موجودة"}

var StatusAr = map[string]string{"draft": "مسودة", "submitted": "مرفوعة", "approved": "✅ معتمدة", "returned": "↩️ مرجّعة"}

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

func covers(sc core.Scope, unit string) bool { return sc.All || sc.Units[unit] }

func parseMonth(m string) (time.Time, error) {
	t, err := time.Parse("2006-01", m)
	if err != nil {
		return t, uerr{Msg: "الشهر بصيغة 2026-12"}
	}
	return t, nil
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

type plan struct {
	id, unit, unitName, status, createdBy string
	month                                 time.Time
	submittedBy                           sql.NullString
}

func (s *Service) lock(ctx context.Context, tx *sql.Tx, id string, sc core.Scope) (plan, error) {
	var p plan
	err := tx.QueryRowContext(ctx, `SELECT d.id, d.unit_id, u.name_ar, d.status, d.month, d.submitted_by, d.created_by FROM dev_plans d JOIN org_units u ON u.id = d.unit_id WHERE d.id::text = $1 FOR UPDATE OF d`, id).
		Scan(&p.id, &p.unit, &p.unitName, &p.status, &p.month, &p.submittedBy, &p.createdBy)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !covers(sc, p.unit)) {
		return p, errNo
	}
	return p, err
}

func editable(p plan) error {
	if p.status != "draft" && p.status != "returned" {
		return uerr{Msg: "الخطة " + StatusAr[p.status] + " — ما تتعدل"}
	}
	return nil
}

// Open ١.١ يفتح (أو يرجّع) خطة الوحدة للشهر — بوحدات نطاقه بس.
func (s *Service) Open(ctx context.Context, by core.Actor, sc core.Scope, unit, month string) (string, error) {
	if !covers(sc, unit) {
		return "", httpx.NotFound{Msg: "الوحدة مو بنطاقك"}
	}
	m, err := parseMonth(month)
	if err != nil {
		return "", err
	}
	cur, _ := parseMonth(clock.Day(s.now()).Format("2006-01"))
	if m.Before(cur.AddDate(0, -12, 0)) || m.After(cur.AddDate(0, 1, 0)) {
		return "", uerr{Msg: "الخطة للشهر الحالي أو الجاي (أو آخر سنة)"}
	}
	var id string
	err = s.tx(ctx, func(tx *sql.Tx) error {
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM org_units u JOIN org_structure_versions v ON v.id = u.version_id WHERE u.id::text = $1 AND u.active AND v.status = 'active')`, unit).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return httpx.NotFound{Msg: "الوحدة مو بالهيكل الفعّال"}
		}
		err := tx.QueryRowContext(ctx, `INSERT INTO dev_plans (unit_id, month, created_by, created_at) VALUES ($1, $2, $3, $4) ON CONFLICT (unit_id, month) DO NOTHING RETURNING id`, unit, m, by.ID, s.now()).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return tx.QueryRowContext(ctx, `SELECT id FROM dev_plans WHERE unit_id::text = $1 AND month = $2`, unit, m).Scan(&id)
		}
		if err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActWrite, TargetType: "dev_plan", TargetID: id, Changes: map[string]any{"unit": unit, "month": month}}))
	})
	return id, err
}

// Diagnosis ١.٢ تشخيص الوحدة (نص حر).
func (s *Service) Diagnosis(ctx context.Context, by core.Actor, sc core.Scope, id, text string) error {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > 4000 {
		return uerr{Msg: "التشخيص طويل"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		p, err := s.lock(ctx, tx, id, sc)
		if err != nil {
			return err
		}
		if err := editable(p); err != nil {
			return err
		}
		var t any
		if text != "" {
			t = text
		}
		if _, err := tx.ExecContext(ctx, `UPDATE dev_plans SET diagnosis = $2 WHERE id = $1`, p.id, t); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActWrite, TargetType: "dev_plan", TargetID: p.id, Changes: map[string]any{"diagnosis": t}}))
	})
}

type ItemIn struct {
	Kind     string `json:"kind"`
	Title    string `json:"title"`
	Solution string `json:"solution"`
	Due      string `json:"due"`
	OwnerID  string `json:"ownerId"`
}

// AddItem ١.٣ بند: مشكلة (لازم خطة حل) أو تطوير — بموعد ومسؤول.
func (s *Service) AddItem(ctx context.Context, by core.Actor, sc core.Scope, id string, in ItemIn) error {
	in.Title, in.Solution = strings.TrimSpace(in.Title), strings.TrimSpace(in.Solution)
	if in.Kind != "problem" && in.Kind != "development" {
		return uerr{Msg: "البند: مشكلة أو تطوير"}
	}
	if l := utf8.RuneCountInString(in.Title); l < 3 || l > 200 {
		return uerr{Msg: "اكتب البند"}
	}
	if in.Kind == "problem" && utf8.RuneCountInString(in.Solution) < 5 {
		return uerr{Msg: "المشكلة لازم وياها خطة حل"}
	}
	if utf8.RuneCountInString(in.Solution) > 2000 {
		return uerr{Msg: "الخطة طويلة"}
	}
	due, err := clock.ParseDay(in.Due)
	if err != nil {
		return uerr{Msg: "الموعد لازم تاريخ"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		p, err := s.lock(ctx, tx, id, sc)
		if err != nil {
			return err
		}
		if err := editable(p); err != nil {
			return err
		}
		// مراجعة الهجوم L55: موعد البند من شهر الخطة لحد سنة بعده (2020 بالغلط چان يطلع «متأخر» من أول يوم)
		if due.Before(p.month) || !due.Before(p.month.AddDate(1, 0, 0)) {
			return uerr{Msg: "موعد البند من شهر الخطة لحد سنة بعده"}
		}
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts a WHERE a.id::text = $1 AND a.kind = 'staff' AND a.active AND ($2
				OR a.id IN (SELECT account_id FROM org_effective_assignments($3::date) WHERE unit_id = ANY($4::uuid[]))))`,
			in.OwnerID, sc.All, clock.Day(s.now()), pq.Array(sc.UnitIDs())).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return uerr{Msg: "اختار المسؤول عن البند"}
		}
		var sol any
		if in.Solution != "" {
			sol = in.Solution
		}
		var iid string
		if err := tx.QueryRowContext(ctx, `INSERT INTO dev_plan_items (plan_id, kind, title, solution, due_date, owner_id) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`, p.id, in.Kind, in.Title, sol, clock.Format(due), in.OwnerID).Scan(&iid); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActWrite, TargetType: "dev_plan_item", TargetID: iid, Changes: map[string]any{"plan": p.id, "kind": in.Kind, "title": in.Title, "due": clock.Format(due), "owner": in.OwnerID}}))
	})
}

// RemoveItem ١.٣ يشيل بند من خطة بعدها مسودة/مرجّعة (يبقى بالسجل).
func (s *Service) RemoveItem(ctx context.Context, by core.Actor, sc core.Scope, itemID string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var pid string
		if err := tx.QueryRowContext(ctx, `SELECT plan_id FROM dev_plan_items WHERE id::text = $1 AND removed_at IS NULL`, itemID).Scan(&pid); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return errNo
			}
			return err
		}
		p, err := s.lock(ctx, tx, pid, sc)
		if err != nil {
			return err
		}
		if err := editable(p); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE dev_plan_items SET removed_at = $2, removed_by = $3 WHERE id::text = $1`, itemID, s.now(), by.ID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActWrite, TargetType: "dev_plan_item", TargetID: itemID, Changes: map[string]any{"removed": true}}))
	})
}

// Progress ٣ الخطة المعتمدة: تقدّم البند (0–100؛ 100 = خلص).
func (s *Service) Progress(ctx context.Context, by core.Actor, sc core.Scope, itemID string, pct int) error {
	if pct < 0 || pct > 100 {
		return uerr{Msg: "التقدّم من 0 لـ100"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var pid string
		if err := tx.QueryRowContext(ctx, `SELECT plan_id FROM dev_plan_items WHERE id::text = $1 AND removed_at IS NULL`, itemID).Scan(&pid); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return errNo
			}
			return err
		}
		p, err := s.lock(ctx, tx, pid, sc)
		if err != nil {
			return err
		}
		if p.status != "approved" {
			return uerr{Msg: "التقدّم يتسجل بعد ما تنعتمد الخطة"}
		}
		var done any
		if pct == 100 {
			done = s.now()
		}
		if _, err := tx.ExecContext(ctx, `UPDATE dev_plan_items SET progress = $2, done_at = $3 WHERE id::text = $1`, itemID, pct, done); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActWrite, TargetType: "dev_plan_item", TargetID: itemID, Changes: map[string]any{"progress": pct}}))
	})
}

// reviewers ٢.١ حاملين devplans.review اللي نطاقهم يغطي الوحدة (بلا اللي رفع).
func (s *Service) reviewers(ctx context.Context, tx *sql.Tx, unit, except, creator string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT a.id FROM accounts a WHERE a.kind = 'staff' AND a.active AND NOT a.is_owner AND a.id::text <> $3 AND a.id::text <> $4
		AND EXISTS (SELECT 1 FROM authz_live_grants(a.id, $1) g WHERE g.action = $2)`, clock.Day(s.now()), string(ActReview), except, creator)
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
		if covers(sc, unit) {
			out = append(out, c)
		}
	}
	if len(out) == 0 { // ماكو مدير إدارة بنطاق الوحدة ← المالك
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(array_agg(id::text), '{}') FROM accounts WHERE is_owner AND active`).Scan(pqArr(&out)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func notify(ctx context.Context, tx *sql.Tx, to []string, except, title, link, key string) error {
	for _, a := range to {
		if a == except {
			continue
		}
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: a, Category: "devplan", Title: title, Link: link, EventKey: key + ":" + a}); err != nil {
			return err
		}
	}
	return nil
}

// Submit ٢.١ يرفعها لمدير إدارته — لازم بند واحد على الأقل.
func (s *Service) Submit(ctx context.Context, by core.Actor, sc core.Scope, id string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		p, err := s.lock(ctx, tx, id, sc)
		if err != nil {
			return err
		}
		if err := editable(p); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM dev_plan_items WHERE plan_id = $1 AND removed_at IS NULL`, p.id).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return uerr{Msg: "ضيف بند واحد على الأقل (مشكلة بخطة حل، أو تطوير)"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE dev_plans SET status = 'submitted', submitted_at = $2, submitted_by = $3, reviewed_by = NULL, reviewed_at = NULL, review_note = NULL WHERE id = $1`, p.id, s.now(), by.ID); err != nil {
			return err
		}
		to, err := s.reviewers(ctx, tx, p.unit, by.ID, p.createdBy)
		if err != nil {
			return err
		}
		if err := notify(ctx, tx, to, by.ID, fmt.Sprintf("🏛️ خطة تطوير «%s» لشهر %s انرفعت — تنتظر اعتمادك", p.unitName, p.month.Format("2006-01")), "/admin/devplans-review", fmt.Sprintf("devplan:%s:submit:%d", p.id, s.now().Unix())); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActWrite, TargetType: "dev_plan", TargetID: p.id, Changes: map[string]any{"status": "submitted"}}))
	})
}

// Review ٢.٢ يعتمد أو يرجّع بملاحظة (5 أحرف+). ما يراجع خطة رفعها هو.
func (s *Service) Review(ctx context.Context, by core.Actor, sc core.Scope, id string, approve bool, note string) error {
	note = strings.TrimSpace(note)
	if !approve && utf8.RuneCountInString(note) < 5 {
		return uerr{Msg: "اكتب شنو يتعدل — 5 أحرف على الأقل"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		p, err := s.lock(ctx, tx, id, sc)
		if err != nil {
			return err
		}
		if p.submittedBy.String == by.ID || p.createdBy == by.ID { // ٢.٢ ما يعتمد خطة كتبها أو رفعها
			return errNo
		}
		if p.status != "submitted" {
			return uerr{Msg: "الخطة " + StatusAr[p.status]}
		}
		st := "approved"
		if !approve {
			st = "returned"
		}
		var n any
		if note != "" {
			n = note
		}
		if _, err := tx.ExecContext(ctx, `UPDATE dev_plans SET status = $2, reviewed_by = $3, reviewed_at = $4, review_note = $5 WHERE id = $1`, p.id, st, by.ID, s.now(), n); err != nil {
			return err
		}
		msg := fmt.Sprintf("🏛️ خطة «%s» لشهر %s: %s", p.unitName, p.month.Format("2006-01"), StatusAr[st])
		if note != "" {
			msg += " — " + note
		}
		if err := notify(ctx, tx, []string{p.submittedBy.String}, by.ID, msg, "/admin/devplans", fmt.Sprintf("devplan:%s:%s:%d", p.id, st, s.now().Unix())); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(by, audit.Entry{Action: ActReview, TargetType: "dev_plan", TargetID: p.id, Changes: map[string]any{"status": st}, Reason: note}))
	})
}
