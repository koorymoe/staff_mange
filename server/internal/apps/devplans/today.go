package devplans

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"alamani/internal/apps/profile"
	"alamani/internal/core"

	"github.com/lib/pq"
)

func init() {
	// مدير الإدارة: خطط مرفوعة تنتظر اعتماده (متأخرة إذا صار لها 3 أيام)
	profile.RegisterToday(profile.TodayItem{Key: "devplans-review", LabelAr: "🏛️ %d خطة تطوير تنتظر اعتمادك", Icon: "🏛️", Path: "/admin/devplans-review", Order: 22, Action: ActReview,
		Count: func(ctx context.Context, db *sql.DB, a core.Actor, sc core.Scope) (int, bool, error) {
			args := []any{a.ID, time.Now().Add(-72 * time.Hour)}
			where := "true"
			if !sc.All {
				args = append(args, pq.Array(sc.UnitIDs()))
				where = fmt.Sprintf(`d.unit_id = ANY($%d::uuid[])`, len(args))
			}
			var n, late int
			err := db.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE d.submitted_at < $2) FROM dev_plans d WHERE d.status = 'submitted' AND d.submitted_by IS DISTINCT FROM $1 AND d.created_by <> $1 AND `+where, args...).Scan(&n, &late)
			return n, late > 0, err
		}})
	// مدير الوحدة: خطط مرجّعة تنتظر تعديله
	profile.RegisterToday(profile.TodayItem{Key: "devplans-returned", LabelAr: "↩️ %d خطة تطوير مرجّعة تنتظر تعديلك", Icon: "↩️", Path: "/admin/devplans", Order: 23, Action: ActWrite,
		Count: func(ctx context.Context, db *sql.DB, a core.Actor, sc core.Scope) (int, bool, error) {
			args := []any{}
			where := "true"
			if !sc.All {
				args = append(args, pq.Array(sc.UnitIDs()))
				where = `d.unit_id = ANY($1::uuid[])`
			}
			var n int
			err := db.QueryRowContext(ctx, `SELECT count(*) FROM dev_plans d WHERE d.status = 'returned' AND `+where, args...).Scan(&n)
			return n, n > 0, err
		}})
}
