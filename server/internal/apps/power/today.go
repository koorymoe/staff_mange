package power

import (
	"context"
	"database/sql"

	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

// «شغلي اليوم» (PLAN ٣.٥): الفني يشوف مهامه، والمشرف التقارير اللي تنتظره والأعطال الحرجة.
func init() {
	profile.RegisterToday(profile.TodayItem{Key: "power_field", LabelAr: "⚡ %d مهمة مولدات/كهرباء عليك", Icon: "⚡", Path: "/me/power", Order: 34, Action: ActField,
		Count: func(ctx context.Context, db *sql.DB, a core.Actor, _ core.Scope) (int, bool, error) {
			var n, late int
			err := db.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE due_at < now()) FROM power_tasks WHERE assigned_to = $1 AND status IN ('assigned','accepted','on_site','returned')`, a.ID).Scan(&n, &late)
			return n, late > 0, err
		}})
	profile.RegisterToday(profile.TodayItem{Key: "power_review", LabelAr: "⚡ %d بالمولدات ينتظرك (تقرير للمراجعة أو عطل حرج)", Icon: "⚡", Path: "/admin/power", Order: 35, Action: ActDispatch,
		Count: func(ctx context.Context, db *sql.DB, _ core.Actor, _ core.Scope) (int, bool, error) {
			var rep, crit int
			err := db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM power_tasks WHERE status = 'submitted'),
				(SELECT count(*) FROM power_faults WHERE status IN ('open','in_progress') AND severity = 'critical')`).Scan(&rep, &crit)
			return rep + crit, crit > 0, err
		}})
}
