package bookings_test

import (
	"context"
	"strings"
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

func TestBookingsPhaseA(t *testing.T) {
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

	// ── الهيكل: وحدة الحجوزات والتنسيق (عضو + رئيس) ──
	u := e.Unit("bookings", "admin_monitoring")
	pos := func(kind, code string, rank int, multi bool) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": u["bookings"], "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": rank, "allowsMultiple": multi})["id"].(string)
	}
	head, member := pos("unit_manager", "bk_head", 60, false), pos("coordinator", "bk_member", 10, true)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "bk_member", "nameAr": "دور الحجوزات",
		"actions": []string{"bookings.view", "bookings.manage", "bookings.coordinate"}})["id"].(string)
	for _, p := range []string{head, member} {
		e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": p, "roleId": role, "scope": "unit"})
	}
	ali, aliTok := e.Staff("ali", "علي")
	omar, omarTok := e.Staff("omar", "عمر")
	for acc, p := range map[string]string{ali: head, omar: member} {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}
	// ٦.٢ مسار «مكرر» المرسوم: رئيس مراقبة الوحدات
	monHead := e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": u["admin_monitoring"], "kindCode": "unit_manager", "code": "mon_head", "nameAr": "رئيس المراقبة", "authorityRank": 60})["id"].(string)
	mona, monaTok := e.Staff("mona", "منى")
	e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": mona, "positionId": monHead, "startDate": apptest.Day(0)})
	t1, t1Tok := e.Staff("tech1", "فني أول")
	t2, _ := e.Staff("tech2", "فني ثاني")
	t3, _ := e.Staff("tech3", "فني ثالث")

	// ── المراجع: نوع الحجز، خدمتين بأسعارها، زبونين ──
	kind := e.Must(O, 201, "POST", "/api/v1/settings/manage/booking_kinds", map[string]any{"code": "new", "nameAr": "جديد"})["id"].(string)
	sv := services.New(e.DB)
	own := e.OwnerActor()
	svc := func(code string, devices bool, amount int64) string {
		id, err := sv.Create(ctx, own, services.SvcIn{Code: code, NameAr: "خدمة " + code, Category: "gps", RequiresDevices: devices})
		if err != nil {
			t.Fatal(err)
		}
		it, err := sv.AddItem(ctx, own, id, services.ItemIn{Code: "install", NameAr: "تنصيب", Mode: "per_unit"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := sv.SetPrice(ctx, own, it, services.PriceIn{Params: services.Params{Amount: amount}, From: apptest.Day(0), Reason: "سعر الاختبار"}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	gps, cam := svc("gps", true, 25000), svc("cctv", false, 40000)
	cust := func(name, phone string) string {
		return e.Must(O, 201, "POST", "/api/v1/customers", map[string]any{"kind": "person", "name": name, "phone": phone, "address": map[string]string{"text": "قرب الجامع"}})["id"].(string)
	}
	c1, c2 := cust("أحمد علي حسين كاظم", "07701234567"), cust("سعد محمد جاسم علي", "07801234567")

	book := func(want int, body map[string]any, why string) map[string]any {
		t.Helper()
		code, out := e.Call(omarTok, "POST", "/api/v1/bookings", body)
		if code != want {
			t.Fatalf("%s: %d (المتوقع %d) %v", why, code, want, out)
		}
		return out
	}
	lines := func(svc string, qty float64) []map[string]any {
		return []map[string]any{{"serviceId": svc, "lines": []map[string]any{{"item": "install", "qty": qty}}}}
	}

	// ── ٢.١ تفاصيل الأجهزة للخدمة المأشّرة، والخدمة من 1 لـ5 ──
	book(400, map[string]any{"customerId": c1, "kindId": kind, "services": lines(gps, 2)}, "TestRule_2_1_DeviceDetailsRequired")
	book(400, map[string]any{"customerId": c1, "kindId": kind, "services": []any{}}, "بلا خدمة")
	book(400, map[string]any{"customerId": c1, "kindId": u["bookings"], "services": lines(cam, 1)}, "نوع حجز مو من القائمة")
	e.Expect(t1Tok, 404, "POST", "/api/v1/bookings", map[string]any{"customerId": c1, "kindId": kind, "services": lines(cam, 1)}, "الفني يسجل حجز")

	gpsBody := map[string]any{"customerId": c1, "kindId": kind, "services": lines(gps, 2), "deviceCount": 2, "vehicleType": "بيك اب"}
	b1 := book(201, gpsBody, "حجز صحيح")
	id1 := b1["id"].(string)
	if b1["code"] != "BK-000001" || b1["existing"] != false {
		t.Errorf("TestRule_2_2_CodeFromDB: %v", b1)
	}
	// ٢.٤ نفس الزبون والخدمة والعنوان خلال دقيقتين = نفس الحجز
	if again := book(200, gpsBody, "TestRule_2_4_SameWithinTwoMinutes"); again["id"] != id1 || again["existing"] != true {
		t.Errorf("TestRule_2_4_SameWithinTwoMinutes: %v", again)
	}
	d := e.Must(omarTok, 200, "GET", "/api/v1/bookings/"+id1, nil)
	if d["status"] != "new" || d["total"].(float64) != 50000 || d["address"] == "" || len(d["lines"].([]any)) != 1 || d["lines"].([]any)[0].(map[string]any)["priceId"] == "" {
		t.Errorf("TestRule_2_3_PriceFixedAtRegistration: %v", d)
	}
	e.Expect(t1Tok, 404, "GET", "/api/v1/bookings/"+id1, nil, "الفني يفتح الحجوزات (مرحلة ج: مهامي)")

	// ── ١.٢ الأسهم بالقاعدة، وماكو حذف ──
	for why, q := range map[string]string{
		"قفزة جديد ← منجز":  `UPDATE bookings SET status = 'done', appointment = current_date, shift = 'morning' WHERE id = '` + id1 + `'`,
		"تثبيت بلا ليدر":    `UPDATE bookings SET status = 'confirmed', appointment = current_date, shift = 'morning' WHERE id = '` + id1 + `'`,
		"حذف حجز":           `DELETE FROM bookings WHERE id = '` + id1 + `'`,
		"تعديل قصة الحجز":   `UPDATE booking_events SET reason = 'x' WHERE booking_id = '` + id1 + `'`,
		"تعديل سعر بند":     `UPDATE booking_lines SET total = 1 WHERE booking_id = '` + id1 + `'`,
		"تغيير زبون الحجز":  `UPDATE bookings SET customer_id = '` + c2 + `' WHERE id = '` + id1 + `'`,
		"حجز يبدي غير جديد": `INSERT INTO bookings (customer_id, kind_id, status, appointment, shift) VALUES ('` + c1 + `', '` + kind + `', 'confirmed', current_date, 'morning')`,
	} {
		if _, err := e.DB.Exec(q); err == nil {
			t.Errorf("TestRule_1_2_ArrowsInDB: %s مشى", why)
		}
	}

	// ── ٣.١ التثبيت: ليدر + يوم + ساعة بداية (والمدة من الخدمات)، بلا ماضي ──
	confirm := func(id string, want int, date, start, leader string, helpers []string, why string) {
		t.Helper()
		e.Expect(omarTok, want, "POST", "/api/v1/bookings/"+id+"/confirm", map[string]any{"date": date, "start": start, "leader": leader, "helpers": helpers}, why)
	}
	confirm(id1, 400, apptest.Day(1), "09:00", "", nil, "TestRule_3_1_LeaderRequired")
	confirm(id1, 400, apptest.Day(-1), "09:00", t1, nil, "TestRule_3_1_NoPastDate")
	confirm(id1, 400, apptest.Day(1), "25:00", t1, nil, "ساعة غلط")
	confirm(id1, 400, apptest.Day(1), "23:30", t1, nil, "TestRule_3_1_SameDay (ساعة 23:30 + 60 دقيقة)")
	confirm(id1, 400, apptest.Day(1), "09:00", t1, []string{t1}, "TestRule_3_2_NoTwoSlots")
	confirm(id1, 400, apptest.Day(1), "09:00", O, nil, "المالك مو بالكادر") // e.Owner توكن — مو رقم حساب
	confirm(id1, 200, apptest.Day(1), "09:00", t1, []string{t2}, "تثبيت صحيح")
	confirm(id1, 400, apptest.Day(2), "09:00", t1, nil, "تثبيت المثبّت = تأجيل")
	if d := e.Must(omarTok, 200, "GET", "/api/v1/bookings/"+id1, nil); d["start"] != "09:00" || d["duration"].(float64) != 60 || d["shift"] != "morning" {
		t.Errorf("TestRule_3_1_DurationFromServices_ShiftDerived: %v %v %v", d["start"], d["duration"], d["shift"])
	}
	var n int
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE category = 'bookings' AND account_id IN ($1, $2)`, t1, t2).Scan(&n)
	if n != 2 {
		t.Errorf("الكادر يتبلّغ بالتثبيت: %d", n)
	}

	// ── ٣.٢ التعارض بالوقت (دازاي 12-03): وقتين يتداخلون ينرفض، والملاصق يمشي ──
	id2 := book(201, map[string]any{"customerId": c2, "kindId": kind, "services": lines(cam, 1)}, "حجز ثاني")["id"].(string)
	code, out := e.Call(omarTok, "POST", "/api/v1/bookings/"+id2+"/confirm", map[string]any{"date": apptest.Day(1), "start": "09:30", "leader": t3, "helpers": []string{t1}})
	if code != 400 || !strings.Contains(out["error"].(string), "BK-000001") || !strings.Contains(out["error"].(string), "09:00") {
		t.Errorf("TestRule_3_2_TimeOverlapRejected: %d %v", code, out)
	}
	code, out = e.Call(omarTok, "POST", "/api/v1/bookings/"+id2+"/confirm", map[string]any{"date": apptest.Day(1), "start": "08:30", "duration": 31, "leader": t1})
	if code != 400 {
		t.Errorf("TestRule_3_2_TimeOverlapRejected (ينتهي بعد بدايته بدقيقة): %d %v", code, out)
	}
	if _, err := e.DB.Exec(`INSERT INTO leave_requests (account_id, type_id, unit_id, start_date, end_date, amount, status, created_by, decided_at)
		SELECT $1, id, $2, $3::date, $3::date, 1, 'approved', $1, now() FROM leave_types LIMIT 1`, t3, u["bookings"], apptest.Day(1)); err != nil { // يوم بغداد (current_date = UTC)
		t.Fatal(err)
	}
	code, out = e.Call(omarTok, "POST", "/api/v1/bookings/"+id2+"/confirm", map[string]any{"date": apptest.Day(1), "start": "16:00", "leader": t3})
	if code != 400 || !strings.Contains(out["error"].(string), "إجازة") {
		t.Errorf("TestRule_3_2_LeaveRejected: %d %v", code, out)
	}
	// إجازة ساعات (10:30–11:30) للفني الثاني: تنرفض بس إذا تتداخل
	if _, err := e.DB.Exec(`INSERT INTO leave_requests (account_id, type_id, unit_id, start_date, end_date, from_min, to_min, amount, status, created_by, decided_at)
		SELECT $1, id, $2, $3::date, $3::date, 630, 690, 1, 'approved', $1, now() FROM leave_types LIMIT 1`, t2, u["bookings"], apptest.Day(1)); err != nil {
		t.Fatal(err)
	}
	opts := e.Must(omarTok, 200, "GET", "/api/v1/bookings/crew-options?date="+apptest.Day(1)+"&start=09:00", nil)["list"].([]any)
	for _, o := range opts {
		m := o.(map[string]any)
		busy, _ := m["busy"].(string)
		if (m["id"] == t1 && !strings.HasPrefix(busy, "BK-000001 09:00")) || (m["id"] == t3 && m["onLeave"] != true) || (m["id"] == t2 && m["onLeave"] == true) {
			t.Errorf("خيارات الكادر 09:00: %v", m)
		}
	}
	confirm(id2, 400, apptest.Day(1), "10:00", t1, []string{t2}, "TestRule_3_2_PartialLeaveOverlap (10:00–11:00 ويا إجازة 10:30)")
	confirm(id2, 200, apptest.Day(1), "10:00", t1, nil, "TestRule_3_2_AdjacentAllowed: نفس الفني بنفس الوردية ورا حجزه (10:00 بعد 09:00–10:00)")

	// ── ٣.٤ تبديل الكادر: المبدّل يطلع ويتبلّغ ──
	e.Expect(omarTok, 400, "PUT", "/api/v1/bookings/"+id1+"/crew", map[string]any{"leader": t1, "helpers": []string{t3}}, "تبديل بلا سبب")
	e.Must(omarTok, 200, "PUT", "/api/v1/bookings/"+id1+"/crew", map[string]any{"leader": t1, "reason": "الثاني تعبان"})
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND title LIKE 'انشلت%'`, t2).Scan(&n)
	if n != 1 {
		t.Error("TestRule_3_4_RemovedMemberNotified")
	}

	// ── ٣.٥ التأجيل: لحد 3 أيام مباشر، أكثر بموافقة الرئيس ──
	post := func(id string, want int, days int, why string) map[string]any {
		t.Helper()
		code, out := e.Call(omarTok, "POST", "/api/v1/bookings/"+id+"/postpone", map[string]any{"date": apptest.Day(days), "start": "09:00", "reason": "الزبون مسافر"})
		if code != want {
			t.Fatalf("%s: %d %v", why, code, out)
		}
		return out
	}
	e.Expect(omarTok, 400, "POST", "/api/v1/bookings/"+id1+"/postpone", map[string]any{"date": apptest.Day(3), "start": "09:00"}, "تأجيل بلا سبب")
	if r := post(id1, 200, 3, "تأجيل يومين"); r["result"] != "done" {
		t.Errorf("TestRule_3_5_ShortPostponeDirect: %v", r)
	}
	if r := post(id1, 200, 10, "تأجيل أسبوع"); r["result"] != "pending" {
		t.Errorf("TestRule_3_5_LongPostponeNeedsApproval: %v", r)
	}
	post(id1, 400, 11, "طلبين مفتوحين")
	post(id1, 400, 4, "TestRule_3_5_NoShortPostponeWhileRequestOpen")
	decideFirst := func(tok, decision string) {
		t.Helper()
		ts := e.Must(tok, 200, "GET", "/api/v1/me/approvals/tasks", nil)["list"].([]any)
		if len(ts) == 0 {
			t.Fatal("ماكو طلب بانتظار القرار")
		}
		e.Must(tok, 200, "POST", "/api/v1/me/approvals/tasks/"+ts[0].(map[string]any)["id"].(string)+"/decide", map[string]string{"decision": decision, "note": "تمام"})
	}
	if d := e.Must(omarTok, 200, "GET", "/api/v1/bookings/"+id1, nil); d["appointment"] != apptest.Day(3) || d["pendingRequest"] != "postpone" {
		t.Errorf("قبل الموافقة يبقى الموعد: %v %v", d["appointment"], d["pendingRequest"])
	}
	decideFirst(aliTok, "approve")
	if d := e.Must(omarTok, 200, "GET", "/api/v1/bookings/"+id1, nil); d["appointment"] != apptest.Day(10) || d["status"] != "confirmed" {
		t.Errorf("TestRule_3_5_ApprovedPostponeApplied: %v", d["appointment"])
	}

	// ── ١.٦ بانتظار الزبون و«الزبون رد» ──
	e.Must(omarTok, 200, "POST", "/api/v1/bookings/"+id2+"/wait", map[string]any{"reason": "ما يرد"})
	e.Expect(omarTok, 400, "POST", "/api/v1/bookings/"+id2+"/wait", map[string]any{"reason": "ما يرد"}, "بانتظار مرتين")
	e.Must(omarTok, 200, "POST", "/api/v1/bookings/"+id2+"/replied", map[string]any{})
	if d := e.Must(omarTok, 200, "GET", "/api/v1/bookings/"+id2, nil); d["status"] != "confirmed" {
		t.Errorf("TestRule_1_6_RepliedBackToConfirmed: %v", d["status"])
	}
	// مراجعة 12-04: وقت الانتظار ما يحجز الكادر — إذا انحجز بمكان ثاني، «الزبون رد» يرجّعه جديد (مو تعارض)
	e.Must(omarTok, 200, "POST", "/api/v1/bookings/"+id2+"/wait", map[string]any{"reason": "ما يرد"})
	cW := cust("حسن علي كاظم جواد", "07801234599")
	idW := book(201, map[string]any{"customerId": cW, "kindId": kind, "services": lines(cam, 1)}, "حجز ثالث")["id"].(string)
	confirm(idW, 200, apptest.Day(1), "10:00", t1, nil, "ياخذ وقت الحجز اللي بالانتظار")
	e.Must(omarTok, 200, "POST", "/api/v1/bookings/"+id2+"/replied", map[string]any{})
	if d := e.Must(omarTok, 200, "GET", "/api/v1/bookings/"+id2, nil); d["status"] != "new" {
		t.Errorf("TestRule_3_2_RepliedRechecksCrew: %v", d["status"])
	}
	// مراجعة 12-04: الإلغاء يسحب طلب التأجيل المفتوح
	if c, out := e.Call(omarTok, "POST", "/api/v1/bookings/"+idW+"/postpone", map[string]any{"date": apptest.Day(12), "start": "13:00", "reason": "الزبون مسافر"}); c != 200 || out["result"] != "pending" {
		t.Fatalf("طلب تأجيل: %d %v", c, out)
	}
	e.Must(omarTok, 200, "POST", "/api/v1/bookings/"+idW+"/cancel", map[string]any{"reason": "الزبون لغاه"})
	var rq, wq string
	e.DB.QueryRow(`SELECT r.status, w.status FROM booking_requests r JOIN workflow_requests w ON w.id = r.workflow_id WHERE r.booking_id = $1`, idW).Scan(&rq, &wq)
	if rq != "withdrawn" || wq != "withdrawn" {
		t.Errorf("TestRule_6_1_CancelWithdrawsRequest: %s %s", rq, wq)
	}

	// ── ٦.١ الإلغاء بسبب، ما يرجع، والكادر يتبلّغ ──
	e.Expect(omarTok, 400, "POST", "/api/v1/bookings/"+id2+"/cancel", map[string]any{}, "إلغاء بلا سبب")
	e.Must(omarTok, 200, "POST", "/api/v1/bookings/"+id2+"/cancel", map[string]any{"reason": "الزبون غيّر رأيه"})
	e.Expect(omarTok, 400, "POST", "/api/v1/bookings/"+id2+"/cancel", map[string]any{"reason": "مرة ثانية"}, "TestRule_6_1_CancelledStaysCancelled")
	e.Expect(omarTok, 400, "POST", "/api/v1/bookings/"+id2+"/replied", map[string]any{}, "الملغي يرجع")
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND title LIKE 'انلغى%غيّر رأيه'`, t1).Scan(&n)
	if n != 1 {
		t.Error("TestRule_6_1_CrewNotifiedOnCancel")
	}

	// ── ٢.٨ الرجعات: النظام يقترح والمسجل يأكد مرة وحدة ──
	gpsOther := map[string]any{"customerId": c1, "kindId": kind, "services": lines(gps, 1), "deviceCount": 1, "vehicleType": "صالون",
		"address": map[string]string{"text": "البيت الثاني"}}
	b3 := book(201, gpsOther, "حجز ثاني لنفس الزبون والخدمة")
	id3 := b3["id"].(string)
	if rs := b3["possibleReturns"].([]any); len(rs) != 1 || rs[0].(map[string]any)["id"] != id1 {
		t.Fatalf("TestRule_2_8_ReturnSuggested: %v", rs)
	}
	e.Expect(omarTok, 400, "POST", "/api/v1/bookings/"+id3+"/return", map[string]any{"of": id2}, "رجعة على حجز مو من المحتملات")
	e.Must(omarTok, 200, "POST", "/api/v1/bookings/"+id3+"/return", map[string]any{"of": id1})
	e.Expect(omarTok, 400, "POST", "/api/v1/bookings/"+id3+"/return", map[string]any{}, "TestRule_2_8_DecidedOnce")
	if d := e.Must(omarTok, 200, "GET", "/api/v1/bookings/"+id3, nil); d["returnOf"] != "BK-000001" {
		t.Errorf("الرجعة تنربط بالأول: %v", d["returnOf"])
	}

	// ── ٦.٢ المكرر بموافقة: يتلغى ويرتبط بالأصلي ──
	e.Expect(omarTok, 400, "POST", "/api/v1/bookings/"+id3+"/duplicate", map[string]any{"original": id2, "reason": "نفسه"}, "زبون ثاني مو تكرار")
	e.Expect(omarTok, 400, "POST", "/api/v1/bookings/"+id3+"/duplicate", map[string]any{"original": id3, "reason": "نفسه"}, "مكرر من نفسه")
	e.Must(omarTok, 201, "POST", "/api/v1/bookings/"+id3+"/duplicate", map[string]any{"original": id1, "reason": "انسجل مرتين بالتلفون"})
	if d := e.Must(omarTok, 200, "GET", "/api/v1/bookings/"+id3, nil); d["status"] != "new" {
		t.Errorf("قبل الموافقة يبقى: %v", d["status"])
	}
	if ts := e.Must(aliTok, 200, "GET", "/api/v1/me/approvals/tasks", nil)["list"].([]any); len(ts) != 0 {
		t.Errorf("TestRule_6_2_DuplicatePathIsMonitoring: «مكرر» راح لرئيس الحجوزات: %v", ts)
	}
	decideFirst(monaTok, "approve")
	if d := e.Must(omarTok, 200, "GET", "/api/v1/bookings/"+id3, nil); d["status"] != "cancelled" || d["duplicateOf"] != "BK-000001" {
		t.Errorf("TestRule_6_2_DuplicateLinkedOnApproval: %v %v", d["status"], d["duplicateOf"])
	}

	// ── ٢.٣ البند المضاف بعدين ينحسب بسعر يوم الإضافة ──
	it := ""
	e.DB.QueryRow(`SELECT i.id FROM service_price_items i JOIN services s ON s.id = i.service_id WHERE s.code = 'cctv'`).Scan(&it)
	if _, err := sv.SetPrice(ctx, own, it, services.PriceIn{Params: services.Params{Amount: 45000}, From: apptest.Day(1), Reason: "سعر باجر"}); err != nil {
		t.Fatal(err)
	}
	bk.Now = func() time.Time { return time.Now().AddDate(0, 0, 1) }
	e.Must(omarTok, 200, "POST", "/api/v1/bookings/"+id1+"/lines", map[string]any{"serviceId": cam, "lines": []map[string]any{{"item": "install", "qty": 1}}})
	bk.Now = time.Now
	if d := e.Must(omarTok, 200, "GET", "/api/v1/bookings/"+id1, nil); d["total"].(float64) != 50000+45000 {
		t.Errorf("TestRule_2_3_LaterLinesAtChangeDayPrice: %v", d["total"])
	}
	lineID := e.Must(omarTok, 200, "GET", "/api/v1/bookings/"+id1, nil)["lines"].([]any)[1].(map[string]any)["id"].(string)
	e.Must(omarTok, 200, "POST", "/api/v1/bookings/lines/"+lineID+"/remove", map[string]any{"reason": "الزبون ما يريد كاميرات"})
	if d := e.Must(omarTok, 200, "GET", "/api/v1/bookings/"+id1, nil); d["total"].(float64) != 50000 {
		t.Errorf("شيل البند يرجّع المجموع: %v", d["total"])
	}

	// ── ١.٣ القصة والسجل ──
	d = e.Must(omarTok, 200, "GET", "/api/v1/bookings/"+id1, nil)
	kinds := []string{}
	for _, ev := range d["events"].([]any) {
		kinds = append(kinds, ev.(map[string]any)["kind"].(string))
	}
	if got := strings.Join(kinds, ","); got != "created,status,crew,postpone,postpone_requested,postpone,lines_added,line_removed" {
		t.Errorf("TestRule_1_3_StoryLogged: %s", got)
	}
	if l := e.Must(omarTok, 200, "GET", "/api/v1/bookings?status=cancelled", nil)["list"].([]any); len(l) != 3 { // ويا حجز سحب الطلب (مراجعة 12-04)
		t.Errorf("القائمة بالحالة: %d", len(l))
	}
	if l := e.Must(omarTok, 200, "GET", "/api/v1/bookings?q=07701234567", nil)["list"].([]any); len(l) != 2 {
		t.Errorf("البحث بالهاتف: %d", len(l))
	}
	// ── CUSTOMERS ٢.٤ ملف الزبون: سجل حجوزاته (بلا فلوس)، والمفتوح قبل تسجيل حجز ثاني ──
	var all, open int
	e.DB.QueryRow(`SELECT count(*), count(*) FILTER (WHERE status IN ('new','waiting','confirmed','in_progress')) FROM bookings WHERE customer_id = $1`, c1).Scan(&all, &open)
	h := e.Must(O, 200, "GET", "/api/v1/customers/"+c1+"/bookings", nil)["list"].([]any)
	if len(h) != all || all == 0 {
		t.Errorf("TestRule_CUST_2_4_History: %d ≠ %d", len(h), all)
	}
	if _, money := h[0].(map[string]any)["total"]; money {
		t.Error("TestRule_CUST_2_4_NoMoney")
	}
	if l := e.Must(omarTok, 200, "GET", "/api/v1/bookings-open/"+c1, nil)["list"].([]any); len(l) != open {
		t.Errorf("TestRule_2_OpenBeforeNew: %d ≠ %d", len(l), open)
	}
	e.Expect(t1Tok, 404, "GET", "/api/v1/customers/"+c1+"/bookings", nil, "الفني ما يشوف ملف الزبون")
	e.Expect(t1Tok, 404, "GET", "/api/v1/bookings-open/"+c1, nil, "الفني ما يسجل")
	e.Expect(O, 404, "GET", "/api/v1/customers/00000000-0000-0000-0000-000000000000/bookings", nil, "زبون مو موجود")
	// المدموج بيه يطلع ويا الأصلي
	c3 := cust("أحمد علي حسين النسخة", "07901234567")
	book(201, map[string]any{"customerId": c3, "kindId": kind, "services": lines(cam, 1)}, "حجز للنسخة")
	if _, err := e.DB.Exec(`UPDATE customers SET merged_into = $1 WHERE id = $2`, c1, c3); err != nil {
		t.Fatal(err)
	}
	if h2 := e.Must(O, 200, "GET", "/api/v1/customers/"+c1+"/bookings", nil)["list"].([]any); len(h2) != all+1 {
		t.Errorf("TestRule_CUST_2_4_MergedIncluded: %d", len(h2))
	}

	e.DB.QueryRow(`SELECT count(*) FROM audit_log WHERE target_type = 'booking'`).Scan(&n)
	if n < 15 {
		t.Errorf("كل تغيير بالسجل: %d", n)
	}
}
