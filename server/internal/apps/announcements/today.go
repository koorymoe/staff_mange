package announcements

import (
	"context"
	"database/sql"
	"time"

	"alamani/internal/apps/profile"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

func init() {
	profile.RegisterToday(profile.TodayItem{Key: "announcements", LabelAr: "📢 %d إعلان مهم ما قريته", Icon: "📢", Path: "/", Order: 1, Action: ActView,
		Count: func(ctx context.Context, db *sql.DB, a core.Actor, _ core.Scope) (int, bool, error) {
			var n int
			err := db.QueryRowContext(ctx, `SELECT count(*) FROM announcements n WHERE n.important AND n.active AND (n.expires_at IS NULL OR n.expires_at > $3)
				AND NOT EXISTS (SELECT 1 FROM announcement_reads r WHERE r.announcement_id = n.id AND r.account_id = $1) AND $1 IN (`+audienceSQL+`)`, a.ID, clock.Day(time.Now()), time.Now()).Scan(&n)
			return n, n > 0, err
		}})
}
