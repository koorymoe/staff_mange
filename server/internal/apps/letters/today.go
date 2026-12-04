package letters

import (
	"context"
	"database/sql"
	"time"

	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

func init() {
	profile.RegisterToday(profile.TodayItem{Key: "letters", LabelAr: "📄 %d كتاب رسمي ينتظر جوابك", Icon: "📄", Path: "/admin/letters", Order: 21, Action: ActDecide,
		Count: func(ctx context.Context, db *sql.DB, a core.Actor, _ core.Scope) (int, bool, error) {
			var n, late int
			err := db.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE created_at < $2) FROM employee_letters WHERE status = 'pending' AND account_id <> $1`, a.ID, time.Now().Add(-48*time.Hour)).Scan(&n, &late)
			return n, late > 0, err
		}})
}
