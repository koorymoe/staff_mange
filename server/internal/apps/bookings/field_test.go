package bookings_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"alamani/internal/apps/attendance"
	"alamani/internal/apps/bookings"
	"alamani/internal/apps/customers"
	"alamani/internal/apps/files"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/services"
	"alamani/internal/apps/settings"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

func TestBookingsPhaseB(t *testing.T) {
	var bk *bookings.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		notifications.Mount(rt, notifications.NewService(e.DB))
		settings.Mount(rt, &settings.Service{DB: e.DB})
		customers.Mount(rt, customers.New(e.DB, wf))
		bk = bookings.New(e.DB, wf, files.New(e.DB, t.TempDir()))
		bk.Presence = attendance.New(e.DB, wf)
		bookings.Mount(rt, bk)
	})
	O, ctx := e.Owner, context.Background()

	// ── الهيكل: الحجوزات (عضو) والتدقيق (إعادة فتح) ──
	u := e.Unit("bookings", "audit")
	pos := func(unit, code string) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": "employee", "code": code, "nameAr": "منصب " + code, "authorityRank": 10, "allowsMultiple": true})["id"].(string)
	}
	bkPos, auditPos := pos(u["bookings"], "bk_member"), pos(u["audit"], "audit_member")
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	for p, r := range map[string]string{bkPos: role("bk", "bookings.view", "bookings.manage", "bookings.coordinate"), auditPos: role("aud", "bookings.view", "bookings.reopen")} {
		e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": p, "roleId": r, "scope": "unit"})
	}
	omar, omarTok := e.Staff("omar", "عمر")
	sami, samiTok := e.Staff("sami", "سامي")
	for acc, p := range map[string]string{omar: bkPos, sami: auditPos} {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}
	t1, t1Tok := e.Staff("tech1", "ليدر")
	t2, t2Tok := e.Staff("tech2", "مساعد")
	_, t3Tok := e.Staff("tech3", "فني برّا الحجز")

	kind := e.Must(O, 201, "POST", "/api/v1/settings/manage/booking_kinds", map[string]any{"code": "new", "nameAr": "جديد"})["id"].(string)
	sv, own := services.New(e.DB), e.OwnerActor()
	svc, err := sv.Create(ctx, own, services.SvcIn{Code: "cctv", NameAr: "كاميرات", Category: "cctv", MinPhotos: 2})
	if err != nil {
		t.Fatal(err)
	}
	item, _ := sv.AddItem(ctx, own, svc, services.ItemIn{Code: "install", NameAr: "تنصيب", Mode: "fixed"})
	if _, err := sv.SetPrice(ctx, own, item, services.PriceIn{Params: services.Params{Amount: 50000}, From: apptest.Day(0), Reason: "سعر"}); err != nil {
		t.Fatal(err)
	}
	cust := e.Must(O, 201, "POST", "/api/v1/customers", map[string]any{"kind": "person", "name": "أحمد علي حسين كاظم", "phone": "07701234567"})["id"].(string)
	newBooking := func(addr string) string {
		return e.Must(omarTok, 201, "POST", "/api/v1/bookings", map[string]any{"customerId": cust, "kindId": kind, "address": map[string]string{"text": addr},
			"services": []map[string]any{{"serviceId": svc, "lines": []map[string]any{{"item": "install", "qty": 1}}}}})["id"].(string)
	}
	id := newBooking("البيت")
	e.Expect(omarTok, 400, "POST", "/api/v1/bookings/"+id+"/location", map[string]any{"lat": 51.5, "lng": -0.1}, "موقع برّا العراق")
	e.Must(omarTok, 200, "POST", "/api/v1/bookings/"+id+"/location", map[string]any{"lat": 33.3, "lng": 44.4})
	back := atMorning(bk) // تثبيت اليوم 09:00 مهما كان وقت التشغيل (L35)
	e.Must(omarTok, 200, "POST", "/api/v1/bookings/"+id+"/confirm", map[string]any{"date": apptest.Day(0), "start": "09:00", "leader": t1, "helpers": []string{t2}})
	back()
	// الدوام ٢.٢: المساعد بلا جدول، بس بكادر حجز اليوم ← يومه يوم دوام (ينتظر حضوره، مو «بلا جدول»)
	if mv, err := attendance.New(e.DB, nil).Month(ctx, t2, apptest.Day(0)[:7]); err != nil {
		t.Fatal(err)
	} else {
		for _, d := range mv.Days {
			if d.Date == apptest.Day(0) && d.Status != attendance.StPending && d.Status != attendance.StAbsent {
				t.Errorf("TestRule_ATT_2_2_CrewWorkDay: %s", d.Status)
			}
		}
	}

	// ── ٨.٢ الفني يشوف حجوزاته بس، والليدر بس يسجل ──
	if l := e.Must(t2Tok, 200, "GET", "/api/v1/me/bookings", nil)["list"].([]any); len(l) != 1 {
		t.Errorf("المساعد يشوف حجزه: %d", len(l))
	}
	e.Expect(t3Tok, 404, "GET", "/api/v1/me/bookings/"+id, nil, "TestRule_8_2_OnlyOwnBookings")
	e.Expect(t3Tok, 404, "GET", "/api/v1/bookings/"+id, nil, "الفني يفتح كل الحجوزات")

	ts := func(sec int) string {
		return time.Now().Add(time.Duration(sec) * time.Second).UTC().Format(time.RFC3339)
	}
	stage := func(tok string, want int, st, at string, extra map[string]any, why string) {
		t.Helper()
		body := map[string]any{"stage": st, "at": at}
		for k, v := range extra {
			body[k] = v
		}
		e.Expect(tok, want, "POST", "/api/v1/me/bookings/"+id+"/stages", body, why)
	}
	stage(t2Tok, 404, "received", ts(2), nil, "TestRule_8_2_OnlyLeaderPresses")
	stage(t1Tok, 400, "materials", ts(2), nil, "TestRule_4_1_StagesInOrder")
	stage(t1Tok, 400, "received", ts(1800), nil, "TestRule_4_3_NoFutureTime")
	rec := ts(2)
	stage(t1Tok, 200, "received", rec, nil, "استلام")
	stage(t1Tok, 200, "received", rec, nil, "TestRule_4_3_OfflineRetryIsIdempotent")
	stage(t1Tok, 400, "received", ts(3), nil, "نفس المرحلة بوقت ثاني")
	stage(t1Tok, 400, "materials", ts(-30), nil, "وقت قبل المرحلة اللي قبلها")
	stage(t1Tok, 200, "materials", ts(10), nil, "المواد")
	stage(t1Tok, 400, "departed", ts(20), nil, "TestRule_4_1_DepartureOrigin")
	// المخزن ١.٢: «انطلاق» ينتظر جرد العدة لكل الكادر (تطبيق العُدد يربط الفحص بـmain)
	bk.ToolsCheck = func(_ context.Context, _ *sql.Tx, people []string, _ time.Time) ([]string, error) {
		if len(people) != 2 {
			t.Errorf("الفحص لازم على كل الكادر: %v", people)
		}
		return []string{"مساعد"}, nil
	}
	code, out := e.Call(t1Tok, "POST", "/api/v1/me/bookings/"+id+"/stages", map[string]any{"stage": "departed", "at": ts(20), "origin": "company"})
	if msg, _ := out["error"].(string); code != 400 || !strings.Contains(msg, "جرد") || !strings.Contains(msg, "مساعد") {
		t.Errorf("TestRule_Inventory_1_2_DepartureNeedsToolCheck: %d %v", code, out)
	}
	bk.ToolsCheck = nil
	stage(t1Tok, 200, "departed", ts(20), map[string]any{"origin": "company"}, "انطلاق من الشركة")
	stage(t1Tok, 200, "arrived", ts(30), map[string]any{"lat": 33.3001, "lng": 44.4, "accuracy": 8}, "وصول")
	var dist int
	e.DB.QueryRow(`SELECT distance_m FROM booking_stages WHERE booking_id = $1 AND stage = 'arrived'`, id).Scan(&dist)
	if dist < 5 || dist > 20 {
		t.Errorf("TestRule_4_2_DistanceFromCustomer: %d م", dist)
	}
	var crew int
	e.DB.QueryRow(`SELECT cardinality(crew) FROM booking_stages WHERE booking_id = $1 AND stage = 'arrived'`, id).Scan(&crew)
	if crew != 2 {
		t.Errorf("TestRule_4_2_OnePressForTeam: %d", crew)
	}

	// ── الصور والتقرير بعد «بدء» بس ──
	jpeg := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte{1}, 200)...)
	photo := func(tok string, want int, body []byte, takenAt string, why string) string {
		t.Helper()
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("photo", "after.jpg")
		fw.Write(body)
		mw.WriteField("takenAt", takenAt)
		mw.Close()
		req := httptest.NewRequest("POST", "/api/v1/me/bookings/"+id+"/photos", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		e.Srv.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s: %d %s", why, w.Code, w.Body.String())
		}
		var out map[string]string
		json.Unmarshal(w.Body.Bytes(), &out)
		return out["id"]
	}
	photo(t1Tok, 400, jpeg, ts(35), "صورة قبل «بدء»")
	e.Expect(t1Tok, 400, "POST", "/api/v1/me/bookings/"+id+"/report", map[string]any{"outcome": "complete"}, "تقرير قبل «بدء»")
	stage(t1Tok, 200, "started", ts(40), nil, "بدء")
	if d := e.Must(omarTok, 200, "GET", "/api/v1/bookings/"+id, nil); d["status"] != "in_progress" {
		t.Errorf("TestRule_4_4_StartMeansInProgress: %v", d["status"])
	}
	var field int
	e.DB.QueryRow(`SELECT count(*) FROM attendance_checkins WHERE account_id = $1 AND source = 'field'`, t1).Scan(&field)
	if field != 1 {
		t.Errorf("TestRule_Att_2_5_FieldPresence (أول شغلة = حضور — مراجعة 12-04): %d", field)
	}
	code, out = e.Call(t1Tok, "POST", "/api/v1/me/bookings/"+id+"/stages", map[string]any{"stage": "finished", "at": ts(41)})
	if msg, _ := out["error"].(string); code != 400 || !strings.Contains(msg, "0 من 2") || !strings.Contains(msg, "تقرير العمل") {
		t.Errorf("TestRule_5_1_DoneNeedsPhotosAndReport: %d %v", code, out)
	}
	photo(t1Tok, 400, []byte("MZ not an image at all"), ts(45), "ملف مو صورة")
	photo(t2Tok, 404, jpeg, ts(45), "المساعد يرفع")
	p1 := photo(t1Tok, 201, jpeg, ts(45), "صورة 1")
	e.Expect(t1Tok, 400, "POST", "/api/v1/me/bookings/"+id+"/report", map[string]any{"outcome": "stopped"}, "متوقف بلا سبب")
	e.Must(t1Tok, 200, "POST", "/api/v1/me/bookings/"+id+"/report", map[string]any{"outcome": "complete", "problems": "السلك قصير", "siteCleaned": true, "customerInformed": true})
	stage(t1Tok, 400, "finished", ts(50), nil, "TestRule_5_1_MinPhotos (1 من 2)")
	photo(t1Tok, 201, append(jpeg, 2), ts(55), "صورة 2")
	stage(t1Tok, 200, "finished", ts(60), nil, "إنجاز")
	d := e.Must(omarTok, 200, "GET", "/api/v1/bookings/"+id, nil)
	if d["status"] != "done" || d["doneAt"] == nil || d["field"].(map[string]any)["next"] != "" || len(d["field"].(map[string]any)["photos"].([]any)) != 2 {
		t.Errorf("TestRule_5_1_Done: %v %v", d["status"], d["field"])
	}
	stage(t1Tok, 400, "finished", ts(61), nil, "بعد ما خلصت")

	// ── الصور تنفتح بمسار الحجز بس ──
	req := httptest.NewRequest("GET", "/api/v1/bookings/"+id+"/photos/"+p1, nil)
	req.Header.Set("Authorization", "Bearer "+omarTok)
	w := httptest.NewRecorder()
	e.Srv.ServeHTTP(w, req)
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/jpeg" {
		t.Errorf("عرض الصورة: %d %s", w.Code, w.Header().Get("Content-Type"))
	}
	other := newBooking("بيت ثاني")
	e.Expect(omarTok, 404, "GET", "/api/v1/bookings/"+other+"/photos/"+p1, nil, "صورة حجز من مسار حجز ثاني")

	// ── ٥.٢ الورق ← مسكّر ──
	e.Expect(omarTok, 400, "POST", "/api/v1/bookings/"+id+"/paperwork", map[string]any{}, "ورق بلا رقم فاتورة")
	e.Expect(omarTok, 400, "POST", "/api/v1/bookings/"+other+"/paperwork", map[string]any{"invoiceNo": "INV-1"}, "ورق لحجز مو منجز")
	e.Must(omarTok, 200, "POST", "/api/v1/bookings/"+id+"/paperwork", map[string]any{"invoiceNo": "INV-1001"})
	if d := e.Must(omarTok, 200, "GET", "/api/v1/bookings/"+id, nil); d["status"] != "closed" || d["invoiceNo"] != "INV-1001" {
		t.Errorf("TestRule_5_2_ClosedByPaperwork: %v", d["status"])
	}

	// ── ٥.٤ إعادة الفتح: التدقيق بس، بسبب، جولة جديدة ──
	e.Expect(omarTok, 404, "POST", "/api/v1/bookings/"+id+"/reopen", map[string]any{"reason": "الصورة مو واضحة"}, "عضو الحجوزات يعيد الفتح")
	e.Expect(samiTok, 400, "POST", "/api/v1/bookings/"+id+"/reopen", map[string]any{}, "إعادة فتح بلا سبب")
	e.Must(samiTok, 200, "POST", "/api/v1/bookings/"+id+"/reopen", map[string]any{"reason": "الكاميرا الثانية ما تشتغل"})
	d = e.Must(omarTok, 200, "GET", "/api/v1/bookings/"+id, nil)
	f := d["field"].(map[string]any)
	if d["status"] != "in_progress" || d["invoiceNo"] != nil || f["round"].(float64) != 2 || f["next"] != "finished" || f["report"] != nil {
		t.Errorf("TestRule_5_4_ReopenNewRound: %v %v", d["status"], f)
	}
	stage(t1Tok, 400, "finished", ts(70), nil, "إنجاز الجولة 2 بلا صور وتقرير")
	photo(t1Tok, 201, append(jpeg, 3), ts(75), "صورة جولة 2")
	photo(t1Tok, 201, append(jpeg, 4), ts(76), "صورة جولة 2")
	e.Must(t1Tok, 200, "POST", "/api/v1/me/bookings/"+id+"/report", map[string]any{"outcome": "complete", "siteCleaned": true, "customerInformed": true})
	stage(t1Tok, 200, "finished", ts(90), nil, "إنجاز الجولة 2")

	// ── الحراسة بالقاعدة ──
	back = atMorning(bk)
	e.Must(omarTok, 200, "POST", "/api/v1/bookings/"+other+"/confirm", map[string]any{"date": apptest.Day(0), "start": "16:00", "leader": t1})
	back()
	for why, q := range map[string]string{
		"بالشغل بلا «بدء»":        `UPDATE bookings SET status = 'in_progress' WHERE id = '` + other + `'`,
		"منجز بلا تقرير":          `UPDATE bookings SET status = 'done', done_at = now() WHERE id = '` + other + `'`,
		"مسكّر بلا فاتورة":        `UPDATE bookings SET status = 'closed' WHERE id = '` + id + `'`,
		"تعديل مرحلة":             `UPDATE booking_stages SET at = now() WHERE booking_id = '` + id + `'`,
		"حذف تقرير":               `DELETE FROM booking_reports WHERE booking_id = '` + id + `'`,
		"مرحلة بوقت المستقبل":     `INSERT INTO booking_stages (booking_id, round, stage, at, crew, by_id) VALUES ('` + other + `', 1, 'received', now() + interval '1 hour', '{}', '` + t1 + `')`,
		"جولة تزيد بلا إعادة فتح": `UPDATE bookings SET round = round + 1 WHERE id = '` + other + `'`,
	} {
		if _, err := e.DB.Exec(q); err == nil {
			t.Errorf("TestRule_DBGuard_PhaseB: %s مشى", why)
		}
	}
	var n int
	e.DB.QueryRow(`SELECT count(*) FROM audit_log WHERE action IN ('bookings.field','bookings.reopen')`).Scan(&n)
	if n < 10 {
		t.Errorf("المراحل والتقرير وإعادة الفتح بالسجل: %d", n)
	}
}
