// Package orgdesk — مكتب الإدارة (نقل من القديم 12-09): مشاكل الإدارة ووحداتها (بلاغ، خطة حل، حالة، تعليقات)،
// وجدول الصلاحيات (DOA) لكل إدارة، ويقرا الفريق من الهيكل وخطط الشهر من devplans.
package orgdesk

import (
	"context"
	"database/sql"
	"strings"
	"unicode/utf8"

	"alamani/internal/apps/audit"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

type Scoper interface {
	ScopeFor(ctx context.Context, a core.Actor, code core.Action) (core.Scope, error)
}

type Service struct {
	DB  *sql.DB
	Eng Scoper
}

func New(db *sql.DB, eng Scoper) *Service { return &Service{DB: db, Eng: eng} }

type uerr = httpx.UserError

var errNo = httpx.NotFound{Msg: "مو موجود"}

func (s *Service) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

type querier interface {
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
}

// current الوحدة بالهيكل الفعّال اللي ترجع لهالوحدة (نفسها، أو اللي انسخت منها بالتفعيل) — حتى مشكلة
// انكتبت على نسخة قديمة تبقى تحت إدارتها بعد تفعيل هيكل جديد.
func current(ctx context.Context, q querier, unit string) string {
	var id string
	q.QueryRowContext(ctx, `WITH RECURSIVE fwd AS (SELECT id FROM org_units WHERE id::text = $1
		UNION SELECT u.id FROM org_units u JOIN fwd ON u.predecessor_id = fwd.id)
		SELECT u.id FROM fwd JOIN org_units u ON u.id = fwd.id AND u.active
		JOIN org_structure_versions v ON v.id = u.version_id AND v.status = 'active' LIMIT 1`, unit).Scan(&id)
	return id
}

// coversUnit النطاق يغطي الوحدة نفسها أو وحدتها الحالية بالهيكل الفعّال.
func coversUnit(ctx context.Context, q querier, sc core.Scope, unit string) bool {
	if sc.All || sc.Units[unit] {
		return true
	}
	c := current(ctx, q, unit)
	return c != "" && sc.Units[c]
}

func (s *Service) manages(ctx context.Context, q querier, a core.Actor, unit string) (bool, error) {
	sc, err := s.Eng.ScopeFor(ctx, a, ActManage)
	if err != nil {
		return false, err
	}
	return coversUnit(ctx, q, sc, unit), nil
}

func runes(s string) int { return utf8.RuneCountInString(strings.TrimSpace(s)) }

// AddIssue أي واحد بمكتب الإدارة يبلّغ عن مشكلة بإدارته أو وحدة تحتها (بنطاقه).
func (s *Service) AddIssue(ctx context.Context, a core.Actor, sc core.Scope, in IssueIn) (string, error) {
	in.Title, in.Problem, in.Impact, in.SolutionPlan = strings.TrimSpace(in.Title), strings.TrimSpace(in.Problem), strings.TrimSpace(in.Impact), strings.TrimSpace(in.SolutionPlan)
	if runes(in.Title) < 3 || runes(in.Title) > 200 || runes(in.Problem) < 10 || runes(in.Problem) > 4000 {
		return "", uerr{Msg: "اكتب عنوان المشكلة (٣ حروف+) وشرحها (١٠ حروف على الأقل)"}
	}
	if runes(in.Impact) > 2000 {
		return "", uerr{Msg: "المضار طويلة"}
	}
	if in.SolutionPlan != "" && (runes(in.SolutionPlan) < 10 || runes(in.SolutionPlan) > 4000) {
		return "", uerr{Msg: "خطة الحل ١٠ حروف على الأقل، أو خليها فاضية"}
	}
	if in.Scope == "" {
		in.Scope = "specific"
	}
	if in.Severity == "" {
		in.Severity = "medium"
	}
	if in.Scope != "specific" && in.Scope != "general" {
		return "", uerr{Msg: "النطاق: خاصة أو عامة"}
	}
	if in.Severity != "low" && in.Severity != "medium" && in.Severity != "high" {
		return "", uerr{Msg: "الخطورة: واطية أو متوسطة أو عالية"}
	}
	if in.ClauseID != nil && *in.ClauseID == "" {
		in.ClauseID = nil
	}
	var id string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var ok bool
		tx.QueryRowContext(ctx, `SELECT true FROM org_units u JOIN org_structure_versions v ON v.id = u.version_id AND v.status = 'active'
			WHERE u.id::text = $1 AND u.active`, in.UnitID).Scan(&ok)
		if !ok || !sc.Covers(a.ID, in.UnitID, "") {
			return errNo
		}
		if in.ClauseID != nil {
			var c bool
			tx.QueryRowContext(ctx, `SELECT true FROM regulation_clauses WHERE id::text = $1 AND active`, *in.ClauseID).Scan(&c)
			if !c {
				return uerr{Msg: "فقرة اللائحة مو موجودة"}
			}
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO org_issues (unit_id, title, problem, impact, scope, clause_id, severity, solution_plan, status, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8, ''), CASE WHEN $8 = '' THEN 'open' ELSE 'in_progress' END, $9) RETURNING id`,
			in.UnitID, in.Title, in.Problem, in.Impact, in.Scope, in.ClauseID, in.Severity, in.SolutionPlan, a.ID).Scan(&id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(a, audit.Entry{Action: ActView, TargetType: "org_issue", TargetID: id,
			Changes: map[string]any{"unit": in.UnitID, "title": in.Title, "severity": in.Severity}, Reason: "بلاغ مشكلة بمكتب الإدارة"}))
	})
	return id, err
}

type issueRow struct{ unit, author, status string }

func lockIssue(ctx context.Context, tx *sql.Tx, id string) (issueRow, error) {
	var r issueRow
	err := tx.QueryRowContext(ctx, `SELECT unit_id, created_by, status FROM org_issues WHERE id::text = $1 FOR UPDATE`, id).Scan(&r.unit, &r.author, &r.status)
	if err == sql.ErrNoRows {
		return r, errNo
	}
	return r, err
}

// Comment تعليق على مشكلة — اللي يشوف المكتب يعلّق.
func (s *Service) Comment(ctx context.Context, a core.Actor, sc core.Scope, issue, text string) error {
	text = strings.TrimSpace(text)
	if runes(text) < 2 || runes(text) > 2000 {
		return uerr{Msg: "اكتب الملاحظة (حرفين على الأقل)"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		r, err := lockIssue(ctx, tx, issue)
		if err != nil {
			return err
		}
		if !coversUnit(ctx, tx, sc, r.unit) {
			return errNo
		}
		var cid int64
		if err := tx.QueryRowContext(ctx, `INSERT INTO org_issue_comments (issue_id, author_id, body) VALUES ($1, $2, $3) RETURNING id`, issue, a.ID, text).Scan(&cid); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(a, audit.Entry{Action: ActView, TargetType: "org_issue", TargetID: issue,
			Changes: map[string]any{"comment": cid}, Reason: "تعليق على مشكلة"}))
	})
}

// SetSolution خطة الحل: كاتب المشكلة، أو مدير إدارتها. المفتوحة تصير «قيد المعالجة».
func (s *Service) SetSolution(ctx context.Context, a core.Actor, sc core.Scope, issue, plan string) error {
	plan = strings.TrimSpace(plan)
	if runes(plan) < 10 || runes(plan) > 4000 {
		return uerr{Msg: "اكتب خطة الحل (١٠ حروف على الأقل)"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		r, err := lockIssue(ctx, tx, issue)
		if err != nil {
			return err
		}
		if !coversUnit(ctx, tx, sc, r.unit) {
			return errNo
		}
		if r.author != a.ID {
			ok, err := s.manages(ctx, tx, a, r.unit)
			if err != nil {
				return err
			}
			if !ok {
				return errNo
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE org_issues SET solution_plan = $2, updated_at = now(),
			status = CASE WHEN status = 'open' THEN 'in_progress' ELSE status END WHERE id = $1`, issue, plan); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(a, audit.Entry{Action: ActView, TargetType: "org_issue", TargetID: issue,
			Changes: map[string]any{"solutionPlan": plan}, Reason: "خطة حل المشكلة"}))
	})
}

