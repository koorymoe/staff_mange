package ideas

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"alamani/internal/apps/profile"
	"alamani/internal/core"
	"alamani/internal/platform/clock"

	"github.com/lib/pq"
)

func init() {
	profile.RegisterToday(profile.TodayItem{Key: "ideas", LabelAr: "💡 %d فكرة تنتظر ردك", Icon: "💡", Path: "/admin/ideas", Order: 20, Action: ActReview,
		Count: func(ctx context.Context, db *sql.DB, a core.Actor, sc core.Scope) (int, bool, error) {
			args := []any{a.ID, time.Now().Add(-ReplyWithin)}
			where := "true"
			if !sc.All {
				args = append(args, pq.Array(sc.UnitIDs()), clock.Day(time.Now()))
				where = fmt.Sprintf(`i.account_id IN (SELECT account_id FROM org_effective_assignments($%d::date) WHERE unit_id = ANY($%d::uuid[]))`, len(args), len(args)-1)
			}
			var n, late int
			err := db.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE i.created_at < $2) FROM employee_ideas i WHERE i.status = 'new' AND i.account_id <> $1 AND `+where, args...).Scan(&n, &late)
			return n, late > 0, err
		}})
}
