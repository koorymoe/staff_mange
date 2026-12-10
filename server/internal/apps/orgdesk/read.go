package orgdesk

import (
	"context"
	"database/sql"
	"time"

	"alamani/internal/core"
	"alamani/internal/platform/clock"

	"github.com/lib/pq"
)

// Desks المكاتب اللي يفتحها: وحدات الهيكل الفعّال بنطاقه (الإدارات أول).
func (s *Service) Desks(ctx context.Context, sc core.Scope) ([]UnitRef, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT u.id, u.name_ar, t.name_ar FROM org_units u
		JOIN org_structure_versions v ON v.id = u.version_id AND v.status = 'active'
		JOIN org_unit_types t ON t.code = u.type_code
		WHERE u.active ORDER BY t.sort, u.sort_order, u.name_ar`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UnitRef{}
	for rows.Next() {
		var u UnitRef
		if err := rows.Scan(&u.ID, &u.Name, &u.Type); err != nil {
			return nil, err
		}
		if sc.All || sc.Units[u.ID] {
			out = append(out, u)
		}
	}
	return out, rows.Err()
}

func monthOf(m string, now time.Time) (time.Time, error) {
	if m == "" {
		n := now.In(clock.Baghdad)
		return time.Date(n.Year(), n.Month(), 1, 0, 0, 0, 0, time.UTC), nil
	}
	t, err := time.Parse("2006-01", m)
	if err != nil {
		return t, uerr{Msg: "الشهر بصيغة 2026-12"}
	}
	return t, nil
}

// Desk مكتب وحدة: هي ووحداتها المباشرة.
func (s *Service) Desk(ctx context.Context, a core.Actor, sc core.Scope, unit, month string) (Desk, error) {
	d := Desk{Children: []UnitRef{}}
	m, err := monthOf(month, time.Now())
	if err != nil {
		return d, err
	}
	d.Month = m.Format("2006-01")
	err = s.DB.QueryRowContext(ctx, `SELECT u.id, u.name_ar, t.name_ar FROM org_units u
		JOIN org_structure_versions v ON v.id = u.version_id AND v.status = 'active'
		JOIN org_unit_types t ON t.code = u.type_code WHERE u.id::text = $1 AND u.active`, unit).Scan(&d.Unit.ID, &d.Unit.Name, &d.Unit.Type)
	if err == sql.ErrNoRows || (err == nil && !sc.Covers(a.ID, d.Unit.ID, "")) {
		return d, errNo
	}
	if err != nil {
		return d, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT u.id, u.name_ar FROM org_units u WHERE u.parent_id = $1 AND u.active ORDER BY u.sort_order, u.name_ar`, d.Unit.ID)
	if err != nil {
		return d, err
	}
	ids := []string{d.Unit.ID}
	for rows.Next() {
		var c UnitRef
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			rows.Close()
			return d, err
		}
		d.Children = append(d.Children, c)
		ids = append(ids, c.ID)
	}
	rows.Close()

	man, err := s.Eng.ScopeFor(ctx, a, ActManage)
	if err != nil {
		return d, err
	}
	d.CanManage = man.Covers(a.ID, d.Unit.ID, "")
	au, err := s.Eng.ScopeFor(ctx, a, ActAuthority)
	if err != nil {
		return d, err
	}
	d.CanAuthority = au.All

	if d.Issues, err = s.issues(ctx, ids); err != nil {
		return d, err
	}
	if d.Comments, err = s.comments(ctx, d.Issues); err != nil {
		return d, err
	}
	if d.Authority, err = authority(ctx, s.DB, d.Unit.ID); err != nil {
		return d, err
	}
	if d.Team, err = s.team(ctx, ids); err != nil {
		return d, err
	}
	if d.Plans, err = s.plans(ctx, d.Unit, d.Children, m); err != nil {
		return d, err
	}
	d.Clauses, err = s.clauses(ctx)
	return d, err
}