// SetStatus مدير الإدارة يغيّر الحالة؛ «انحلت» لازم شرح الحل.
func (s *Service) SetStatus(ctx context.Context, a core.Actor, sc core.Scope, issue, status, resolution string) error {
	resolution = strings.TrimSpace(resolution)
	if status != "open" && status != "in_progress" && status != "resolved" {
		return uerr{Msg: "الحالة: مفتوحة، قيد المعالجة، أو انحلت"}
	}
	if status == "resolved" && runes(resolution) < 5 {
		return uerr{Msg: "اكتب شلون انحلت المشكلة"}
	}
	if runes(resolution) > 4000 {
		return uerr{Msg: "شرح الحل طويل"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		r, err := lockIssue(ctx, tx, issue)
		if err != nil {
			return err
		}
		if !coversUnit(ctx, tx, sc, r.unit) {
			return errNo
		}
		if _, err := tx.ExecContext(ctx, `UPDATE org_issues SET status = $2, resolution = NULLIF($3, ''), updated_at = now(),
			resolved_at = CASE WHEN $2 = 'resolved' THEN COALESCE(resolved_at, now()) ELSE NULL END WHERE id = $1`, issue, status, resolution); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(a, audit.Entry{Action: ActManage, TargetType: "org_issue", TargetID: issue,
			Changes: map[string]any{"status": [2]string{r.status, status}, "resolution": resolution}, Reason: "حالة المشكلة"}))
	})
}

