package workflow

import (
	"context"
	"database/sql"

	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

func init() {
	profile.RegisterToday(profile.TodayItem{Key: "approvals", LabelAr: "✅ %d طلب موافقة ينتظر قرارك", Icon: "✅", Path: "/me/approvals", Order: 14, Action: ActMine,
		Count: func(ctx context.Context, db *sql.DB, a core.Actor, _ core.Scope) (int, bool, error) {
			l, err := (&Service{DB: db}).Tasks(ctx, a)
			return len(l), false, err
		}})
}
