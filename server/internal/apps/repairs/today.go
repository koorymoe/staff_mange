package repairs

import (
	"context"
	"database/sql"
	"time"

	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

func init() {
	// أجهزة الزبائن اللي بالورشة (حمرة إذا جهاز صار له أكثر من أسبوع)، وزائد اللي موعدها اليوم أو فات وما استلمناها.
	profile.RegisterToday(profile.TodayItem{Key: "repairs", LabelAr: "🔧 %d جهاز زبون بالورشة أو ينتظر الاستلام", Icon: "🔧", Path: "/admin/repairs", Order: 27, Action: ActManage,
		Count: func(ctx context.Context, db *sql.DB, _ core.Actor, _ core.Scope) (int, bool, error) {
			var n, late int
			err := db.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE status = 'received' OR (status = 'new' AND (appointment IS NULL OR appointment <= (now() AT TIME ZONE 'Asia/Baghdad')::date))),
				count(*) FILTER (WHERE status = 'received' AND received_at < $1) FROM repair_tickets WHERE status IN ('new','received')`, time.Now().AddDate(0, 0, -LateDays)).Scan(&n, &late)
			return n, late > 0, err
		}})
}