// issues مشاكل الوحدات ونسخها القديمة (اللي انسخت منها بتفعيل هيكل).
func (s *Service) issues(ctx context.Context, ids []string) ([]Issue, error) {
	rows, err := s.DB.QueryContext(ctx, `WITH RECURSIVE lin AS (
			SELECT id, id AS root FROM org_units WHERE id = ANY($1::uuid[])
			UNION SELECT u.predecessor_id, lin.root FROM org_units u JOIN lin ON u.id = lin.id WHERE u.predecessor_id IS NOT NULL)
		SELECT i.id, lin.root, r.name_ar, i.title, i.problem, i.impact, i.scope, i.clause_id,
			CASE WHEN c.id IS NULL THEN NULL ELSE 'م' || c.article_no || '/' || c.clause_no || ' · ' || c.title END,
			i.severity, i.status, i.resolution, i.solution_plan, i.created_by, a.display_name, i.created_at, i.resolved_at
		FROM org_issues i JOIN lin ON lin.id = i.unit_id JOIN org_units r ON r.id = lin.root
		JOIN accounts a ON a.id = i.created_by LEFT JOIN regulation_clauses c ON c.id = i.clause_id
		ORDER BY CASE i.status WHEN 'resolved' THEN 1 ELSE 0 END, CASE i.severity WHEN 'high' THEN 0 WHEN 'medium' THEN 1 ELSE 2 END, i.created_at DESC
		LIMIT 300`, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Issue{}
	for rows.Next() {
		var i Issue
		if err := rows.Scan(&i.ID, &i.UnitID, &i.UnitName, &i.Title, &i.Problem, &i.Impact, &i.Scope, &i.ClauseID, &i.Clause,
			&i.Severity, &i.Status, &i.Resolution, &i.SolutionPlan, &i.AuthorID, &i.AuthorName, &i.CreatedAt, &i.ResolvedAt); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

func (s *Service) comments(ctx context.Context, issues []Issue) ([]Comment, error) {
	ids := make([]string, len(issues))
	for i, x := range issues {
		ids[i] = x.ID
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT c.id, c.issue_id, a.display_name, c.body, c.created_at FROM org_issue_comments c
		JOIN accounts a ON a.id = c.author_id WHERE c.issue_id = ANY($1::uuid[]) ORDER BY c.id`, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Comment{}
	for rows.Next() {
		var c Comment
		if err := rows.Scan(&c.ID, &c.IssueID, &c.AuthorName, &c.Text, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) team(ctx context.Context, ids []string) ([]Member, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT e.unit_id, u.name_ar, p.name_ar, k.name_ar, k.is_leadership, e.type = 'acting', a.display_name
		FROM org_effective_assignments($2::date) e JOIN org_positions p ON p.id = e.position_id JOIN org_position_kinds k ON k.code = p.kind_code
		JOIN org_units u ON u.id = e.unit_id JOIN accounts a ON a.id = e.account_id
		WHERE e.unit_id = ANY($1::uuid[]) ORDER BY u.sort_order, u.name_ar, p.authority_rank DESC, p.sort_order, a.display_name`, pq.Array(ids), clock.Day(time.Now()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Member{}
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.UnitID, &m.UnitName, &m.Position, &m.Kind, &m.Leadership, &m.Acting, &m.Name); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// plans خطة الشهر (devplans) للإدارة نفسها ولكل وحدة تحتها.
func (s *Service) plans(ctx context.Context, unit UnitRef, children []UnitRef, m time.Time) ([]PlanRow, error) {
	all := append([]UnitRef{unit}, children...)
	out := make([]PlanRow, 0, len(all))
	today := clock.Day(time.Now())
	for _, u := range all {
		p := PlanRow{UnitID: u.ID, UnitName: u.Name, Status: "none"}
		var id sql.NullString
		var st sql.NullString
		err := s.DB.QueryRowContext(ctx, `SELECT d.id, d.status,
				count(i.id), count(i.id) FILTER (WHERE i.done_at IS NOT NULL),
				count(i.id) FILTER (WHERE i.done_at IS NULL AND i.due_date < $3::date), COALESCE(round(avg(i.progress)), 0)::int
			FROM dev_plans d LEFT JOIN dev_plan_items i ON i.plan_id = d.id AND i.removed_at IS NULL
			WHERE d.unit_id = $1 AND d.month = $2 GROUP BY d.id`, u.ID, m, today).Scan(&id, &st, &p.Items, &p.Done, &p.Late, &p.Progress)
		if err != nil && err != sql.ErrNoRows {
			return nil, err
		}
		if id.Valid {
			p.PlanID, p.Status = &id.String, st.String
		}
		out = append(out, p)
	}
	return out, nil
}

func (s *Service) clauses(ctx context.Context) ([]Clause, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT c.id, a.no, a.title, c.clause_no, c.title FROM regulation_clauses c
		JOIN regulation_articles a ON a.no = c.article_no WHERE c.active AND a.active ORDER BY a.no, c.clause_no`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Clause{}
	for rows.Next() {
		var c Clause
		if err := rows.Scan(&c.ID, &c.Article, &c.ArticleTitle, &c.No, &c.Title); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
