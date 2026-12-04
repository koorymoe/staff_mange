package bookings

import (
	"context"
	"database/sql"
	"time"

	"alamani/internal/apps/profile"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

func init() {
	profile.RegisterToday(profile.TodayItem{Key: "my_bookings", LabelAr: "🧰 %d حجز عليك اليوم", Icon: "🧰", Path: "/me/bookings", Order: 10, Action: ActMine,
		Count: func(ctx context.Context, db *sql.DB, a core.Actor, _ core.Scope) (int, bool, error) {
			var n int
			err := db.QueryRowContext(ctx, `SELECT count(*) FROM bookings b WHERE b.status IN ('confirmed','in_progress') AND b.appointment = $2
				AND EXISTS (SELECT 1 FROM booking_crew c WHERE c.booking_id = b.id AND c.removed_at IS NULL AND c.account_id = $1)`, a.ID, clock.Format(clock.Day(time.Now()))).Scan(&n)
			return n, false, err
		}})
}
