package fleet_test

import (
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

// FLEET.md ٤.٢ القطع، ٤.٥ اقتراح الاستبدال، ٥.٣–٥.٤ الغسل (ت٥٦).
func TestFleetPartsWash(t *testing.T) {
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
	w1, w1Tok := e.Staff("washer1", "غسّال")
	w2, w2Tok := e.Staff("washer2", "غسّال ثاني")
	_, drvTok := e.Staff("driver", "سوّاق")
	grant(adm, role("fl_adm", "fleet.manage", "fleet.monitor", "fleet.use"))
	wash := role("fl_wash", "fleet.wash")
	grant(w1, wash)
	grant(w2, wash)
	car := func(name, plate string, odo int) string {
		return e.Must(admTok, 201, "POST", "/api/v1/fleet/vehicles", map[string]any{"name": name, "plate": plate, "odometer": odo})["id"].(string)
	}
	a, b, c := car("سيارة أ", "A-1", 10000), car("سيارة ب", "B-1", 10000), car("سيارة ج", "C-1", 10000)

	alerts := func(id string) []string {
		var out []string
		for _, x := range e.Must(admTok, 200, "GET", "/api/v1/fleet/vehicles", nil)["list"].([]any) {
			if v := x.(map[string]any); v["id"] == id {
				for _, al := range v["alerts"].([]any) {
					out = append(out, al.(map[string]any)["what"].(string))
				}
			}
		}
		return out
	}
	// ── ٤.٢ القطع ──
	part := func(want int, body map[string]any, why string) string {
		t.Helper()
		code, out := e.Call(admTok, "POST", "/api/v1/fleet/parts", body)
		if code != want {
			t.Fatalf("%s: %d (المتوقع %d) %v", why, code, want, out)
		}
		id, _ := out["id"].(string)
		return id
	}
	part(400, map[string]any{"vehicleId": a, "name": "تاير", "installedOn": day(0), "installedKm": 9000}, "TestRule_4_2_LifeRequired")
	part(400, map[string]any{"vehicleId": a, "name": "تاير", "installedOn": day(0), "installedKm": 12000, "lifeKm": 40000}, "عداد التركيب أكثر من السيارة")
	e.Expect(drvTok, 404, "POST", "/api/v1/fleet/parts", map[string]any{"vehicleId": a}, "الموظف يضيف قطعة")
	old := part(201, map[string]any{"vehicleId": a, "name": "تاير أمامي", "installedOn": day(-300), "installedKm": 0, "lifeKm": 11000}, "تاير قرّب (عمره 11000 والعداد 10000)")
	part(201, map[string]any{"vehicleId": a, "name": "بطارية", "installedOn": day(-400), "installedKm": 0, "lifeMonths": 12}, "بطارية خلص عمرها")
	al := strings.Join(alerts(a), " | ")
	if !strings.Contains(al, "تاير أمامي قرّب") || !strings.Contains(al, "بطارية خلص عمرها") {
		t.Errorf("TestRule_4_2_PartAlerts: %s", al)
	}
	// التبديل: القديمة تصير تاريخ، والجديدة تبدي عمر جديد
	part(201, map[string]any{"vehicleId": a, "name": "تاير أمامي", "installedOn": day(0), "installedKm": 10000, "lifeKm": 40000, "cost": 90000, "replaces": old}, "تبديل")
	part(400, map[string]any{"vehicleId": a, "name": "تاير أمامي", "installedOn": day(0), "installedKm": 10000, "lifeKm": 40000, "replaces": old}, "TestRule_4_2_ReplaceOnce")
	if al := strings.Join(alerts(a), " | "); strings.Contains(al, "تاير") {
		t.Errorf("TestRule_4_2_ReplacedNoAlert: %s", al)
	}
	if cur := e.Must(admTok, 200, "GET", "/api/v1/fleet/parts?vehicle="+a, nil)["list"].([]any); len(cur) != 2 {
		t.Errorf("القطع الحالية: %d", len(cur))
	}
	if _, err := e.DB.Exec(`UPDATE fleet_parts SET cost = 1 WHERE id = $1`, old); err == nil {
		t.Error("TestRule_4_2_PartFinal: القطعة المبدّلة تتعدل")
	}

	// ── ٤.٥ اقتراح الاستبدال: ضعف وسيط الأسطول (3 سيارات فما فوگ) ──
	e.DB.Exec(`INSERT INTO fleet_logs (vehicle_id, kind, cost, next_km, by_id) VALUES ($1, 'maintenance', 100000, 20000, $4), ($2, 'maintenance', 120000, 20000, $4), ($3, 'maintenance', 500000, 20000, $4)`, a, b, c, adm)
	sugg := map[string]any{}
	for _, x := range e.Must(admTok, 200, "GET", "/api/v1/fleet/vehicles", nil)["list"].([]any) {
		v := x.(map[string]any)
		sugg[v["id"].(string)] = v["replaceSuggestion"]
	}
	if sugg[c] == nil || sugg[a] != nil || sugg[b] != nil {
		t.Errorf("TestRule_4_5_ReplaceSuggestion: %v", sugg)
	}

	// مراجعة الليل: الكلف (اقتراح الاستبدال) ما تطلع للموظف
	u1, useTok := e.Staff("user1", "موظف")
	grant(u1, role("fl_use", "fleet.use"))
	for _, x := range e.Must(useTok, 200, "GET", "/api/v1/fleet/available", nil)["list"].([]any) {
		if v := x.(map[string]any); v["replaceSuggestion"] != nil {
			t.Errorf("TestRule_7_CostsManagerOnly: %v", v["replaceSuggestion"])
		}
	}

	// ── ٥.٤ الغسل: مرة باليوم، والتراجع بنفس اليوم وبس مالته ──
	e.Expect(drvTok, 404, "POST", "/api/v1/fleet/wash/"+a, nil, "TestRule_7_WashOnly")
	e.Must(w1Tok, 200, "POST", "/api/v1/fleet/wash/"+a, nil)
	e.Expect(w2Tok, 400, "POST", "/api/v1/fleet/wash/"+a, nil, "TestRule_5_4_OncePerDay")
	e.Expect(w2Tok, 404, "POST", "/api/v1/fleet/wash/"+a+"/undo", nil, "TestRule_5_4_UndoOwnOnly")
	e.Must(w1Tok, 200, "POST", "/api/v1/fleet/wash/"+a+"/undo", nil)
	e.Must(w2Tok, 200, "POST", "/api/v1/fleet/wash/"+a, nil)
	now = now.Add(24 * time.Hour)
	e.Expect(w2Tok, 404, "POST", "/api/v1/fleet/wash/"+a+"/undo", nil, "TestRule_5_4_UndoSameDay")
	e.Must(w1Tok, 200, "POST", "/api/v1/fleet/wash/"+a, nil) // يوم جديد
	rows := e.Must(w1Tok, 200, "GET", "/api/v1/fleet/wash", nil)["list"].([]any)
	for _, x := range rows {
		if v := x.(map[string]any); v["vehicleId"] == a && (v["washed"] != true || v["mine"] != true) {
			t.Errorf("قائمة الغسل اليوم: %v", v)
		}
	}
}
