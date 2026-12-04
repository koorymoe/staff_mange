package tools

import (
	"context"
	"database/sql"
	"time"

	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

func init() {
	profile.RegisterToday(profile.TodayItem{Key: "shortages", LabelAr: "🧰 %d نقص بالجرد مفتوح", Icon: "🧰", Path: "/admin/tool-store", Order: 32, Action: ActStore,
		Count: func(ctx context.Context, db *sql.DB, _ core.Actor, _ core.Scope) (int, bool, error) {
			var n, late int
			err := db.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE created_at < $1) FROM tool_shortages WHERE status = 'open'`, time.Now().Add(-3*24*time.Hour)).Scan(&n, &late)
			return n, late > 0, err
		}})
}
