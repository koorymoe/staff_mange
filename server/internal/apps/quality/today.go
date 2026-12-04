package quality

import (
	"context"
	"database/sql"
	"time"

	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

func init() {
	profile.RegisterToday(profile.TodayItem{Key: "followups", LabelAr: "📞 %d زبون ينتظر اتصال المتابعة", Icon: "📞", Path: "/admin/followups", Order: 26, Action: ActView,
		Count: func(ctx context.Context, db *sql.DB, a core.Actor, _ core.Scope) (int, bool, error) {
			var n, late int
			err := db.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE due_at < $2) FROM quality_followups WHERE status = 'pending' AND (assignee_id IS NULL OR assignee_id = $1)`, a.ID, time.Now()).Scan(&n, &late)
			return n, late > 0, err
		}})
}

func init() {
	profile.RegisterToday(profile.TodayItem{Key: "complaints_mine", LabelAr: "📣 %d شكوى مكلّف بيها مفتوحة", Icon: "📣", Path: "/admin/complaints", Order: 25, Action: ActView,
		Count: func(ctx context.Context, db *sql.DB, a core.Actor, _ core.Scope) (int, bool, error) {
			var n int
			err := db.QueryRowContext(ctx, `SELECT count(*) FROM complaints WHERE assignee_id = $1 AND status IN ('new','in_progress')`, a.ID).Scan(&n)
			return n, false, err
		}})
}
