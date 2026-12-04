package itassets

import (
	"context"
	"database/sql"

	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

func init() {
	profile.RegisterToday(profile.TodayItem{Key: "it_faults", LabelAr: "🛠️ %d جهاز بيه عطل مبلّغ", Icon: "🛠️", Path: "/admin/it", Order: 25, Action: ActManage,
		Count: func(ctx context.Context, db *sql.DB, _ core.Actor, _ core.Scope) (int, bool, error) {
			var n int
			err := db.QueryRowContext(ctx, `SELECT count(*) FROM it_assets a WHERE a.status <> 'retired' AND COALESCE((SELECT l.kind = 'fault' FROM it_asset_logs l
				WHERE l.asset_id = a.id AND l.kind IN ('fault','repair','maintenance') ORDER BY l.at DESC, l.id DESC LIMIT 1), false)`).Scan(&n)
			return n, n > 0, err
		}})
}
