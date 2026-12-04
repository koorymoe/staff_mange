package fleet

import (
	"context"
	"database/sql"

	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

func init() {
	profile.RegisterToday(profile.TodayItem{Key: "fleet", LabelAr: "🚗 %d بالسيارات ينتظر (حجز للموافقة أو عطل مفتوح)", Icon: "🚗", Path: "/admin/fleet", Order: 33, Action: ActMonitor,
		Count: func(ctx context.Context, db *sql.DB, _ core.Actor, _ core.Scope) (int, bool, error) {
			var res, inc int
			err := db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM fleet_reservations WHERE status = 'pending' AND from_at > now()),
				(SELECT count(*) FROM fleet_incidents WHERE resolved_at IS NULL)`).Scan(&res, &inc)
			return res + inc, inc > 0, err
		}})
}
