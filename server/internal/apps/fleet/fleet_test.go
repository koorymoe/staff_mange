package fleet_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http/httptest"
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

func TestFleet(t *testing.T) {
	now := time.Now()
	var svc *fleet.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		notifications.Mount(rt, notifications.NewService(e.DB))
		svc = fleet.New(e.DB, files.New(e.DB, t.TempDir()))
		svc.Now = func() time.Time { return now }
		fleet.Mount(rt, svc)
	})
	O, ctx := e.Owner, context.Background()
	today := clock.Day(now)
	day := func(off int) string { return clock.Format(today.AddDate(0, 0, off)) }

	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	grant := func(acc, roleID string) {
		e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": acc, "roleId": roleID, "scope": "global", "startDate": day(0), "reason": "اختبار السيارات"})
	}
	drv, drvTok := e.Staff("driver", "سوّاق")
	drv2, drv2Tok := e.Staff("driver2", "سوّاق ثاني")
	adm, admTok := e.Staff("fleetadm", "إداري الكميات")
	mon, monTok := e.Staff("mon", "المراقب")
	_, nobodyTok := e.Staff("nobody", "بلا صلاحية")
	use := role("fl_use", "fleet.use")
	grant(drv, use)
	grant(drv2, use)
	grant(adm, role("fl_adm", "fleet.manage", "fleet.monitor", "fleet.use"))
	grant(mon, role("fl_mon", "fleet.monitor"))

	// ── ٧ الصلاحيات: بلاها = 404 ──
	e.Expect(nobodyTok, 404, "GET", "/api/v1/fleet/available", nil, "TestRule_7_NoPermission404")
	e.Expect(drvTok, 404, "POST", "/api/v1/fleet/vehicles", map[string]any{"name": "x", "plate": "1"}, "TestRule_7_DriverNotManager")
	e.Expect(monTok, 404, "POST", "/api/v1/fleet/vehicles", map[string]any{"name": "x", "plate": "1"}, "TestRule_7_MonitorReadOnly")

	// ── ١ السيارات ──
	car := e.Must(admTok, 201, "POST", "/api/v1/fleet/vehicles", map[string]any{"name": "هايلوكس بيضة", "plate": "12345 بغداد", "fuel": "petrol", "odometer": 50000})["id"].(string)
	car2 := e.Must(admTok, 201, "POST", "/api/v1/fleet/vehicles", map[string]any{"name": "كيا بونگو", "plate": "777 أربيل"})["id"].(string)
	e.Expect(admTok, 400, "POST", "/api/v1/fleet/vehicles", map[string]any{"name": "مكررة", "plate": "12345بغداد"}, "TestRule_1_1_PlateOnce (بلا فراغ نفسها)")
	e.Expect(admTok, 400, "POST", "/api/v1/fleet/vehicles", map[string]any{"name": "عداد", "plate": "9", "odometer": 3000001}, "TestRule_3_1_OdometerCap")
	if _, err := e.DB.Exec(`DELETE FROM fleet_vehicles WHERE id = $1`, car2); err == nil {
		t.Error("TestRule_1_2_NoDelete")
	}

	// ── ١.٣ الورق ──
	e.Must(admTok, 201, "POST", "/api/v1/fleet/vehicles/"+car+"/documents", map[string]any{"kind": "insurance", "expiresOn": day(10)})
	e.Must(admTok, 201, "POST", "/api/v1/fleet/vehicles/"+car+"/documents", map[string]any{"kind": "registration", "expiresOn": day(-1)})
	e.Must(admTok, 201, "POST", "/api/v1/fleet/vehicles/"+car+"/documents", map[string]any{"kind": "inspection", "expiresOn": day(90)})
	alerts := func(id string) []any {
		for _, v := range e.Must(monTok, 200, "GET", "/api/v1/fleet/vehicles", nil)["list"].([]any) {
			if v := v.(map[string]any); v["id"] == id {
				return v["alerts"].([]any)
			}
		}
		return nil
	}
	if a := alerts(car); len(a) != 2 {
		t.Errorf("TestRule_1_3_DocAlerts (قرّب + منتهي، والبعيد لا): %v", a)
	}
	// ورقة جديدة من نفس النوع تغطي القديمة
	e.Must(admTok, 201, "POST", "/api/v1/fleet/vehicles/"+car+"/documents", map[string]any{"kind": "registration", "expiresOn": day(365)})
	if a := alerts(car); len(a) != 1 {
		t.Errorf("TestRule_1_3_LatestDocCounts: %v", a)
	}

	// ── ٢ المشوار ──
	start := func(tok string, want int, body map[string]any, why string) string {
		t.Helper()
		code, out := e.Call(tok, "POST", "/api/v1/me/trips", body)
		if code != want {
			t.Fatalf("%s: %d %v", why, code, out)
		}
		id, _ := out["id"].(string)
		return id
	}
	start(drvTok, 400, map[string]any{"vehicleId": car, "purpose": "توصيل عدّة", "destination": "المنصور", "startKm": 49000}, "TestRule_2_4_OdometerNotBack")
	start(drvTok, 400, map[string]any{"vehicleId": car, "purpose": "", "destination": "المنصور", "startKm": 50000}, "بلا غرض")
	t1 := start(drvTok, 201, map[string]any{"vehicleId": car, "purpose": "توصيل عدّة", "destination": "المنصور", "startKm": 50010, "driverId": drv2}, "مشوار")
	var driver string
	e.DB.QueryRow(`SELECT driver_id FROM fleet_missions WHERE id = $1`, t1).Scan(&driver)
	if driver != drv {
		t.Errorf("TestRule_2_3_SelfOnly (الموظف ما يبدي لغيره): %s", driver)
	}
	start(drv2Tok, 400, map[string]any{"vehicleId": car, "purpose": "زيارة", "destination": "الكرادة", "startKm": 50010}, "TestRule_2_3_OneOpenPerVehicle")
	start(drvTok, 400, map[string]any{"vehicleId": car2, "purpose": "زيارة", "destination": "الكرادة", "startKm": 0}, "TestRule_2_3_OneOpenPerDriver")
	e.Expect(drv2Tok, 404, "POST", "/api/v1/me/trips/"+t1+"/end", map[string]any{"endKm": 50050}, "ينهي مشوار غيره")
	e.Expect(drvTok, 400, "POST", "/api/v1/me/trips/"+t1+"/end", map[string]any{"endKm": 50000}, "TestRule_2_5_EndNotBelowStart")
	e.Expect(drvTok, 400, "POST", "/api/v1/me/trips/"+t1+"/end", map[string]any{"endKm": 52011}, "TestRule_2_5_Max2000")
	e.Must(drvTok, 200, "POST", "/api/v1/me/trips/"+t1+"/end", map[string]any{"endKm": 50120})
	var odo int
	e.DB.QueryRow(`SELECT odometer FROM fleet_vehicles WHERE id = $1`, car).Scan(&odo)
	if odo != 50120 {
		t.Errorf("TestRule_1_1_OdometerFromTrip: %d", odo)
	}
	if l := e.Must(drvTok, 200, "GET", "/api/v1/me/trips", nil)["list"].([]any); len(l) != 1 || l[0].(map[string]any)["distance"].(float64) != 110 {
		t.Errorf("مشاويري: %v", l)
	}
	e.Expect(drvTok, 400, "POST", "/api/v1/me/trips/"+t1+"/end", map[string]any{"endKm": 50200}, "منتهي")

	// ── ٣ السجل ──
	jpeg := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte{7}, 100)...)
	fuelOdo := ""
	fuel := func(tok string, cost int, withReceipt bool, want int) string {
		t.Helper()
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		if fuelOdo != "" {
			mw.WriteField("odometer", fuelOdo)
		}
		for k, v := range map[string]string{"vehicleId": car, "cost": fmt.Sprint(cost), "liters": "40", "station": "محطة الدورة"} {
			mw.WriteField(k, v)
		}
		if withReceipt {
			fw, _ := mw.CreateFormFile("receipt", "r.jpg")
			fw.Write(jpeg)
		}
		mw.Close()
		req := httptest.NewRequest("POST", "/api/v1/me/fuel", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		e.Srv.ServeHTTP(w, req)
		var m map[string]any
		json.Unmarshal(w.Body.Bytes(), &m)
		if w.Code != want {
			t.Fatalf("وقود: %d (المتوقع %d) %v", w.Code, want, m)
		}
		id, _ := m["id"].(string)
		return id
	}
	fuel(drvTok, 40000, false, 400) // TestRule_3_2_ReceiptRequired
	fuel(drvTok, 0, true, 400)      // مراجعة 12-04: تعبئة بلا مبلغ
	for i := 0; i < 5; i++ {
		fuel(drvTok, 40000, true, 201)
	}
	big := fuel(drvTok, 60000, true, 201) // 60,000 > 40,000 × 1.4
	var anomaly bool
	e.DB.QueryRow(`SELECT anomaly FROM fleet_logs WHERE id = $1`, big).Scan(&anomaly)
	var n int
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND title LIKE 'تعبئة وقود%'`, mon).Scan(&n)
	if !anomaly || n != 1 {
		t.Errorf("TestRule_3_3_FuelAnomaly: %v %d", anomaly, n)
	}
	e.Expect(drv2Tok, 404, "GET", "/api/v1/me/fuel/"+big+"/receipt", nil, "وصل غيره")
	e.Expect(drvTok, 200, "GET", "/api/v1/me/fuel/"+big+"/receipt", nil, "وصله")
	e.Expect(monTok, 200, "GET", "/api/v1/fleet/logs/"+big+"/receipt", nil, "المراقب يشوف الوصل")
	// مراجعة 12-04 (ثانية): عداد وصل الموظف دليل بس — ما يحرّك عداد السيارة (چان يدفعه لگدام ويقفلها على غيره)
	var before, after int
	e.DB.QueryRow(`SELECT odometer FROM fleet_vehicles WHERE id = $1`, car).Scan(&before)
	fuelOdo = fmt.Sprint(before + 1500)
	fuel(drvTok, 40000, true, 201)
	fuelOdo = ""
	e.DB.QueryRow(`SELECT odometer FROM fleet_vehicles WHERE id = $1`, car).Scan(&after)
	if after != before {
		t.Errorf("TestRule_1_1_FuelReceiptDoesNotMoveOdometer: %d → %d", before, after)
	}
	e.Expect(admTok, 400, "POST", "/api/v1/fleet/logs", map[string]any{"vehicleId": car, "kind": "fuel", "cost": 1}, "الوقود من مشاويري بوصل")
	e.Expect(admTok, 400, "POST", "/api/v1/fleet/logs", map[string]any{"vehicleId": car, "kind": "oil", "cost": 25000}, "TestRule_4_1_NextDueRequired")
	e.Expect(admTok, 400, "POST", "/api/v1/fleet/logs", map[string]any{"vehicleId": car, "kind": "oil", "cost": 25000, "nextKm": 50000}, "الكم الجاي ورا العداد")
	oil := e.Must(admTok, 201, "POST", "/api/v1/fleet/logs", map[string]any{"vehicleId": car, "kind": "oil", "cost": 25000, "odometer": 50120, "nextKm": 51000})["id"].(string)
	if a := alerts(car); len(a) != 2 { // الورق القريب + الزيت قرّب (51000 − 50120 < 2000)
		t.Errorf("TestRule_4_1_SoonByKm: %v", a)
	}
	e.Expect(admTok, 400, "POST", "/api/v1/fleet/logs/"+oil+"/void", map[string]any{}, "إلغاء بلا سبب")
	e.Must(admTok, 200, "POST", "/api/v1/fleet/logs/"+oil+"/void", map[string]any{"reason": "الكم غلط"})
	if _, err := e.DB.Exec(`UPDATE fleet_logs SET cost = 1 WHERE id = $1`, big); err == nil {
		t.Error("TestRule_3_LogImmutable")
	}
	// صيانة فايتة (بالتاريخ) ← الموظف ما يبدي، والمسؤول بسبب
	tx, _ := e.DB.Begin()
	tx.Exec(`INSERT INTO fleet_logs (vehicle_id, kind, cost, next_on, by_id, at) VALUES ($1, 'maintenance', 100000, $2, $3, now() - interval '200 days')`, car, today.AddDate(0, 0, -3), adm)
	tx.Commit()
	start(drvTok, 400, map[string]any{"vehicleId": car, "purpose": "توصيل", "destination": "الكرادة", "startKm": 50120}, "TestRule_4_4_OverdueBlocksDriver")
	e.Expect(admTok, 400, "POST", "/api/v1/fleet/trips", map[string]any{"vehicleId": car, "driverId": drv, "purpose": "توصيل", "destination": "الكرادة", "startKm": 50120}, "المسؤول بلا سبب")
	t2 := e.Must(admTok, 201, "POST", "/api/v1/fleet/trips", map[string]any{"vehicleId": car, "driverId": drv, "purpose": "توصيل", "destination": "الكرادة", "startKm": 50120, "override": "شغل مستعجل والكراج باچر"})["id"].(string)
	e.Must(admTok, 200, "POST", "/api/v1/fleet/trips/"+t2+"/end", map[string]any{"endKm": 50130})
	e.Expect(admTok, 400, "POST", "/api/v1/fleet/vehicles/"+car+"/deactivate", map[string]any{}, "إيقاف بلا سبب")

	// ── ٥.١ التقييم اليومي ──
	e.Expect(admTok, 400, "PUT", "/api/v1/fleet/ratings/"+car, map[string]any{"scores": map[string]int{"tires": 5}}, "البند من 0 لـ4")
	e.Expect(admTok, 400, "PUT", "/api/v1/fleet/ratings/"+car, map[string]any{"scores": map[string]int{"wings": 3}}, "بند مو معروف")
	e.Must(admTok, 200, "PUT", "/api/v1/fleet/ratings/"+car, map[string]any{"scores": map[string]int{"technical": 4, "tires": 2}})
	// (25×4 + 10×2) ÷ (35×4) = 85.7 — الفارغ ما ينحسب
	rs := e.Must(monTok, 200, "GET", "/api/v1/fleet/ratings", nil)["list"].([]any)
	if len(rs) != 2 || rs[1].(map[string]any)["score"].(float64) != 85.7 || rs[0].(map[string]any)["score"] != nil {
		t.Errorf("TestRule_5_1_WeightedSkipEmpty: %v", rs)
	}
	e.Must(admTok, 200, "PUT", "/api/v1/fleet/ratings/"+car, map[string]any{"scores": map[string]int{"technical": 3}})
	e.DB.QueryRow(`SELECT count(*) FROM fleet_ratings`).Scan(&n)
	if n != 1 {
		t.Errorf("TestRule_5_1_OnePerDay (التعديل بنفس اليوم): %d", n)
	}
	if v := fleet.Score(map[string]int{}); v != nil {
		t.Error("ماكو بنود = ماكو رقم")
	}

	// ── الفاحص: التنبيهات مرة وحدة، وغير المقيّم من الساعة 2 ──
	now = time.Date(now.In(clock.Baghdad).Year(), now.In(clock.Baghdad).Month(), now.In(clock.Baghdad).Day(), 15, 0, 0, 0, clock.Baghdad)
	today = clock.Day(now)
	r1, err := svc.Sweep(ctx)
	if err != nil || r1.Alerts == 0 || r1.Unrated != 1 {
		t.Errorf("TestRule_5_7_SweepUnrated: %v %v", r1, err)
	}
	svc.Sweep(ctx)
	var alertsN, unratedN int
	e.DB.QueryRow(`SELECT count(*) FILTER (WHERE title LIKE 'هايلوكس%'), count(*) FILTER (WHERE title LIKE '%ما انقيّمت%') FROM notifications WHERE account_id = $1`, adm).Scan(&alertsN, &unratedN)
	if alertsN != r1.Alerts || unratedN != 1 {
		t.Errorf("TestRule_SweepOnce: %d/%d %d", alertsN, r1.Alerts, unratedN)
	}
	e.Must(admTok, 200, "POST", "/api/v1/fleet/vehicles/"+car2+"/deactivate", map[string]any{"reason": "انباعت"})
	if l := e.Must(drvTok, 200, "GET", "/api/v1/fleet/available", nil)["list"].([]any); len(l) != 1 {
		t.Errorf("المتوقفة ما تطلع: %v", l)
	}
	// ── مراجعة 12-04 ──
	e.DB.QueryRow(`SELECT odometer FROM fleet_vehicles WHERE id = $1`, car).Scan(&odo)
	// ١) غلطة رقم بالعداد ما تقفل السيارة
	e.Expect(admTok, 400, "POST", "/api/v1/fleet/logs", map[string]any{"vehicleId": car, "kind": "cleaning", "cost": 5000, "odometer": odo * 10}, "TestRule_2_4_LogOdometerWindow (فوگ +2000)")
	e.Expect(admTok, 400, "POST", "/api/v1/fleet/logs", map[string]any{"vehicleId": car, "kind": "cleaning", "cost": 5000, "odometer": odo - 1}, "TestRule_2_4_LogOdometerWindow (ورا العداد)")
	e.Expect(admTok, 400, "POST", "/api/v1/fleet/trips", map[string]any{"vehicleId": car, "driverId": drv2, "purpose": "توصيل", "destination": "الكرادة", "startKm": odo + 2001, "override": "شغل مستعجل"}, "TestRule_2_4_StartCap")
	// ٢) الكم الجاي بعد عداد السجل نفسه
	e.Expect(admTok, 400, "POST", "/api/v1/fleet/logs", map[string]any{"vehicleId": car, "kind": "oil", "cost": 1, "odometer": odo + 500, "nextKm": odo + 400}, "TestRule_4_1_NextAfterOwnOdometer")
	// المسؤول يلغي مشوار غلط ويصحح العداد بسبب
	t3 := e.Must(admTok, 201, "POST", "/api/v1/fleet/trips", map[string]any{"vehicleId": car, "driverId": drv2, "purpose": "غلط", "destination": "ماكو", "startKm": odo + 1500, "override": "تجربة"})["id"].(string)
	e.Expect(admTok, 400, "POST", "/api/v1/fleet/vehicles/"+car+"/odometer", map[string]any{"odometer": 1, "reason": "تصحيح"}, "التصحيح والسيارة بمشوار")
	e.Must(admTok, 200, "POST", "/api/v1/fleet/trips/"+t3+"/cancel", map[string]any{"reason": "انفتح غلط"})
	e.Expect(drv2Tok, 400, "POST", "/api/v1/me/trips/"+t3+"/end", map[string]any{"endKm": odo + 1600}, "الملغي ما ينتهي")
	e.Expect(admTok, 400, "POST", "/api/v1/fleet/vehicles/"+car+"/odometer", map[string]any{"odometer": 49000}, "تصحيح بلا سبب")
	e.Must(admTok, 200, "POST", "/api/v1/fleet/vehicles/"+car+"/odometer", map[string]any{"odometer": 50125, "reason": "العداد انكتب غلط"})
	e.DB.QueryRow(`SELECT odometer FROM fleet_vehicles WHERE id = $1`, car).Scan(&odo)
	if odo != 50125 {
		t.Errorf("TestRule_1_1_OdometerCorrection: %d", odo)
	}
	// ٣) «غيرها» كل اسم بروحه، والحالية الأبعد انتهاءً
	e.Must(admTok, 201, "POST", "/api/v1/fleet/vehicles/"+car+"/documents", map[string]any{"kind": "other", "label": "تصريح دخول", "expiresOn": day(5)})
	e.Must(admTok, 201, "POST", "/api/v1/fleet/vehicles/"+car+"/documents", map[string]any{"kind": "other", "label": "كارت الغاز", "expiresOn": day(300)})
	e.Must(admTok, 201, "POST", "/api/v1/fleet/vehicles/"+car+"/documents", map[string]any{"kind": "registration", "expiresOn": day(-30)}) // قديمة انكتبت بعدين
	found := map[string]bool{}
	for _, a := range alerts(car) {
		found[a.(map[string]any)["what"].(string)] = true
	}
	if !found["تصريح دخول تنتهي بعد 5 يوم"] || len(found) != 3 {
		t.Errorf("TestRule_1_3_OtherDocsSeparate (والسنوية القديمة ما تغطي الجديدة): %v", found)
	}
	// ٤) «قرّب» ثم «انتهت» — الاثنين يوصلون
	svc.Sweep(ctx)
	now = now.AddDate(0, 0, 6)
	svc.Sweep(ctx)
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND title LIKE '%تصريح دخول%'`, adm).Scan(&n)
	if n != 2 {
		t.Errorf("TestRule_1_3_ExpiredAfterSoon: %d", n)
	}
	// ٧) مشوار مفتوح أكثر من 24 ساعة
	t4 := e.Must(admTok, 201, "POST", "/api/v1/fleet/trips", map[string]any{"vehicleId": car, "driverId": drv2, "purpose": "طلعة طويلة", "destination": "البصرة", "startKm": odo, "override": "شغل البصرة"})["id"].(string)
	e.DB.Exec(`ALTER TABLE fleet_missions DISABLE TRIGGER fleet_missions_guard`)
	e.DB.Exec(`UPDATE fleet_missions SET started_at = $2 WHERE id = $1`, t4, now.Add(-25*time.Hour))
	e.DB.Exec(`ALTER TABLE fleet_missions ENABLE TRIGGER fleet_missions_guard`)
	svc.Sweep(ctx)
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND title LIKE '%أكثر من 24 ساعة'`, adm).Scan(&n)
	if n != 1 {
		t.Errorf("TestRule_2_5_Open24hAlert: %d", n)
	}
	// الموظف يشوف «مشغولة» مو اسم السوّاق
	for _, v := range e.Must(drvTok, 200, "GET", "/api/v1/fleet/available", nil)["list"].([]any) {
		if v := v.(map[string]any); v["id"] == car && v["onTrip"] != "مشغولة" {
			t.Errorf("TestRule_NoDriverNameToStaff: %v", v["onTrip"])
		}
	}

	var audits int
	e.DB.QueryRow(`SELECT count(*) FROM audit_log WHERE action LIKE 'fleet.%'`).Scan(&audits)
	if audits < 15 {
		t.Errorf("كل تغيير ينسجل: %d", audits)
	}
}

// مراجعة الهجوم L16/L49: الرقم الكبير 400 مو 500، والخطأ يسمي الحقل الغلط (چان يلوم الاسم والرقم والعداد).
func TestFix_L16_L49_VehicleFields(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) { fleet.Mount(rt, fleet.New(e.DB, files.New(e.DB, t.TempDir()))) })
	O := e.Owner
	for _, c := range []struct {
		body map[string]any
		want string
	}{
		{map[string]any{"name": "سيارة صح", "plate": "77777 بصرة", "fuel": "بنزين", "odometer": 5000}, "الوقود"},
		{map[string]any{"name": "سيارة صح", "plate": "77777 بصرة", "year": 1900}, "سنة"},
		{map[string]any{"name": "سيارة صح", "plate": "77777 بصرة", "year": 2147483648}, "سنة"},
		{map[string]any{"name": "سيارة صح", "plate": "77777 بصرة", "odometer": 2147483648}, "العداد"},
		{map[string]any{"name": "سيارة صح", "plate": "77777 بصرة", "model": strings.Repeat("م", 81)}, "الموديل"},
	} {
		code, out := e.Call(O, "POST", "/api/v1/fleet/vehicles", c.body)
		if msg, _ := out["error"].(string); code != 400 || !strings.Contains(msg, c.want) {
			t.Errorf("TestFix_L49 %v: %d %q (لازم يذكر %s)", c.body, code, msg, c.want)
		}
	}
	id := e.Must(O, 201, "POST", "/api/v1/fleet/vehicles", map[string]any{"name": "سيارة صح", "plate": "77777 بصرة", "fuel": "petrol", "year": 2020})["id"].(string)
	if code, out := e.Call(O, "PUT", "/api/v1/fleet/vehicles/"+id, map[string]any{"name": "سيارة صح", "year": 2147483648}); code != 400 || !strings.Contains(out["error"].(string), "سنة") {
		t.Errorf("TestFix_L16_EditYear: %d %v", code, out)
	}
}
