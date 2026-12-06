package bookings_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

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

func TestBookingsPhaseC(t *testing.T) {
	var bk *bookings.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		notifications.Mount(rt, notifications.NewService(e.DB))
		settings.Mount(rt, &settings.Service{DB: e.DB})
		customers.Mount(rt, customers.New(e.DB, wf))
		bk = bookings.New(e.DB, wf, files.New(e.DB, t.TempDir()))
		bookings.Mount(rt, bk)
	})
	O, ctx := e.Owner, context.Background()

	// ── الهيكل: الحجوزات (رئيس + عضو منسّق) والتقنيين ──
	u := e.Unit("bookings", "technicians")
	pos := func(unit, kind, code string, rank int) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": rank, "allowsMultiple": true})["id"].(string)
	}
	head, member, techPos := pos(u["bookings"], "unit_manager", "bk_head", 60), pos(u["bookings"], "coordinator", "bk_member", 10), pos(u["technicians"], "employee", "tech_member", 10)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	bkRole := role("bk", "bookings.view", "bookings.manage", "bookings.coordinate", "bookings.settings")
	for p, r := range map[string]string{head: bkRole, member: bkRole, techPos: role("tech", "bookings.technicians")} {
		e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": p, "roleId": r, "scope": "unit"})
	}
	ali, _ := e.Staff("ali", "علي")
	omar, omarTok := e.Staff("omar", "عمر")
	nour, nourTok := e.Staff("nour", "نور")
	for acc, p := range map[string]string{ali: head, omar: member, nour: techPos} {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}
	t1, t1Tok := e.Staff("tech1", "ليدر")

	kind := e.Must(O, 201, "POST", "/api/v1/settings/manage/booking_kinds", map[string]any{"code": "new", "nameAr": "جديد"})["id"].(string)
	sv, own := services.New(e.DB), e.OwnerActor()
	svc, _ := sv.Create(ctx, own, services.SvcIn{Code: "cctv", NameAr: "كاميرات", Category: "cctv", SLAHours: 24})
	item, _ := sv.AddItem(ctx, own, svc, services.ItemIn{Code: "install", NameAr: "تنصيب", Mode: "fixed"})
	if _, err := sv.SetPrice(ctx, own, item, services.PriceIn{Params: services.Params{Amount: 50000}, From: apptest.Day(0), Reason: "سعر"}); err != nil {
		t.Fatal(err)
	}
	cust := e.Must(O, 201, "POST", "/api/v1/customers", map[string]any{"kind": "person", "name": "أحمد علي حسين كاظم", "phone": "07701234567"})["id"].(string)
	n := 0
	book := func() string {
		n++
		return e.Must(omarTok, 201, "POST", "/api/v1/bookings", map[string]any{"customerId": cust, "kindId": kind, "address": map[string]string{"text": "بيت " + string(rune('0'+n))},
			"services": []map[string]any{{"serviceId": svc, "lines": []map[string]any{{"item": "install", "qty": 1}}}}})["id"].(string)
	}
	count := func(q string, args ...any) int {
		var c int
		if err := e.DB.QueryRow(q, args...).Scan(&c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	ago := func(id string, col string, d time.Duration) {
		t.Helper()
		// نرجّع الوقت لورا للاختبار (الحراسة تمنع تغيير created_at، فنطفّيها بالمعاملة بس)
		tx, _ := e.DB.Begin()
		tx.Exec(`SET LOCAL session_replication_role = replica`)
		if _, err := tx.Exec(`UPDATE bookings SET `+col+` = `+col+` - $2::interval WHERE id = $1`, id, d.String()); err != nil {
			t.Fatal(err)
		}
		tx.Commit()
	}

	// ── ٧.٦ الحجز الجديد يوصل للمنسقين (غير اللي سجّله) ──
	b1 := book()
	if count(`SELECT count(*) FROM notifications WHERE account_id = $1 AND event_key = $2`, ali, "new:"+b1) != 1 ||
		count(`SELECT count(*) FROM notifications WHERE account_id = $1 AND event_key = $2`, omar, "new:"+b1) != 0 {
		t.Error("TestRule_7_6_NewBookingToCoordinators")
	}

	// ── ٧.١ المتأخر حالتين بس ──
	b2 := book() // (ب) جديد صارله 3 أيام
	ago(b2, "created_at", 72*time.Hour)
	b3 := book() // (أ) موعده باچر — مو متأخر
	e.Must(omarTok, 200, "POST", "/api/v1/bookings/"+b3+"/confirm", map[string]any{"date": apptest.Day(1), "start": "09:00", "leader": t1})
	b4 := book() // (أ) موعده كان أمس وما طلعوا
	back := atMorning(bk)
	e.Must(omarTok, 200, "POST", "/api/v1/bookings/"+b4+"/confirm", map[string]any{"date": apptest.Day(0), "start": "16:00", "leader": t1})
	back()
	ago(b4, "appointment", 24*time.Hour)
	b5 := book() // بانتظار الزبون — مو متأخر
	ago(b5, "created_at", 72*time.Hour)
	e.Must(omarTok, 200, "POST", "/api/v1/bookings/"+b5+"/wait", map[string]any{"reason": "ما يرد"})
	late := e.Must(omarTok, 200, "GET", "/api/v1/bookings/follow/late", nil)["list"].([]any)
	got := map[string]string{}
	for _, x := range late {
		m := x.(map[string]any)
		got[m["id"].(string)] = m["reason"].(string)
	}
	if len(got) != 2 || got[b2] != "جديد صارله يومين وما تثبّت" || got[b4] != "ما طلعوله الكادر بيوم موعده" {
		t.Errorf("TestRule_7_1_LateTwoCasesOnly: %v", got)
	}
	if r := late[0].(map[string]any); r["responsible"] == nil || r["since"] == nil {
		t.Errorf("كل صف: من متى والمسؤول: %v", r)
	}
	e.Expect(omarTok, 400, "GET", "/api/v1/bookings/follow/everything", nil, "قائمة مو معروفة")
	if w := e.Must(omarTok, 200, "GET", "/api/v1/bookings/follow/waiting", nil)["list"].([]any); len(w) != 1 || w[0].(map[string]any)["attempts"].(float64) != 1 {
		t.Errorf("قائمة بانتظار الزبون ويا المحاولات: %v", w)
	}

	// ── ٧.٢ وقت الالتزام: «قرب» للمنسقين و«فات» للمدير — مرة وحدة ──
	ago(b2, "created_at", 0) // b2 عمره 3 أيام وSLA الخدمة 24 ساعة ← فات
	r, err := bk.Sweep(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if r.Overdue < 2 { // b2 و b5 فاتهن (b5 بانتظار الزبون، بس الالتزام يمشي)
		t.Errorf("TestRule_7_2_OverdueToManager: %+v", r)
	}
	if count(`SELECT count(*) FROM notifications WHERE account_id = $1 AND event_key = $2`, ali, "sla_over:"+b2) != 1 {
		t.Error("فات لازم يوصل لرئيس الحجوزات")
	}
	r2, _ := bk.Sweep(ctx)
	if r2.Overdue != 0 || r2.Warned != 0 {
		t.Errorf("TestRule_7_2_AlertOnce: %+v", r2)
	}
	if sla := e.Must(omarTok, 200, "GET", "/api/v1/bookings/follow/sla", nil)["list"].([]any); len(sla) < 2 {
		t.Errorf("لوحة وقت الالتزام: %d", len(sla))
	}

	// ── ١.٦ بانتظار الزبون 5 أيام ← «استفسار فقط» ──
	ago(b5, "waiting_since", 6*24*time.Hour)
	if r, _ := bk.Sweep(ctx); r.Archived != 1 {
		t.Errorf("TestRule_1_6_WaitingArchivedAfter5Days: %+v", r)
	}
	if d := e.Must(omarTok, 200, "GET", "/api/v1/bookings/"+b5, nil); d["status"] != "cancelled" {
		t.Errorf("الأرشفة: %v", d["status"])
	}

	// ── ٧.٣ الترحيل للتقنيين ──
	e.Expect(nourTok, 404, "POST", "/api/v1/bookings/"+b1+"/tech", map[string]any{"decision": "phone", "note": "انحلت"}, "قرار على حجز مو مرحّل")
	e.Expect(omarTok, 400, "POST", "/api/v1/bookings/"+b1+"/transfer", map[string]any{}, "ترحيل بلا سبب")
	e.Must(omarTok, 200, "POST", "/api/v1/bookings/"+b1+"/transfer", map[string]any{"reason": "الزبون يگول الجهاز ما يشتغل — اتصلنا"})
	if l := e.Must(nourTok, 200, "GET", "/api/v1/bookings/technicians", nil)["list"].([]any); len(l) != 1 {
		t.Errorf("التقنيين يشوفون المرحّل: %d", len(l))
	}
	e.Expect(nourTok, 404, "GET", "/api/v1/bookings/"+b1, nil, "التقني ما يفتح كل الحجوزات")
	e.Must(nourTok, 200, "GET", "/api/v1/bookings/technicians/"+b1, nil)
	e.Expect(nourTok, 404, "GET", "/api/v1/bookings/technicians/"+b3, nil, "حجز مو مرحّل بمسار التقنيين")
	e.Expect(omarTok, 404, "POST", "/api/v1/bookings/"+b1+"/tech", map[string]any{"decision": "phone", "note": "انحلت"}, "عضو الحجوزات يقرر بدل التقني")
	e.Must(nourTok, 200, "POST", "/api/v1/bookings/"+b1+"/tech", map[string]any{"decision": "crew", "note": "يحتاج تبديل كيبل"})
	e.Expect(nourTok, 404, "POST", "/api/v1/bookings/"+b1+"/tech", map[string]any{"decision": "phone", "note": "انحلت"}, "رجع للحجوزات")
	e.Must(omarTok, 200, "POST", "/api/v1/bookings/"+b1+"/transfer", map[string]any{"reason": "مرة ثانية"})
	code, out := e.Call(nourTok, "POST", "/api/v1/bookings/"+b1+"/tech", map[string]any{"decision": "phone", "note": "انحلت"})
	if code != 400 {
		t.Errorf("TestRule_7_3_NoPhoneCloseAfterCrew: %d %v", code, out)
	}
	b6 := book()
	e.Must(omarTok, 200, "POST", "/api/v1/bookings/"+b6+"/transfer", map[string]any{"reason": "استفسار برمجة"})
	e.Must(nourTok, 200, "POST", "/api/v1/bookings/"+b6+"/tech", map[string]any{"decision": "phone", "note": "علمته يصفّر الجهاز"})
	if d := e.Must(omarTok, 200, "GET", "/api/v1/bookings/"+b6, nil); d["status"] != "closed" {
		t.Errorf("TestRule_7_3_PhoneResolvedCloses: %v", d["status"])
	}
	e.Expect(O, 400, "POST", "/api/v1/bookings/"+b6+"/reopen", map[string]any{"reason": "نرجعه"}, "TestRule_5_4_NoReopenPhoneClosed (مراجعة 12-04)")
	if _, err := e.DB.Exec(`UPDATE bookings SET status = 'closed', resolution = 'phone', done_at = now(), closed_by = $2 WHERE id = $1`, b3, nour); err == nil {
		t.Error("TestRule_7_3_DB: تسكير بالتلفون لحجز مو مرحّل مشى")
	}

	// ── ١.٤ «مرحّل لإدارة أخرى»: المرحّل للمشاريع بقائمته ──
	b7 := book()
	e.Must(omarTok, 200, "POST", "/api/v1/bookings/"+b7+"/transfer", map[string]any{"to": "projects", "reason": "منظومة كاميرات كاملة لمعمل"})
	pl := e.Must(omarTok, 200, "GET", "/api/v1/bookings/follow/projects", nil)["list"].([]any)
	if len(pl) != 1 || pl[0].(map[string]any)["id"] != b7 || pl[0].(map[string]any)["reason"] != "منظومة كاميرات كاملة لمعمل" {
		t.Errorf("TestRule_1_4_TransferredToProjects: %v", pl)
	}
	for _, x := range e.Must(omarTok, 200, "GET", "/api/v1/bookings/follow/late", nil)["list"].([]any) {
		if x.(map[string]any)["id"] == b7 {
			t.Error("المرحّل للمشاريع ما يطلع بقوائم الحجوزات الثانية")
		}
	}

	// ── ٧.٥ «رتّب مسار اليوم»: من الشركة بالأقرب ──
	e.Expect(omarTok, 400, "PUT", "/api/v1/bookings/settings", map[string]any{"companyLat": 33.3}, "موقع ناقص")
	e.Must(omarTok, 200, "PUT", "/api/v1/bookings/settings", map[string]any{"companyLat": 33.30, "companyLng": 44.40})
	evening, morning, noLoc := book(), book(), book()
	for id, ll := range map[string][2]float64{evening: {33.31, 44.40}, morning: {33.40, 44.40}} {
		e.Must(omarTok, 200, "POST", "/api/v1/bookings/"+id+"/location", map[string]any{"lat": ll[0], "lng": ll[1]})
	}
	e.Must(omarTok, 200, "POST", "/api/v1/bookings/"+evening+"/confirm", map[string]any{"date": apptest.Day(2), "start": "16:00", "leader": t1})
	e.Must(omarTok, 200, "POST", "/api/v1/bookings/"+morning+"/confirm", map[string]any{"date": apptest.Day(2), "start": "09:00", "leader": t1})
	e.Must(omarTok, 200, "POST", "/api/v1/bookings/"+noLoc+"/confirm", map[string]any{"date": apptest.Day(3), "start": "09:00", "leader": t1})
	route := e.Must(t1Tok, 200, "GET", "/api/v1/me/bookings/route?date="+apptest.Day(2), nil)
	ord := route["ordered"].([]any)
	// بساعة البداية (09:00 البعيد قبل 16:00 القريب)، وويا كل محطة بُعدها عن اللي قبلها
	if len(ord) != 2 || ord[0].(map[string]any)["id"] != morning || ord[1].(map[string]any)["id"] != evening || route["start"] == nil ||
		ord[0].(map[string]any)["fromPrev"].(float64) < 10000 || ord[1].(map[string]any)["fromPrev"].(float64) < 9000 {
		t.Errorf("TestRule_7_5_RouteByStartTime: %v", route)
	}
	if r3 := e.Must(t1Tok, 200, "GET", "/api/v1/me/bookings/route?date="+apptest.Day(3), nil); len(r3["noLocation"].([]any)) != 1 || len(r3["ordered"].([]any)) != 0 {
		t.Errorf("اللي بلا موقع منفصلة: %v", r3)
	}

	// ── ٢.٦ البروشور: مفتاح، حد، فخ، تكرار 24 ساعة، والتحويل لحجز ──
	keyOut := e.Must(omarTok, 201, "POST", "/api/v1/bookings/partner-keys", map[string]any{"name": "بروشور الموقع"})
	key := keyOut["key"].(string)
	if count(`SELECT count(*) FROM audit_log WHERE changes::text LIKE '%' || $1 || '%'`, key) != 0 || count(`SELECT count(*) FROM partner_keys WHERE key_hash = $1`, key) != 0 {
		t.Error("المفتاح نفسه ما لازم ينخزن ولا ينكتب بالسجل")
	}
	pcall := func(k, method, path string, body any) (int, map[string]any) {
		var buf bytes.Buffer
		json.NewEncoder(&buf).Encode(body)
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("X-Partner-Key", k)
		req.RemoteAddr = "10.0.0.9:5555"
		w := httptest.NewRecorder()
		e.Srv.ServeHTTP(w, req)
		var m map[string]any
		if json.Unmarshal(w.Body.Bytes(), &m) != nil {
			var arr []any
			json.Unmarshal(w.Body.Bytes(), &arr)
			m = map[string]any{"list": arr}
		}
		return w.Code, m
	}
	if c, _ := pcall("pk_wrong", "GET", "/api/v1/partner/services", nil); c != 401 {
		t.Errorf("مفتاح غلط: %d", c)
	}
	if c, m := pcall(key, "GET", "/api/v1/partner/services", nil); c != 200 || len(m["list"].([]any)) != 1 {
		t.Errorf("خدمات الشريك: %d %v", c, m)
	}
	gov := ""
	e.DB.QueryRow(`SELECT code FROM geo_divisions WHERE level = 0 LIMIT 1`).Scan(&gov)
	lead := map[string]any{"name": "أبو علي", "phone": "+964 790 111 2233", "services": []string{svc}, "governorate": gov, "address": "حي الجامعة"}
	if c, m := pcall(key, "POST", "/api/v1/partner/bookings", map[string]any{"name": "بوت", "phone": "07901112233", "services": []string{svc}, "governorate": gov, "address": "x x", "website": "spam.example"}); c != 400 {
		t.Errorf("TestRule_2_6_Honeypot: %d %v", c, m)
	}
	c1, m1 := pcall(key, "POST", "/api/v1/partner/bookings", lead)
	c2, m2 := pcall(key, "POST", "/api/v1/partner/bookings", lead)
	if c1 != 201 || m1["code"] != "BR-000001" || c2 != 201 || m2["code"] != m1["code"] {
		t.Errorf("TestRule_2_6_SameWithin24h: %d %v / %d %v", c1, m1, c2, m2)
	}
	limited := false
	for i := 0; i < 12; i++ {
		if c, _ := pcall(key, "GET", "/api/v1/partner/services", nil); c == 429 {
			limited = true
		}
	}
	if !limited {
		t.Error("TestRule_2_6_RateLimit: 10 بالدقيقة")
	}
	leads := e.Must(omarTok, 200, "GET", "/api/v1/bookings/leads", nil)["list"].([]any)
	if len(leads) != 1 || leads[0].(map[string]any)["phone"] != "07901112233" {
		t.Fatalf("قائمة طلبات البروشور: %v", leads)
	}
	leadID := leads[0].(map[string]any)["id"].(string)
	c2id := e.Must(O, 201, "POST", "/api/v1/customers", map[string]any{"kind": "person", "name": "علي حسن جاسم محمد", "phone": "07901112233"})["id"].(string)
	conv := e.Must(omarTok, 201, "POST", "/api/v1/bookings/leads/"+leadID+"/convert", map[string]any{"customerId": c2id, "kindId": kind,
		"services": []map[string]any{{"serviceId": svc, "lines": []map[string]any{{"item": "install", "qty": 1}}}}})
	if d := e.Must(omarTok, 200, "GET", "/api/v1/bookings/"+conv["id"].(string), nil); d["source"] != "partner" || d["status"] != "new" {
		t.Errorf("TestRule_2_6_ConvertedToNewFromBrochure: %v %v", d["source"], d["status"])
	}
	e.Expect(omarTok, 400, "POST", "/api/v1/bookings/leads/"+leadID+"/convert", map[string]any{"customerId": c2id, "kindId": kind,
		"services": []map[string]any{{"serviceId": svc, "lines": []map[string]any{{"item": "install", "qty": 2}}}}}, "تحويل مرتين")
	e.Must(omarTok, 200, "POST", "/api/v1/bookings/partner-keys/"+keyOut["id"].(string)+"/stop", map[string]any{"reason": "انتهى العقد"})
	time.Sleep(10 * time.Millisecond)
	if c, _ := pcall(key, "POST", "/api/v1/partner/bookings", lead); c != 401 && c != 429 {
		t.Errorf("مفتاح موقوف: %d", c)
	}
}
