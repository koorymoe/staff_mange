package orgdesk

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"alamani/internal/apps/audit"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// ═══ التوجيهات (نقل من القديم 12-10) ═══

type Directive struct {
	ID         string     `json:"id"`
	UnitID     *string    `json:"unitId"` // null = الشركة كلها
	Place      string     `json:"place"`
	Title      string     `json:"title"`
	Body       string     `json:"body"`
	ClauseID   *string    `json:"clauseId"`
	Clause     *string    `json:"clause"`
	IssuedBy   string     `json:"issuedBy"`
	IssuedAt   time.Time  `json:"issuedAt"`
	ArchivedAt *time.Time `json:"archivedAt"`
	AckAt      *time.Time `json:"ackAt"`
	Acks       int        `json:"acks"`
	Audience   int        `json:"audience"`
}

type DirectiveIn struct {
	UnitID   string `json:"unitId"` // فاضي = الشركة كلها (للي نطاقه الشركة)
	Title    string `json:"title"`
	Body     string `json:"body"`
	ClauseID string `json:"clauseId"`
}

const companyPlace = "الشركة كلها"

// audience منو ينطبق عليه التوجيه اليوم: كل اللي عنده تعيين فعّال بالوحدة أو تحتها، أو بالشركة كلها.
func audience(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, unit *string) int {
	n := 0
	if unit == nil {
		q.QueryRowContext(ctx, `SELECT count(DISTINCT account_id) FROM org_effective_assignments($1::date)`, clock.Day(time.Now())).Scan(&n)
		return n
	}
	q.QueryRowContext(ctx, `WITH RECURSIVE sub AS (SELECT id FROM org_units WHERE id = $1 UNION SELECT u.id FROM org_units u JOIN sub ON u.parent_id = sub.id WHERE u.active)
		SELECT count(DISTINCT e.account_id) FROM org_effective_assignments($2::date) e WHERE e.unit_id IN (SELECT id FROM sub)`, current(ctx, q, *unit), clock.Day(time.Now())).Scan(&n)
	return n
}

// Issue مدير الإدارة يصدر توجيه لإدارته أو وحدة تحتها (بنطاق orgdesk.manage)؛ للشركة كلها يحتاج نطاق الشركة.
func (s *Service) Issue(ctx context.Context, a core.Actor, sc core.Scope, in DirectiveIn) (string, error) {
	in.Title, in.Body, in.UnitID, in.ClauseID = strings.TrimSpace(in.Title), strings.TrimSpace(in.Body), strings.TrimSpace(in.UnitID), strings.TrimSpace(in.ClauseID)
	if runes(in.Title) < 3 || runes(in.Title) > 200 {
		return "", uerr{Msg: "عنوان التوجيه من 3 لـ200 حرف"}
	}
	if runes(in.Body) < 5 || runes(in.Body) > 4000 {
		return "", uerr{Msg: "نص التوجيه من 5 لـ4000 حرف"}
	}
	var id string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if in.UnitID == "" {
			if !sc.All {
				return errNo
			}
		} else if !coversUnit(ctx, tx, sc, in.UnitID) {
			return errNo
		}
		if in.ClauseID != "" {
			var ok bool
			tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM regulation_clauses WHERE id::text = $1 AND active)`, in.ClauseID).Scan(&ok)
			if !ok {
				return uerr{Msg: "الفقرة مو موجودة بالنظام الداخلي"}
			}
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO org_directives (unit_id, title, body, clause_id, issued_by) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			nzs(in.UnitID), in.Title, in.Body, nzs(in.ClauseID), a.ID).Scan(&id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(a, audit.Entry{Action: ActManage, TargetType: "org_directive", TargetID: id,
			Changes: map[string]any{"unit": in.UnitID, "title": in.Title, "clause": in.ClauseID}}))
	})
	return id, err
}

func nzs(v string) any {
	if v == "" {
		return nil
	}
	return v
}

// Archive التوجيه يتأرشف بسبب (ماكو حذف) — بنفس نطاق الإصدار.
func (s *Service) Archive(ctx context.Context, a core.Actor, sc core.Scope, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if runes(reason) < 3 {
		return uerr{Msg: "اكتب سبب الأرشفة (3 حروف أو أكثر)"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var unit sql.NullString
		var active bool
		if err := tx.QueryRowContext(ctx, `SELECT unit_id, active FROM org_directives WHERE id::text = $1 FOR UPDATE`, id).Scan(&unit, &active); err != nil {
			return errNo
		}
		if (!unit.Valid && !sc.All) || (unit.Valid && !coversUnit(ctx, tx, sc, unit.String)) {
			return errNo
		}
		if !active {
			return uerr{Msg: "التوجيه مأرشف من قبل"}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE org_directives SET active = false, deactivated_at = now(), deactivated_by = $2, reason = $3 WHERE id = $1`, id, a.ID, reason); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(a, audit.Entry{Action: ActManage, TargetType: "org_directive", TargetID: id, Reason: reason,
			Changes: map[string]any{"active": false}}))
	})
}

