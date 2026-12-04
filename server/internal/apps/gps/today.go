package gps

import (
	"context"
	"database/sql"

	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

func init() {
	// مسؤول الـGPS: أجهزة ما انسلّمت بعد + تجديدات تنتظر قراره + صيانة مفتوحة
	profile.RegisterToday(profile.TodayItem{Key: "gps_open", LabelAr: "📡 %d طلب GPS مفتوح (جهاز، تجديد، صيانة)", Icon: "📡", Path: "/admin/gps", Order: 30, Action: ActManage,
		Count: func(ctx context.Context, db *sql.DB, _ core.Actor, _ core.Scope) (int, bool, error) {
			var n int
			err := db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM gps_devices WHERE status IN ('new','checked','activated'))
				+ (SELECT count(*) FROM gps_renewals WHERE status = 'pending') + (SELECT count(*) FROM gps_maintenance WHERE status <> 'done')`).Scan(&n)
			return n, false, err
		}})
	// متابعة المنتهي: اللي وصل وقت الاتصال، أو الشريحة تحتاج حرق (حمرة)
	profile.RegisterToday(profile.TodayItem{Key: "gps_followup", LabelAr: "☎️ %d اشتراك GPS منتهي ينتظر اتصال أو حرق شريحة", Icon: "☎️", Path: "/admin/gps-followup", Order: 31, Action: ActFollowup,
		Count: func(ctx context.Context, db *sql.DB, _ core.Actor, _ core.Scope) (int, bool, error) {
			l, err := New(db).Expired(ctx, "")
			n, burn := 0, 0
			for _, e := range l {
				switch e.Stage {
				case StageCallDue:
					n++
				case StageBurnDue:
					n++
					burn++
				}
			}
			return n, burn > 0, err
		}})
}
