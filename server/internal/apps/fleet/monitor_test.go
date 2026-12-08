package fleet_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"alamani/internal/apps/files"
	"alamani/internal/apps/fleet"
	"alamani/internal/apps/notifications"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// قبول النظام (assets) — FLEET.md ٨ فحوصات المراقب: +50 كم بين مشوارين، وقود/100 كم > 1.4× المعدل، وقود بلا مشوار ذاك اليوم.
func TestFix_Accept_MonitorChecks(t *testing.T) {
	now := time.Now()
	var svc *fleet.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		notifications.Mount(rt, notifications.NewService(e.DB))
		svc = fleet.New(e.DB, files.New(e.DB, t.TempDir()))
		svc.Now = func() time.Time { return now }
		fleet.Mount(rt, svc)
	})
	O := e.Owner
	today := clock.Day(now)
	at := func(off, hour int) time.Time { return today.AddDate(0, 0, off).Add(time.Duration(hour) * time.Hour) }
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	grant := func(acc, roleID string) {
		e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": acc, "roleId": roleID, "scope": "global", "startDate": clock.Format(today), "reason": "اختبار"})
	}
	adm, admTok := e.Staff("fleetadm", "إداري الكميات")
	mon, _ := e.Staff("mon", "المراقب")
	grant(adm, role("fl_adm", "fleet.manage", "fleet.monitor", "fleet.use"))
	grant(mon, role("fl_mon", "fleet.monitor"))
	car := e.Must(admTok, 201, "POST", "/api/v1/fleet/vehicles", map[string]any{"name": "هايلوكس الفحص", "plate": "4321 بغداد", "odometer": 1000})["id"].(string)

	trip := func(off, from, to int) {
		t.Helper()
		if _, err := e.DB.Exec(`INSERT INTO fleet_missions (vehicle_id, driver_id, purpose, destination, start_km, end_km, status, started_by, started_at, ended_by, ended_at)
			VALUES ($1, $2, 'نصب كاميرات', 'المنصور', $3, $4, 'done', $2, $5, $2, $6)`, car, adm, from, to, at(off, 9), at(off, 13)); err != nil {
			t.Fatal(err)
		}
	}
	trip(-3, 1000, 1100)
	trip(-2, 1180, 1200) // 80 كم بلا مشوار ← تنبيه
	trip(-1, 1220, 1250) // 20 كم ← لا
	var file string
	if err := e.DB.QueryRow(`INSERT INTO files (app, purpose, original_name, content_type, size_bytes, sha256, uploaded_by)
		VALUES ('fleet', 'receipt', 'r.jpg', 'image/jpeg', 10, repeat('a', 64), $1) RETURNING id`, adm).Scan(&file); err != nil {
		t.Fatal(err)
	}
	fuel := func(off, odo int, liters float64) {
		t.Helper()
		if _, err := e.DB.Exec(`INSERT INTO fleet_logs (vehicle_id, kind, cost, odometer, liters, receipt_id, by_id, at) VALUES ($1, 'fuel', 50000, $2, $3, $4, $5, $6)`,
			car, odo, liters, file, adm, at(off, 11)); err != nil {
			t.Fatal(err)
		}
	}
	fuel(-20, 0, 40)    // بلا مشوار
	fuel(-15, 500, 50)  // 10 لتر/100 — بلا مشوار
	fuel(-12, 1000, 50) // 10 — بلا مشوار
	fuel(-9, 1500, 50)  // 10 — بلا مشوار
	fuel(-2, 1700, 40)  // 20 لتر/100 > 1.4×10 ← تنبيه؛ وبيه مشوار ذاك اليوم
	fuel(0, 1750, 5)    // اليوم: ما يتفحص «بلا مشوار» لحد ما يخلص اليوم

	titles := func() []string {
		rows, err := e.DB.Query(`SELECT title FROM notifications WHERE account_id = $1 ORDER BY title`, mon)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var s string
			rows.Scan(&s)
			out = append(out, s)
		}
		return out
	}
	count := func(l []string, sub string) int {
		n := 0
		for _, s := range l {
			if strings.Contains(s, sub) {
				n++
			}
		}
		return n
	}
	if _, err := svc.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := titles()
	if n := count(got, "80 كم بين المشوار"); n != 1 || count(got, "كم بين المشوار") != 1 {
		t.Errorf("TestFix_Accept_Monitor_Gap50: %v", got)
	}
	if n := count(got, "لتر/100 كم"); n != 1 || count(got, "20.0 لتر/100 كم") != 1 {
		t.Errorf("TestFix_Accept_Monitor_Fuel100: %v", got)
	}
	if n := count(got, "وماكو مشوار ذاك اليوم"); n != 4 {
		t.Errorf("TestFix_Accept_Monitor_FuelNoTrip (4 أيام بلا مشوار، اليوم وأمس-2 لا): %d %v", n, got)
	}
	svc.Sweep(context.Background())
	if again := titles(); len(again) != len(got) {
		t.Errorf("TestFix_Accept_Monitor_Once: %d ← %d", len(got), len(again))
	}
	var link string
	e.DB.QueryRow(`SELECT link FROM notifications WHERE account_id = $1 AND title LIKE '%لتر/100%'`, mon).Scan(&link)
	if link != "/admin/fleet?tab=logs" {
		t.Errorf("رابط التنبيه لصفحة المراقب: %q", link)
	}
}
