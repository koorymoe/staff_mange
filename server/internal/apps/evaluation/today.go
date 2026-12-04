package evaluation

import (
	"context"
	"database/sql"

	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

func init() {
	profile.RegisterToday(profile.TodayItem{Key: "to_rate", LabelAr: "⭐ %d حجز تقيّم كادره", Icon: "⭐", Path: "/me/evaluation", Order: 13, Action: ActMine,
		Count: func(ctx context.Context, db *sql.DB, a core.Actor, _ core.Scope) (int, bool, error) {
			l, err := (&Service{DB: db}).ToRateList(ctx, a)
			return len(l), false, err
		}})
	profile.RegisterToday(profile.TodayItem{Key: "eval_confirm", LabelAr: "⚖️ %d تنتظر تأكيدك (تقييم سلبي، مشكلة، أو اعتراض)", Icon: "⚖️", Path: "/admin/eval-confirm", Order: 28, Action: ActConfirm,
		Count: func(ctx context.Context, db *sql.DB, a core.Actor, sc core.Scope) (int, bool, error) {
			q, err := (&Service{DB: db}).ConfirmQueue(ctx, a, sc)
			return len(q.Ratings) + len(q.Problems) + len(q.Objections), false, err
		}})
	// أعذار التأخير اللي تنتظر المسؤول المباشر (بوحدات نطاقه، بلا عذره هو)
	profile.RegisterToday(profile.TodayItem{Key: "excuses", LabelAr: "🕘 %d عذر تأخير ينتظر قرارك", Icon: "🕘", Path: "/admin/eval-team", Order: 29, Action: ActTeam,
		Count: func(ctx context.Context, db *sql.DB, a core.Actor, sc core.Scope) (int, bool, error) {
			l, err := (&Service{DB: db}).TeamExcuses(ctx, sc)
			n := 0
			for _, x := range l {
				if x.Status == "pending" && x.AccountID != a.ID {
					n++
				}
			}
			return n, false, err
		}})
}