// SetAuthority يبدّل جدول صلاحيات الإدارة كله: القديم ينطفي بسبب (ماكو حذف) والجديد ينكتب بالترتيب.
func (s *Service) SetAuthority(ctx context.Context, a core.Actor, unit string, rows []AuthorityRow) error {
	if len(rows) > 60 {
		return uerr{Msg: "الجدول أكثر من ٦٠ صف"}
	}
	clean := make([]AuthorityRow, 0, len(rows))
	for _, r := range rows {
		r.Decision = strings.TrimSpace(r.Decision)
		if r.Decision == "" {
			continue
		}
		if runes(r.Decision) < 2 || runes(r.Decision) > 300 {
			return uerr{Msg: "القرار من حرفين لـ٣٠٠"}
		}
		if r.Mode != "decide" && r.Mode != "escalate" {
			return uerr{Msg: "كل قرار: يقرر لحاله أو يرفعه"}
		}
		if r.LimitIQD != nil && (*r.LimitIQD < 0 || (*r.LimitIQD > 0 && *r.LimitIQD < 1000) || *r.LimitIQD > 99_999_999_999_999) {
			return uerr{Msg: "سقف «" + r.Decision + "»: اكتبه كامل بالدينار (مثل 50000)، بلا اختصار ألوف"}
		}
		clean = append(clean, r)
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var ok bool
		tx.QueryRowContext(ctx, `SELECT true FROM org_units u JOIN org_structure_versions v ON v.id = u.version_id AND v.status = 'active'
			WHERE u.id::text = $1 AND u.active`, unit).Scan(&ok)
		if !ok {
			return errNo
		}
		if _, err := tx.ExecContext(ctx, `SELECT 1 FROM org_units WHERE id = $1 FOR UPDATE`, unit); err != nil {
			return err
		}
		var before []AuthorityRow
		old, err := authority(ctx, tx, unit)
		if err != nil {
			return err
		}
		before = old
		if _, err := tx.ExecContext(ctx, `UPDATE org_authority SET active = false, deactivated_at = now(), deactivated_by = $2, reason = 'استبدال الجدول'
			WHERE unit_id = $1 AND active`, unit, a.ID); err != nil {
			return err
		}
		for i, r := range clean {
			if _, err := tx.ExecContext(ctx, `INSERT INTO org_authority (unit_id, decision, mode, limit_iqd, sort, created_by) VALUES ($1, $2, $3, $4, $5, $6)`,
				unit, r.Decision, r.Mode, r.LimitIQD, i, a.ID); err != nil {
				return err
			}
		}
		return audit.Record(ctx, tx, audit.FromActor(a, audit.Entry{Action: ActAuthority, TargetType: "org_unit", TargetID: unit,
			Changes: map[string]any{"before": before, "after": clean}, Reason: "جدول الصلاحيات (DOA)"}))
	})
}

type rowsQuerier interface {
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
}

func authority(ctx context.Context, q rowsQuerier, unit string) ([]AuthorityRow, error) {
	rows, err := q.QueryContext(ctx, `SELECT decision, mode, limit_iqd::bigint FROM org_authority WHERE unit_id = $1 AND active ORDER BY sort`, unit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AuthorityRow{}
	for rows.Next() {
		var r AuthorityRow
		var lim sql.NullInt64
		if err := rows.Scan(&r.Decision, &r.Mode, &lim); err != nil {
			return nil, err
		}
		if lim.Valid {
			r.LimitIQD = &lim.Int64
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
