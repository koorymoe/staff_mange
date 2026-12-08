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

// قبول النظام (assets) — FLEET.md ١.٤ السوّاق المخوّل + ٨ «سوّاق إجازته منتهية».
func TestFix_Accept_AuthorizedDrivers(t *testing.T) {
	now := time.Now()
	var svc *fleet.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		notifications.Mount(rt, notifications.NewService(e.DB))
		svc = fleet.New(e.DB, files.New(e.DB, t.TempDir()))
		svc.Now = func() time.Time { return now }
		fleet.Mount(rt, svc)
	})
	O := e.Owner
	day := func(off int) string { return clock.Format(clock.Day(now).AddDate(0, 0, off)) }
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	grant := func(acc, roleID string) {
		e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": acc, "roleId": roleID, "scope": "global", "startDate": day(0), "reason": "اختبار"})
	}
	adm, admTok := e.Staff("fleetadm", "إداري الكميات")
	mon, monTok := e.Staff("mon", "المراقب")
	d1, d1Tok := e.Staff("drv1", "حيدر السوّاق")
	d2, d2Tok := e.Staff("drv2", "مصطفى السوّاق")
	grant(adm, role("fl_adm", "fleet.manage", "fleet.monitor", "fleet.use"))
	grant(mon, role("fl_mon", "fleet.monitor"))
	use := role("fl_use", "fleet.use")
	grant(d1, use)
	grant(d2, use)
	car := e.Must(admTok, 201, "POST", "/api/v1/fleet/vehicles", map[string]any{"name": "هايلوكس", "plate": "111 بغداد", "odometer": 1000})["id"].(string)
	car2 := e.Must(admTok, 201, "POST", "/api/v1/fleet/vehicles", map[string]any{"name": "بيكب", "plate": "222 بغداد", "odometer": 500})["id"].(string)

	// الصلاحيات: المراقب يقرا بس، والسوّاق ما يشوف
	e.Expect(monTok, 404, "POST", "/api/v1/fleet/authorized", map[string]any{"accountId": d1}, "المراقب ما يخوّل")
	e.Expect(d1Tok, 404, "GET", "/api/v1/fleet/authorized", nil, "السوّاق ما يشوف القائمة")
	// الفحص
	e.Expect(admTok, 400, "POST", "/api/v1/fleet/authorized", map[string]any{"accountId": d1, "licenseNo": "12", "licenseExpiry": day(100), "allVehicles": true}, "رقم قصير")
	e.Expect(admTok, 400, "POST", "/api/v1/fleet/authorized", map[string]any{"accountId": d1, "licenseNo": "BG-5544", "licenseExpiry": day(100)}, "بلا سيارات")
	e.Expect(admTok, 400, "POST", "/api/v1/fleet/authorized", map[string]any{"accountId": d1, "licenseNo": "BG-5544", "licenseExpiry": day(100), "allVehicles": true, "pledgeOn": day(3)}, "تعهد بالمستقبل")
	e.Must(admTok, 201, "POST", "/api/v1/fleet/authorized", map[string]any{"accountId": d1, "licenseNo": "BG-5544", "licenseExpiry": day(100), "pledgeOn": day(-10), "vehicleIds": []string{car}})
	e.Must(admTok, 201, "POST", "/api/v1/fleet/authorized", map[string]any{"accountId": d2, "licenseNo": "BG-7788", "licenseExpiry": day(-2), "allVehicles": true})

	l := e.Must(monTok, 200, "GET", "/api/v1/fleet/authorized", nil)["list"].([]any)
	if len(l) != 2 || l[0].(map[string]any)["status"] != "expired" || l[1].(map[string]any)["status"] != "ok" || l[1].(map[string]any)["vehicles"].([]any)[0] != "هايلوكس" {
		t.Fatalf("TestFix_Accept_1_4_List: %v", l)
	}
	if _, err := e.DB.Exec(`UPDATE fleet_drivers SET license_expiry = now()`); err == nil {
		t.Error("التخويل ما يتعدل")
	}

	titles := func() []string {
		rows, _ := e.DB.Query(`SELECT title FROM notifications WHERE account_id = $1`, mon)
		defer rows.Close()
		var out []string
		for rows.Next() {
			var s string
			rows.Scan(&s)
			out = append(out, s)
		}
		return out
	}
	has := func(sub string) int {
		n := 0
		for _, s := range titles() {
			if strings.Contains(s, sub) {
				n++
			}
		}
		return n
	}
	// مشوار بسيارة مسموحة = بلا تنبيه، وبسيارة مو مسموحة أو إجازة منتهية = تنبيه (وما يمنع)
	t1 := e.Must(d1Tok, 201, "POST", "/api/v1/me/trips", map[string]any{"vehicleId": car, "purpose": "تنصيب كاميرات", "destination": "الكرادة", "startKm": 1000})["id"].(string)
	if n := has("حيدر"); n != 0 {
		t.Errorf("مسموحله: %v", titles())
	}
	e.Must(d1Tok, 200, "POST", "/api/v1/me/trips/"+t1+"/end", map[string]any{"endKm": 1010})
	e.Must(d1Tok, 201, "POST", "/api/v1/me/trips", map[string]any{"vehicleId": car2, "purpose": "تنصيب كاميرات", "destination": "الكرادة", "startKm": 500})
	if n := has("مو من السيارات المسموحة"); n != 1 {
		t.Errorf("TestFix_Accept_1_4_VehicleNotAllowed: %v", titles())
	}
	e.Must(d2Tok, 201, "POST", "/api/v1/me/trips", map[string]any{"vehicleId": car, "purpose": "تنصيب كاميرات", "destination": "الكرادة", "startKm": 1010})
	if n := has("إجازة السياقة مالته منتهية"); n != 1 {
		t.Errorf("TestFix_Accept_1_4_ExpiredLicenseTrip: %v", titles())
	}
	// الفاحص: سوّاق إجازته منتهية — مرة وحدة
	svc.Sweep(context.Background())
	svc.Sweep(context.Background())
	if n := has("إجازة سياقة مصطفى السوّاق منتهية"); n != 1 {
		t.Errorf("TestFix_Accept_8_ExpiredLicenseSweep: %v", titles())
	}
	// سحب التخويل بسبب — نسخة جديدة
	e.Expect(admTok, 400, "POST", "/api/v1/fleet/authorized", map[string]any{"accountId": d1, "licenseNo": "BG-5544", "licenseExpiry": day(100), "active": false}, "السحب بسبب")
	e.Must(admTok, 201, "POST", "/api/v1/fleet/authorized", map[string]any{"accountId": d1, "licenseNo": "BG-5544", "licenseExpiry": day(100), "active": false, "reason": "حادث بسبب سرعة"})
	for _, x := range e.Must(monTok, 200, "GET", "/api/v1/fleet/authorized", nil)["list"].([]any) {
		if x := x.(map[string]any); x["accountId"] == d1 && x["status"] != "revoked" {
			t.Errorf("المسحوب: %v", x)
		}
	}
}
