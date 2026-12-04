package employment

import (
	"context"
	"database/sql"
	"time"

	"alamani/internal/apps/profile"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

func init() {
	// العقود اللي تحتاج متابعة: تنتهي خلال 30 يوم بلا تجديد، خلصت، أو ماكو عقد. حمرة إذا اكو منتهي/بلا عقد أو ينتهي خلال أسبوع.
	profile.RegisterToday(profile.TodayItem{Key: "employment", LabelAr: "📅 %d عقد موظف يحتاج متابعة", Icon: "📅", Path: "/admin/employment", Order: 26, Action: ActManage,
		Count: func(ctx context.Context, db *sql.DB, _ core.Actor, _ core.Scope) (int, bool, error) {
			var n, late int
			err := db.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE status IN ('expiring','expired','none')),
				count(*) FILTER (WHERE status IN ('expired','none') OR (status = 'expiring' AND ends_on <= $1::date + 7)) FROM employment_status($1)`, clock.Day(time.Now())).Scan(&n, &late)
			return n, late > 0, err
		}})
}
