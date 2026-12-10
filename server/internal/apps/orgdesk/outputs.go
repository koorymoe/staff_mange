package orgdesk

import (
	"context"
	"time"

	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// ═══ المخرجات (نقل تبويب «المخرجات» القديم 12-10) ═══
// بالقديم كانت لكل فقرة لائحة من نقاط ماتركس؛ الجديد ما يربط التقييم بفقرات، فالمخرجات هنا لكل شخص بالوحدة وتحتها:
// درجة التقييم الشهرية، والمهام (بوقتها/متأخرة/فاتت)، والمشاكل اللي غلطان بيها، والشكاوي عليه — كلها أرقام مسجلة بالنظام.

type OutputRow struct {
	AccountID    string   `json:"accountId"`
	Name         string   `json:"name"`
	Unit         string   `json:"unit"`
	Position     string   `json:"position"`
	Final        *float64 `json:"final"` // درجة الشهر (لو انحسب)
	TasksOnTime  int      `json:"tasksOnTime"`
	TasksLate    int      `json:"tasksLate"`
	TasksOverdue int      `json:"tasksOverdue"`
	Problems     int      `json:"problems"`
	Complaints   int      `json:"complaints"`
}

type Outputs struct {
	Unit  UnitRef     `json:"unit"`
	Month string      `json:"month"`
	Rows  []OutputRow `json:"rows"`
	Avg   *float64    `json:"avg"`
}

// Outputs مخرجات وحدة (هي وكل اللي تحتها) بشهر — للي يدير الوحدة (orgdesk.manage بنطاقه) بس، لأن بيها درجات ناس.
func (s *Service) Outputs(ctx context.Context, sc core.Scope, unit, month string) (Outputs, error) {
	var o Outputs
	if !coversUnit(ctx, s.DB, sc, unit) {
		return o, errNo
	}
	cur := current(ctx, s.DB, unit)
	if cur == "" {
		return o, errNo
	}
	m, err := monthOf(month, time.Now())
	if err != nil {
		return o, err
	}
	end := m.AddDate(0, 1, 0)
	today := clock.Day(time.Now())
	o.Month, o.Rows = m.Format("2006-01"), []OutputRow{}
	if err := s.DB.QueryRowContext(ctx, `SELECT id, name_ar FROM org_units WHERE id = $1`, cur).Scan(&o.Unit.ID, &o.Unit.Name); err != nil {
		return o, err
	}
	rows, err := s.DB.QueryContext(ctx, `WITH RECURSIVE sub AS (SELECT id FROM org_units WHERE id = $1 UNION SELECT u.id FROM org_units u JOIN sub ON u.parent_id = sub.id WHERE u.active),
		ppl AS (SELECT DISTINCT ON (e.account_id) e.account_id, u.name_ar AS unit, p.name_ar AS pos FROM org_effective_assignments($4::date) e
			JOIN org_units u ON u.id = e.unit_id JOIN org_positions p ON p.id = e.position_id WHERE e.unit_id IN (SELECT id FROM sub)
			ORDER BY e.account_id, p.authority_rank DESC)
		SELECT a.id, a.display_name, ppl.unit, ppl.pos,
			(SELECT final FROM eval_snapshots x WHERE x.account_id = a.id AND x.month = $2),
			(SELECT count(*) FROM eval_tasks t WHERE t.assignee_id = a.id AND t.due_on >= $2 AND t.due_on < $3 AND t.status = 'done' AND (t.done_at AT TIME ZONE 'Asia/Baghdad')::date <= t.due_on),
			(SELECT count(*) FROM eval_tasks t WHERE t.assignee_id = a.id AND t.due_on >= $2 AND t.due_on < $3 AND t.status = 'done' AND (t.done_at AT TIME ZONE 'Asia/Baghdad')::date > t.due_on),
			(SELECT count(*) FROM eval_tasks t WHERE t.assignee_id = a.id AND t.due_on >= $2 AND t.due_on < $3 AND t.status IN ('open','claimed') AND t.due_on < $4),
			(SELECT count(*) FROM eval_problems x WHERE x.at_fault = a.id AND x.created_at >= $2 AND x.created_at < $3),
			(SELECT count(*) FROM complaints c WHERE c.employee_id = a.id AND c.created_at >= $2 AND c.created_at < $3)
		FROM ppl JOIN accounts a ON a.id = ppl.account_id ORDER BY ppl.unit, a.display_name`, cur, m, end, today)
	if err != nil {
		return o, err
	}
	defer rows.Close()
	sum, n := 0.0, 0
	for rows.Next() {
		var r OutputRow
		if err := rows.Scan(&r.AccountID, &r.Name, &r.Unit, &r.Position, &r.Final, &r.TasksOnTime, &r.TasksLate, &r.TasksOverdue, &r.Problems, &r.Complaints); err != nil {
			return o, err
		}
		if r.Final != nil {
			sum += *r.Final
			n++
		}
		o.Rows = append(o.Rows, r)
	}
	if n > 0 {
		avg := float64(int(sum/float64(n)*10+0.5)) / 10
		o.Avg = &avg
	}
	return o, rows.Err()
}
