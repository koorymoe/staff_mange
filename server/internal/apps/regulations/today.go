package regulations

import (
	"context"
	"database/sql"

	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

func init() {
	profile.RegisterToday(profile.TodayItem{Key: "regulations", LabelAr: "📜 لائحة العمل تنتظر موافقتك (%d)", Icon: "📜", Path: "/me/regulations", Order: 2, Action: ActRead,
		Count: func(ctx context.Context, db *sql.DB, a core.Actor, _ core.Scope) (int, bool, error) {
			if a.IsOwner {
				return 0, false, nil
			}
			v, err := (&Service{DB: db}).Mine(ctx, a)
			if err != nil || v.Accepted || len(v.Articles) == 0 {
				return 0, false, err
			}
			return 1, true, nil
		}})
}
