package fleet_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"testing"
	"time"

	"alamani/internal/apps/files"
	"alamani/internal/apps/fleet"
	"alamani/internal/apps/notifications"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// FLEET.md المرحلة ب: ٢.١–٢.٢ الحجز، ٢.٦ ربط المشوار، ٢.٧ تقييم المشوار، ٤.٣ الأعطال والحوادث.
func TestFleetPhaseB(t *testing.T) {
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
	at := func(h int) string { return now.Add(time.Duration(h) * time.Hour).Format(time.RFC3339) }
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
	use := role("fl_use", "fleet.use")
	grant(drv, use)
	grant(drv2, use)
	grant(adm, role("fl_adm", "fleet.manage", "fleet.monitor", "fleet.use"))
	grant(mon, role("fl_mon", "fleet.monitor"))
	mgrOnly, _ := e.Staff("fleetmgronly", "يحمل الإدارة بلا المراقبة")
	grant(mgrOnly, role("fl_mgr_only", "fleet.manage"))
	car := e.Must(admTok, 201, "POST", "/api/v1/fleet/vehicles", map[string]any{"name": "هايلوكس", "plate": "111 بغداد", "odometer": 1000})["id"].(string)
	car2 := e.Must(admTok, 201, "POST", "/api/v1/fleet/vehicles", map[string]any{"name": "بونگو", "plate": "222 بغداد", "odometer": 500})["id"].(string)

	// ── ٢.١ الحجز: ما يتداخل، يوافق أو يرفض بسبب ──
	rsv := func(tok string, want int, v string, from, to int, why string) string {
		t.Helper()
		code, out := e.Call(tok, "POST", "/api/v1/me/fleet/reservations", map[string]any{"vehicleId": v, "purpose": "زيارة زبون", "from": at(from), "to": at(to)})
		if code != want {
			t.Fatalf("%s: %d (المتوقع %d) %v", why, code, want, out)
		}
		id, _ := out["id"].(string)
		return id
	}
	rsv(drvTok, 400, car, 5, 3, "النهاية قبل البداية")
	rsv(drvTok, 400, car, -5, 2, "وقت فات")
	rsv(drvTok, 400, car, 1, 400, "أطول من أسبوعين")
	r1 := rsv(drvTok, 201, car, 1, 5, "حجز صحيح")
	var adm0, mgr0 int
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND category = 'fleet'`, adm).Scan(&adm0)
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND category = 'fleet'`, mgrOnly).Scan(&mgr0)
	if adm0 == 0 || mgr0 != 0 {
		t.Errorf("TestRule_7_AlertsToPageHolders: الإداري %d، اللي ما يفتح الصفحة %d", adm0, mgr0)
	}
	rsv(drv2Tok, 400, car, 3, 8, "TestRule_2_1_NoOverlapPending: يتداخل ويا معلّق")
	r2 := rsv(drv2Tok, 201, car2, 3, 8, "سيارة ثانية بنفس الوقت")
	e.Expect(drvTok, 404, "POST", "/api/v1/fleet/reservations/"+r1+"/decide", map[string]any{"approve": true}, "TestRule_7_DriverNotManager: يوافق لنفسه")
	e.Expect(admTok, 400, "POST", "/api/v1/fleet/reservations/"+r2+"/decide", map[string]any{"approve": false}, "رفض بلا سبب")
	e.Must(admTok, 200, "POST", "/api/v1/fleet/reservations/"+r1+"/decide", map[string]any{"approve": true})
	e.Must(admTok, 200, "POST", "/api/v1/fleet/reservations/"+r2+"/decide", map[string]any{"approve": false, "reason": "السيارة للمشروع"})
	e.Expect(admTok, 404, "POST", "/api/v1/fleet/reservations/"+r2+"/decide", map[string]any{"approve": true}, "TestRule_2_1_DecidedFinal")
	rsv(drv2Tok, 201, car2, 3, 8, "TestRule_2_1_RejectedFreesSlot: المرفوض ما يحجز الوقت")
	rsv(drv2Tok, 400, car, 4, 6, "TestRule_2_1_NoOverlapApproved: يتداخل ويا موافق")
	// ٢.٢ كل واحد حجوزاته
	if mine := e.Must(drv2Tok, 200, "GET", "/api/v1/me/fleet/reservations", nil)["list"].([]any); len(mine) != 2 {
		t.Errorf("TestRule_2_2_OwnOnly: %d", len(mine))
	}
	if all := e.Must(monTok, 200, "GET", "/api/v1/fleet/reservations", nil)["list"].([]any); len(all) != 3 {
		t.Errorf("المراقب يشوف الكل: %d", len(all))
	}
	e.Expect(drv2Tok, 404, "POST", "/api/v1/me/fleet/reservations/"+r1+"/cancel", map[string]any{"reason": "مو حجزي"}, "يلغي حجز غيره")
	// مراجعة الليل: الإلغاء قبل البداية بس — حتى للمسؤول
	later := now
	now = now.Add(2 * time.Hour) // بعد بداية r1
	e.Expect(admTok, 400, "POST", "/api/v1/fleet/reservations/"+r1+"/cancel", map[string]any{"reason": "تغيّر الشغل"}, "TestRule_2_1_CancelBeforeStartOnly")
	now = later

	// ── ٢.٦ المشوار ينربط بالحجز الموافق تلقائياً، وبلاه يمشي ──
	now = now.Add(30 * time.Minute) // قبل بداية الحجز بنص ساعة
	trip := e.Must(drvTok, 201, "POST", "/api/v1/me/trips", map[string]any{"vehicleId": car, "purpose": "زيارة زبون", "destination": "الكرخ", "startKm": 1000})["id"].(string)
	free := e.Must(admTok, 201, "POST", "/api/v1/me/trips", map[string]any{"vehicleId": car2, "purpose": "مشوار سريع", "destination": "السوق", "startKm": 500})["id"].(string)
	trips := map[string]map[string]any{}
	for _, x := range e.Must(monTok, 200, "GET", "/api/v1/fleet/trips", nil)["list"].([]any) {
		m := x.(map[string]any)
		trips[m["id"].(string)] = m
	}
	if trips[trip]["reservation"] == nil || trips[free]["reservation"] != nil {
		t.Errorf("TestRule_2_6_TripLinksReservation: %v / %v", trips[trip]["reservation"], trips[free]["reservation"])
	}

	// ── ٢.٧ تقييم المشوار: بعد ما يخلص، مرة وحدة، مو مشواره ──
	rate := map[string]any{"commitment": 5, "care": 4, "driving": 4, "cleanliness": 3}
	e.Expect(admTok, 400, "POST", "/api/v1/fleet/trips/"+trip+"/rate", rate, "TestRule_2_7_AfterDone: قبل ما يخلص")
	e.Must(drvTok, 200, "POST", "/api/v1/me/trips/"+trip+"/end", map[string]any{"endKm": 1040})
	e.Must(admTok, 200, "POST", "/api/v1/me/trips/"+free+"/end", map[string]any{"endKm": 520})
	e.Expect(admTok, 400, "POST", "/api/v1/fleet/trips/"+trip+"/rate", map[string]any{"commitment": 6, "care": 4, "driving": 4, "cleanliness": 3}, "بند فوگ 5")
	e.Expect(drvTok, 404, "POST", "/api/v1/fleet/trips/"+trip+"/rate", rate, "السوّاق يقيّم نفسه")
	e.Expect(admTok, 400, "POST", "/api/v1/fleet/trips/"+free+"/rate", rate, "TestRule_2_7_NotOwnTrip")
	e.Must(admTok, 200, "POST", "/api/v1/fleet/trips/"+trip+"/rate", rate)
	e.Expect(admTok, 400, "POST", "/api/v1/fleet/trips/"+trip+"/rate", rate, "TestRule_2_7_Once")
	for _, x := range e.Must(monTok, 200, "GET", "/api/v1/fleet/trips", nil)["list"].([]any) {
		if m := x.(map[string]any); m["id"] == trip && m["rating"] != 4.0 {
			t.Errorf("معدل التقييم: %v", m["rating"])
		}
	}

	// ── ٤.٣ الأعطال والحوادث ──
	jpeg := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte{7}, 100)...)
	incident := func(tok, path string, fields map[string]string, photos int, want int, why string) string {
		t.Helper()
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		for k, v := range fields {
			mw.WriteField(k, v)
		}
		for i := 0; i < photos; i++ {
			fw, _ := mw.CreateFormFile("photos", "p.jpg")
			fw.Write(jpeg)
		}
		mw.Close()
		req := httptest.NewRequest("POST", path, &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		e.Srv.ServeHTTP(w, req)
		var m map[string]any
		json.Unmarshal(w.Body.Bytes(), &m)
		if w.Code != want {
			t.Fatalf("%s: %d (المتوقع %d) %v", why, w.Code, want, m)
		}
		id, _ := m["id"].(string)
		return id
	}
	incident(drvTok, "/api/v1/me/fleet/incidents", map[string]string{"vehicleId": car, "kind": "fault", "description": ""}, 0, 400, "TestRule_4_3_DescriptionRequired")
	incident(drvTok, "/api/v1/me/fleet/incidents", map[string]string{"vehicleId": car, "kind": "accident", "description": "صدمة خفيفة بالباب"}, 0, 400, "TestRule_4_3_AccidentPlace")
	incident(drvTok, "/api/v1/me/fleet/incidents", map[string]string{"vehicleId": car, "kind": "fault", "description": "صوت بالمحرك"}, 6, 400, "لحد 5 صور")
	monBefore := 0
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1`, mon).Scan(&monBefore)
	incident(admTok, "/api/v1/fleet/incidents", map[string]string{"vehicleId": car2, "kind": "accident", "description": "صدمة بالموقف", "place": "الكراج"}, 0, 400, "TestRule_4_3_AccidentDriver: المسؤول بلا سوّاق")
	inc := incident(drvTok, "/api/v1/me/fleet/incidents", map[string]string{"vehicleId": car, "kind": "accident", "description": "صدمة خفيفة بالباب", "place": "تقاطع الكرادة", "policeReport": "1234"}, 2, 201, "حادث")
	incident(drv2Tok, "/api/v1/me/fleet/incidents", map[string]string{"vehicleId": car2, "kind": "damage", "description": "خدش بالصدام"}, 0, 201, "ضرر")
	monAfter := 0
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1`, mon).Scan(&monAfter)
	if monAfter != monBefore+1 {
		t.Errorf("TestRule_4_3_AccidentToMonitor: الحادث للمراقب (والضرر لا): %d ← %d", monBefore, monAfter)
	}
	// عطل/حادث مفتوح = «بالصيانة»: الموظف ما يبدي، والمسؤول بسبب. الضرر ما يقفل
	e.Expect(drv2Tok, 400, "POST", "/api/v1/me/trips", map[string]any{"vehicleId": car, "purpose": "زيارة", "destination": "الكرخ", "startKm": 1040}, "TestRule_4_3_OpenBlocksTrip")
	e.Must(drv2Tok, 201, "POST", "/api/v1/me/trips", map[string]any{"vehicleId": car2, "purpose": "زيارة", "destination": "الكرخ", "startKm": 520})
	var accDriver string
	e.DB.QueryRow(`SELECT driver_id FROM fleet_incidents WHERE id = $1`, inc).Scan(&accDriver)
	if accDriver != drv {
		t.Errorf("TestRule_4_3_AccidentDriver: الموظف اللي يبلّغ هو السوّاق: %s", accDriver)
	}
	mine := e.Must(drvTok, 200, "GET", "/api/v1/me/fleet/incidents", nil)["list"].([]any)
	if len(mine) != 1 || len(mine[0].(map[string]any)["photos"].([]any)) != 2 {
		t.Fatalf("TestRule_4_3_Photos / سجلاته هو: %v", mine)
	}
	photo := mine[0].(map[string]any)["photos"].([]any)[0].(string)
	e.Expect(drv2Tok, 404, "GET", "/api/v1/me/fleet/incidents/"+inc+"/photos/"+photo, nil, "صورة حادث غيره")
	if code, _ := e.Call(drvTok, "GET", "/api/v1/me/fleet/incidents/"+inc+"/photos/"+photo, nil); code != 200 {
		t.Errorf("صورة حادثه: %d", code)
	}
	e.Expect(drvTok, 404, "POST", "/api/v1/fleet/incidents/"+inc+"/resolve", map[string]any{"cost": "50000", "resolution": "تصليح"}, "الموظف يسكّر")
	e.Expect(admTok, 400, "POST", "/api/v1/fleet/incidents/"+inc+"/resolve", map[string]any{"cost": "-1", "resolution": "تصليح الباب"}, "كلفة سالبة")
	e.Must(admTok, 200, "POST", "/api/v1/fleet/incidents/"+inc+"/resolve", map[string]any{"cost": "75000", "resolution": "تصليح الباب وصبغ"})
	e.Expect(admTok, 404, "POST", "/api/v1/fleet/incidents/"+inc+"/resolve", map[string]any{"cost": "1", "resolution": "مرة ثانية"}, "TestRule_4_3_ResolvedFinal")
	e.Must(drvTok, 201, "POST", "/api/v1/me/trips", map[string]any{"vehicleId": car, "purpose": "زيارة", "destination": "الكرخ", "startKm": 1040})
	if _, err := e.DB.Exec(`DELETE FROM fleet_incidents WHERE id = $1`, inc); err == nil {
		t.Error("TestRule_4_3_NoDelete")
	}
}
