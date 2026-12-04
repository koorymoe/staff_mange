package training

import (
	"context"
	"database/sql"
	"time"

	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

func init() {
	profile.RegisterToday(profile.TodayItem{Key: "training_mine", LabelAr: "🎓 %d تدريب مطلوب منك", Icon: "🎓", Path: "/me/training", Order: 12, Action: ActMine,
		Count: func(ctx context.Context, db *sql.DB, a core.Actor, _ core.Scope) (int, bool, error) {
			var n, late int
			err := db.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE due_at < $2) FROM training_needs WHERE account_id = $1 AND status IN ('open','in_training') AND kind <> 'skill_gap'`, a.ID, time.Now()).Scan(&n, &late)
			return n, late > 0, err
		}})
	profile.RegisterToday(profile.TodayItem{Key: "training", LabelAr: "🎯 %d تدريب مفتوح بالماتشينغ", Icon: "🎯", Path: "/admin/training", Order: 23, Action: ActManage,
		Count: func(ctx context.Context, db *sql.DB, a core.Actor, _ core.Scope) (int, bool, error) {
			var n, late int
			err := db.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE kind <> 'skill_gap'), count(*) FILTER (WHERE due_at < $2) FROM training_needs WHERE account_id <> $1 AND status IN ('open','in_training')`, a.ID, time.Now()).Scan(&n, &late)
			return n, late > 0, err
		}})
}