func (s *Service) directives(ctx context.Context, me string, where string, args ...any) ([]Directive, error) {
	args = append([]any{me}, args...)
	rows, err := s.DB.QueryContext(ctx, `SELECT d.id, d.unit_id, COALESCE(u.name_ar, '`+companyPlace+`'), d.title, d.body, d.clause_id,
			CASE WHEN c.id IS NULL THEN NULL ELSE c.article_no || '.' || c.clause_no || ' ' || c.title END,
			a.display_name, d.issued_at, d.deactivated_at, k.at, (SELECT count(*) FROM org_directive_acks x WHERE x.directive_id = d.id)
		FROM org_directives d LEFT JOIN org_units u ON u.id = d.unit_id LEFT JOIN regulation_clauses c ON c.id = d.clause_id
		JOIN accounts a ON a.id = d.issued_by LEFT JOIN org_directive_acks k ON k.directive_id = d.id AND k.account_id = $1
		WHERE `+where+` ORDER BY d.active DESC, d.issued_at DESC LIMIT 300`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Directive{}
	for rows.Next() {
		var d Directive
		if err := rows.Scan(&d.ID, &d.UnitID, &d.Place, &d.Title, &d.Body, &d.ClauseID, &d.Clause, &d.IssuedBy, &d.IssuedAt, &d.ArchivedAt, &d.AckAt, &d.Acks); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Managed التوجيهات اللي بنطاق إدارته (والشركة لو نطاقه الشركة)، ويا عدد اللي أقرّوا من المعنيين.
func (s *Service) Managed(ctx context.Context, a core.Actor, sc core.Scope) ([]Directive, error) {
	all, err := s.directives(ctx, a.ID, `true`)
	if err != nil {
		return nil, err
	}
	out := []Directive{}
	for _, d := range all {
		if (d.UnitID == nil && sc.All) || (d.UnitID != nil && coversUnit(ctx, s.DB, sc, *d.UnitID)) {
			d.Audience = audience(ctx, s.DB, d.UnitID)
			out = append(out, d)
		}
	}
	return out, nil
}

// myUnits الوحدات اللي فوگ تعيينات الشخص الفعّالة (هي وأهلها لحد الأعلى).
func (s *Service) myUnits(ctx context.Context, me string) (map[string]bool, error) {
	rows, err := s.DB.QueryContext(ctx, `WITH RECURSIVE up AS (
			SELECT e.unit_id AS id FROM org_effective_assignments($2::date) e WHERE e.account_id = $1
			UNION SELECT u.parent_id FROM org_units u JOIN up ON u.id = up.id WHERE u.parent_id IS NOT NULL)
		SELECT id FROM up`, me, clock.Day(time.Now()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		m[id] = true
	}
	return m, rows.Err()
}

// Mine التوجيهات الفعّالة الموجهة إله: الشركة كلها، وإدارته، ووحدته (اللي فوگ تعيينه).
func (s *Service) Mine(ctx context.Context, me string) ([]Directive, error) {
	up, err := s.myUnits(ctx, me)
	if err != nil {
		return nil, err
	}
	all, err := s.directives(ctx, me, `d.active`)
	if err != nil {
		return nil, err
	}
	out := []Directive{}
	for _, d := range all {
		if d.UnitID == nil || up[*d.UnitID] || up[current(ctx, s.DB, *d.UnitID)] {
			out = append(out, d)
		}
	}
	return out, nil
}

// Ack الموظف يقرّ إنه قرا توجيه موجّه إله — مرة وحدة، وما يتغير.
func (s *Service) Ack(ctx context.Context, a core.Actor, id string) error {
	mine, err := s.Mine(ctx, a.ID)
	if err != nil {
		return err
	}
	for _, d := range mine {
		if d.ID != id {
			continue
		}
		if d.AckAt != nil {
			return nil
		}
		return s.tx(ctx, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, `INSERT INTO org_directive_acks (directive_id, account_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, id, a.ID); err != nil {
				return err
			}
			return audit.Record(ctx, tx, audit.FromActor(a, audit.Entry{Action: ActMyDirectives, TargetType: "org_directive", TargetID: id, Changes: map[string]any{"ack": true}}))
		})
	}
	return errNo
}
