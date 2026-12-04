package media

import (
	"context"
	"database/sql"

	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

func init() {
	profile.RegisterToday(profile.TodayItem{Key: "media", LabelAr: "📸 %d مشروع ينتظر موعد تصوير", Icon: "📸", Path: "/admin/media", Order: 30, Action: ActManage,
		Count: func(ctx context.Context, db *sql.DB, _ core.Actor, _ core.Scope) (int, bool, error) {
			var n int
			err := db.QueryRowContext(ctx, `SELECT count(*) FROM media_briefs WHERE status = 'new'`).Scan(&n)
			return n, false, err
		}})
}
