package solar

import (
	"context"
	"database/sql"
	"time"

	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

func init() {
	profile.RegisterToday(profile.TodayItem{Key: "solar_tech", LabelAr: "☀️ %d استفسار طاقة شمسية ينتظر تقني", Icon: "☀️", Path: "/admin/solar", Order: 27, Action: ActTech,
		Count: func(ctx context.Context, db *sql.DB, a core.Actor, _ core.Scope) (int, bool, error) {
			var n, late int
			err := db.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE created_at < $2) FROM solar_inquiries
				WHERE tech_outcome IS NULL AND verified_at IS NULL AND answered_at IS NULL AND (tech_id IS NULL OR tech_id = $1)`, a.ID, time.Now().Add(-TechSLA)).Scan(&n, &late)
			return n, late > 0, err
		}})
}
