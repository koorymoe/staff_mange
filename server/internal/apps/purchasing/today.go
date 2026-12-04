package purchasing

import (
	"context"
	"database/sql"
	"time"

	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

func init() {
	profile.RegisterToday(profile.TodayItem{Key: "purchasing", LabelAr: "🛒 %d طلب مواد ينتظر التسعير", Icon: "🛒", Path: "/admin/purchasing", Order: 31, Action: ActHandle,
		Count: func(ctx context.Context, db *sql.DB, _ core.Actor, _ core.Scope) (int, bool, error) {
			var n, late int
			err := db.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE created_at < $1) FROM material_requests WHERE status = 'new'`, time.Now().Add(-24*time.Hour)).Scan(&n, &late)
			return n, late > 0, err
		}})
}
