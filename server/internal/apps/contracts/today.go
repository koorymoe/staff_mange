package contracts

import (
	"context"
	"database/sql"

	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

func init() {
	profile.RegisterToday(profile.TodayItem{Key: "contract_failed", LabelAr: "🔄 %d زيارة عقد صيانة ما انفتح حجزها", Icon: "🔄", Path: "/admin/contracts", Order: 34, Action: ActView,
		Count: func(ctx context.Context, db *sql.DB, _ core.Actor, _ core.Scope) (int, bool, error) {
			var n int
			err := db.QueryRowContext(ctx, `SELECT count(*) FROM contract_visits WHERE status = 'failed' AND due_date >= (now() AT TIME ZONE 'Asia/Baghdad')::date`).Scan(&n)
			return n, n > 0, err
		}})
}
