package finance

import (
	"context"
	"database/sql"
	"time"

	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

func init() {
	profile.RegisterToday(profile.TodayItem{Key: "finance_audit", LabelAr: "🧾 %d حجز منجز ينتظر التدقيق", Icon: "🧾", Path: "/admin/finance-audit", Order: 29, Action: ActAudit,
		Count: func(ctx context.Context, db *sql.DB, a core.Actor, _ core.Scope) (int, bool, error) {
			l, err := (&Service{DB: db}).Queue(ctx, a, "todo", "", "")
			late := false
			for _, r := range l {
				late = late || (r.DoneAt != nil && time.Since(*r.DoneAt) > 24*time.Hour) // بند «الاعتماد خلال يوم»
			}
			return len(l), late, err
		}})
}
