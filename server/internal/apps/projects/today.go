package projects

import (
	"context"
	"database/sql"

	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

func init() {
	profile.RegisterToday(profile.TodayItem{Key: "stalled_projects", LabelAr: "🏗️ %d مشروع إلك واكف", Icon: "🏗️", Path: "/admin/projects", Order: 15, Action: ActOwn,
		Count: func(ctx context.Context, db *sql.DB, a core.Actor, _ core.Scope) (int, bool, error) {
			var n int
			err := db.QueryRowContext(ctx, `SELECT count(*) FROM projects p, projects_config c WHERE c.id = 1 AND p.owner_id = $1 AND p.status = 'active'
				AND p.last_move_at < now() - make_interval(days => c.stall_days)`, a.ID).Scan(&n)
			return n, n > 0, err
		}})
}
