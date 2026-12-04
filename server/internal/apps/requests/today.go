package requests

import (
	"context"
	"database/sql"
	"time"

	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

func init() {
	profile.RegisterToday(profile.TodayItem{Key: "requests", LabelAr: "📬 %d طلب من الموظفين ينتظر ردك", Icon: "📬", Path: "/admin/requests", Order: 22, Action: ActInbox,
		Count: func(ctx context.Context, db *sql.DB, a core.Actor, _ core.Scope) (int, bool, error) {
			var n, late int
			err := db.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE created_at < $2 OR priority = 'urgent') FROM manager_requests WHERE status = 'open' AND requester_id <> $1`, a.ID, time.Now().Add(-RemindAfter)).Scan(&n, &late)
			return n, late > 0, err
		}})
}
