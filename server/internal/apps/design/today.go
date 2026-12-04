package design

import (
	"context"
	"database/sql"

	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

func init() {
	profile.RegisterToday(profile.TodayItem{Key: "design_mine", LabelAr: "✏️ %d تخصص تصميم عليك", Icon: "✏️", Path: "/me/designs", Order: 11, Action: ActWork,
		Count: func(ctx context.Context, db *sql.DB, a core.Actor, _ core.Scope) (int, bool, error) {
			var n, late int
			err := db.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE c.due_date < `+todaySQL+`) FROM design_sections c JOIN design_sets t ON t.id = c.set_id
				WHERE c.assignee_id = $1 AND t.archived_at IS NULL AND c.status IN ('todo','in_progress','returned')`, a.ID).Scan(&n, &late)
			return n, late > 0, err
		}})
	profile.RegisterToday(profile.TodayItem{Key: "design_review", LabelAr: "🔍 %d تصميم ينتظر مراجعتك", Icon: "🔍", Path: "/admin/design-review", Order: 24, Action: ActReview,
		Count: func(ctx context.Context, db *sql.DB, a core.Actor, _ core.Scope) (int, bool, error) {
			var n int
			err := db.QueryRowContext(ctx, `SELECT count(*) FROM design_sections c JOIN design_sets t ON t.id = c.set_id
				WHERE c.status = 'review' AND t.archived_at IS NULL AND c.assignee_id IS DISTINCT FROM $1`, a.ID).Scan(&n)
			return n, false, err
		}})
}
