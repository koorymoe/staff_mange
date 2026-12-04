package devplans

import (
	"context"
	"strconv"
	"time"

	"alamani/internal/core"
	"alamani/internal/platform/clock"

	"github.com/lib/pq"
)

func pqArr(dst *[]string) any { return pq.Array(dst) }

type Item struct {
	ID       string     `json:"id"`
	Kind     string     `json:"kind"`
	Title    string     `json:"title"`
	Solution *string    `json:"solution"`
	Due      string     `json:"due"`
	Owner    string     `json:"owner"`
	Progress int        `json:"progress"`
	DoneAt   *time.Time `json:"doneAt"`
	Late     bool       `json:"late"`
}

type Plan struct {
	ID         string     `json:"id"`
	UnitID     string     `json:"unitId"`
	Unit       string     `json:"unit"`
	Month      string     `json:"month"`
	Status     string     `json:"status"`
	Diagnosis  *string    `json:"diagnosis"`
	By         string     `json:"by"`
	Submitted  *time.Time `json:"submittedAt"`
	Reviewer   *string    `json:"reviewer"`
	ReviewNote *string    `json:"reviewNote"`
	Items      []Item     `json:"items"`
	Progress   int        `json:"progress"` // معدّل البنود
}

func (s *Service) plans(ctx context.Context, sc core.Scope, where string, args ...any) ([]Plan, error) {
	if !sc.All { // النطاق بالـSQL قبل الحد
		args = append(args, pq.Array(sc.UnitIDs()))
		where = "(" + where + ") AND d.unit_id = ANY($" + strconv.Itoa(len(args)) + "::uuid[])"
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT d.id, d.unit_id, u.name_ar, to_char(d.month, 'YYYY-MM'), d.status, d.diagnosis, c.display_name, d.submitted_at, r.display_name, d.review_note
		FROM dev_plans d JOIN org_units u ON u.id = d.unit_id JOIN accounts c ON c.id = d.created_by LEFT JOIN accounts r ON r.id = d.reviewed_by
		WHERE `+where+` ORDER BY d.month DESC, u.name_ar LIMIT 300`, args...)
	if err != nil {
		return nil, err
	}
	var out []Plan
	for rows.Next() {
		var p Plan
		if err := rows.Scan(&p.ID, &p.UnitID, &p.Unit, &p.Month, &p.Status, &p.Diagnosis, &p.By, &p.Submitted, &p.Reviewer, &p.ReviewNote); err != nil {
			rows.Close()
			return nil, err
		}
		if covers(sc, p.UnitID) {
			out = append(out, p)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		ir, err := s.DB.QueryContext(ctx, `SELECT i.id, i.kind, i.title, i.solution, to_char(i.due_date, 'YYYY-MM-DD'), a.display_name, i.progress, i.done_at,
				i.done_at IS NULL AND i.due_date < (now() AT TIME ZONE 'Asia/Baghdad')::date
			FROM dev_plan_items i JOIN accounts a ON a.id = i.owner_id WHERE i.plan_id = $1 AND i.removed_at IS NULL ORDER BY i.kind DESC, i.due_date`, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Items = []Item{}
		sum := 0
		for ir.Next() {
			var it Item
			if err := ir.Scan(&it.ID, &it.Kind, &it.Title, &it.Solution, &it.Due, &it.Owner, &it.Progress, &it.DoneAt, &it.Late); err != nil {
				ir.Close()
				return nil, err
			}
			sum += it.Progress
			out[i].Items = append(out[i].Items, it)
		}
		ir.Close()
		if n := len(out[i].Items); n > 0 {
			out[i].Progress = sum / n
		}
	}
	if out == nil {
		out = []Plan{}
	}
	return out, nil
}

type UnitRow struct {
	UnitID string  `json:"unitId"`
	Unit   string  `json:"unit"`
	PlanID *string `json:"planId"`
	Status *string `json:"status"`
}

// Units ١ وحدات نطاقي (الهيكل الفعّال) وحالة خطة كل وحدة بالشهر.
func (s *Service) Units(ctx context.Context, sc core.Scope, month string) ([]UnitRow, error) {
	m, err := parseMonth(month)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT u.id, u.name_ar, d.id, d.status FROM org_units u JOIN org_structure_versions v ON v.id = u.version_id AND v.status = 'active'
		LEFT JOIN dev_plans d ON d.unit_id = u.id AND d.month = $1 WHERE u.active ORDER BY u.name_ar`, m)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UnitRow{}
	for rows.Next() {
		var r UnitRow
		if err := rows.Scan(&r.UnitID, &r.Unit, &r.PlanID, &r.Status); err != nil {
			return nil, err
		}
		if covers(sc, r.UnitID) {
			out = append(out, r)
		}
	}
	return out, rows.Err()
}

func (s *Service) Get(ctx context.Context, sc core.Scope, id string) (Plan, error) {
	l, err := s.plans(ctx, sc, `d.id::text = $1`, id)
	if err != nil {
		return Plan{}, err
	}
	if len(l) == 0 {
		return Plan{}, errNo
	}
	return l[0], nil
}

// ForReview ٢ المرفوعة بنطاقي (بلا اللي رفعتها)، والمحسومة آخر 60 يوم.
func (s *Service) ForReview(ctx context.Context, by core.Actor, sc core.Scope) ([]Plan, error) {
	return s.plans(ctx, sc, `d.submitted_by IS DISTINCT FROM $1 AND d.created_by <> $1 AND (d.status = 'submitted' OR (d.status IN ('approved','returned') AND d.reviewed_at > now() - interval '60 days'))`, by.ID)
}

type Opt struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Staff المسؤولين عن البنود: موظفين وحدات نطاقي (مراجعة 12-04).
func (s *Service) Staff(ctx context.Context, sc core.Scope) ([]Opt, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT a.id, a.display_name FROM accounts a WHERE a.kind = 'staff' AND a.active AND ($1
		OR a.id IN (SELECT account_id FROM org_effective_assignments($2::date) WHERE unit_id = ANY($3::uuid[]))) ORDER BY a.display_name`,
		sc.All, clock.Day(s.now()), pq.Array(sc.UnitIDs()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Opt{}
	for rows.Next() {
		var o Opt
		if err := rows.Scan(&o.ID, &o.Label); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
