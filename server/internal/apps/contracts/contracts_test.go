package contracts_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"alamani/internal/apps/bookings"
	"alamani/internal/apps/contracts"
	"alamani/internal/apps/customers"
	"alamani/internal/apps/files"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/services"
	"alamani/internal/apps/settings"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// rules/MAINTENANCE.md — عقود الصيانة الدورية.
func TestContracts(t *testing.T) {
	now := time.Now()
	var cs *contracts.Service
	var sv *services.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		notifications.Mount(rt, notifications.NewService(e.DB))
		st := &settings.Service{DB: e.DB}
		settings.Mount(rt, st)
		cu := customers.New(e.DB, wf)
		customers.Mount(rt, cu)
		sv = services.New(e.DB)
		bk := bookings.New(e.DB, wf, files.New(e.DB, t.TempDir()))
		bookings.Mount(rt, bk)
		cs = contracts.New(e.DB, bk, sv, cu, st)
		cs.Now = func() time.Time { return now }
		contracts.Mount(rt, cs)
	})
	O, ctx := e.Owner, context.Background()
	u := e.Unit("bookings")
	pos := func(kind, code string) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": u["bookings"], "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": 10, "allowsMultiple": true})["id"].(string)
	}
	mgrPos, coordPos, techPos := pos("employee", "con_mgr"), pos("coordinator", "coord"), pos("technician", "tech")
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": mgrPos, "roleId": role("con", "contracts.view", "contracts.manage"), "scope": "unit"})
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": coordPos, "roleId": role("crd", "bookings.view", "bookings.coordinate", "contracts.view"), "scope": "unit"})
	mona, monaTok := e.Staff("mona", "منى")
	omar, omarTok := e.Staff("omar", "عمر")
	tech, techTok := e.Staff("tech", "فني")
	for acc, p := range map[string]string{mona: mgrPos, omar: coordPos, tech: techPos} {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}

	kind := e.Must(O, 201, "POST", "/api/v1/settings/manage/booking_kinds", map[string]any{"code": "maint", "nameAr": "صيانة"})["id"].(string)
	own := e.OwnerActor()
	svc := func(code string, devices bool) string {
		id, err := sv.Create(ctx, own, services.SvcIn{Code: code, NameAr: "خدمة " + code, Category: "cctv", RequiresDevices: devices})
		if err != nil {
			t.Fatal(err)
		}
		it, err := sv.AddItem(ctx, own, id, services.ItemIn{Code: "visit", NameAr: "زيارة", Mode: "per_unit"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := sv.SetPrice(ctx, own, it, services.PriceIn{Params: services.Params{Amount: 40000}, From: apptest.Day(0), Reason: "سعر الاختبار"}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	cam, gps := svc("cctv", false), svc("gps", true)
	cust := func(name, phone string) string {
		return e.Must(O, 201, "POST", "/api/v1/customers", map[string]any{"kind": "person", "name": name, "phone": phone, "address": map[string]string{"text": "قرب الجامع"}})["id"].(string)
	}
	c1, c2 := cust("أحمد علي حسين كاظم", "07701234567"), cust("سعد محمد جاسم علي", "07801234567")
	day := func(d int) string { return clock.Format(clock.Day(now).AddDate(0, 0, d)) } // بتوقيت بغداد مثل الخدمة (چان يطيح من 12 لـ3 الفجر)
	body := func(c, s string, every int, next string) map[string]any {
		return map[string]any{"customerId": c, "kindId": kind, "intervalMonths": every, "nextVisit": next,
			"services": []map[string]any{{"serviceId": s, "lines": []map[string]any{{"item": "visit", "qty": 1}}}}}
	}

	// ── ١ التسجيل بنفس فحوص الحجز ──
	e.Expect(techTok, 404, "POST", "/api/v1/contracts", body(c1, cam, 3, day(10)), "TestRule_4_ManageOnly: الفني يسجّل عقد")
	e.Expect(omarTok, 404, "POST", "/api/v1/contracts", body(c1, cam, 3, day(10)), "TestRule_4_ManageOnly: المنسّق يشوف بس")
	e.Expect(monaTok, 400, "POST", "/api/v1/contracts", body(c1, cam, 0, day(10)), "TestRule_1_2_Interval: كل 0 شهر")
	e.Expect(monaTok, 400, "POST", "/api/v1/contracts", body(c1, cam, 25, day(10)), "TestRule_1_2_Interval: كل 25 شهر")
	e.Expect(monaTok, 400, "POST", "/api/v1/contracts", body(c1, cam, 3, day(-1)), "TestRule_1_2_NextFromToday: موعد فات")
	bad := body(c1, cam, 3, day(10))
	bad["services"] = []map[string]any{{"serviceId": cam, "lines": []map[string]any{{"item": "nope", "qty": 1}}}}
	e.Expect(monaTok, 400, "POST", "/api/v1/contracts", bad, "TestRule_1_1_SameChecks: بند مو موجود")
	e.Expect(monaTok, 400, "POST", "/api/v1/contracts", body(c1, gps, 3, day(10)), "TestRule_1_1_SameChecks: خدمة تحتاج أجهزة")
	k1 := e.Must(monaTok, 201, "POST", "/api/v1/contracts", body(c1, cam, 3, day(10)))["id"].(string)
	got := e.Must(omarTok, 200, "GET", "/api/v1/contracts/"+k1, nil)
	if got["code"] != "CON-00001" || got["nextVisit"] != day(10) || got["opensOn"] != day(3) || got["serviceNames"] != "خدمة cctv" {
		t.Errorf("العقد: %v", got)
	}
	e.Expect(techTok, 404, "GET", "/api/v1/contracts", nil, "الفني يشوف العقود")
	e.Expect(omarTok, 404, "GET", "/api/v1/contracts-options", nil, "TestRule_4_ManageOnly: الخيارات للي يسجّل بس")

	sweep := func() contracts.SweepResult {
		t.Helper()
		r, err := cs.Sweep(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	bookingsOf := func(c string) int {
		var n int
		e.DB.QueryRow(`SELECT count(*) FROM bookings WHERE customer_id = $1`, c).Scan(&n)
		return n
	}

	// ── ٢.١ قبل الموعد بأسبوع بالضبط، مو قبل ──
	if r := sweep(); r.Booked != 0 || bookingsOf(c1) != 0 {
		t.Errorf("TestRule_2_1_LeadWeek: قبل الأسبوع انفتح حجز: %+v", r)
	}
	now = now.AddDate(0, 0, 2) // الموعد بعد 8 أيام — بعد ما وصل
	if r := sweep(); r.Booked != 0 || bookingsOf(c1) != 0 {
		t.Errorf("TestRule_2_1_LeadWeek: قبل الموعد بـ8 أيام انفتح حجز: %+v", r)
	}
	now = now.AddDate(0, 0, 1) // الموعد بعد 7 أيام
	notesBefore := 0
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1`, omar).Scan(&notesBefore)
	// خادمين سوة: حجز واحد بس
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); cs.Sweep(ctx) }()
	}
	wg.Wait()
	if n := bookingsOf(c1); n != 1 {
		t.Fatalf("TestRule_2_1_OncePerVisit: %d حجز (المتوقع 1)", n)
	}
	var src, ref, notes, status string
	var total int64
	e.DB.QueryRow(`SELECT source, source_ref, notes, status, total FROM bookings WHERE customer_id = $1`, c1).Scan(&src, &ref, &notes, &status, &total)
	if src != "contract" || ref != "CON-00001" || status != "new" || total != 40000 || !strings.Contains(notes, day(7)) {
		t.Errorf("TestRule_2_1_Booking: %s %s %s %d «%s»", src, ref, status, total, notes)
	}
	var notesAfter int
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1`, omar).Scan(&notesAfter)
	if notesAfter <= notesBefore {
		t.Error("TestRule_2_2_CoordinatorsNotified: المنسّق ما تبلّغ بالحجز الجديد")
	}
	got = e.Must(monaTok, 200, "GET", "/api/v1/contracts/"+k1, nil)
	next := clock.Format(clock.Day(now).AddDate(0, 0, 7).AddDate(0, 3, 0))
	if got["nextVisit"] != next || len(got["visits"].([]any)) != 1 || got["last"].(map[string]any)["status"] != "booked" {
		t.Errorf("TestRule_2_1_Advance: الموعد الجاي %v (المتوقع %s) %v", got["nextVisit"], next, got["last"])
	}
	if sweep(); bookingsOf(c1) != 1 {
		t.Error("TestRule_2_1_OncePerVisit: الدورة الثانية فتحت حجز ثاني")
	}

	// ── ٢.٣ ما انفتح ← السبب ينكتب، ومسؤول العقود يتبلّغ، والموعد يتقدّم ──
	// (مراجعة الهجوم C3) ماسك contracts.manage بلا contracts.view يتبلّغ بلا رابط — الصفحة ما تفتحله
	mgrOnly := pos("employee", "con_mgr_only")
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": mgrOnly, "roleId": role("conm", "contracts.manage"), "scope": "unit"})
	lina, _ := e.Staff("lina", "لينا")
	e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": lina, "positionId": mgrOnly, "startDate": apptest.Day(0)})
	k2 := e.Must(monaTok, 201, "POST", "/api/v1/contracts", body(c2, cam, 1, day(2)))["id"].(string)
	e.DB.Exec(`UPDATE customers SET active = false, deactivated_at = now(), reason = 'زبون متوقف للاختبار' WHERE id = $1`, c2)
	if r := sweep(); r.Failed != 1 || bookingsOf(c2) != 0 {
		t.Errorf("TestRule_2_3_FailRecorded: %+v", r)
	}
	got = e.Must(monaTok, 200, "GET", "/api/v1/contracts/"+k2, nil)
	last := got["last"].(map[string]any)
	var monaNotes int
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND category = 'contract'`, mona).Scan(&monaNotes)
	if last["status"] != "failed" || last["error"] == nil || monaNotes != 1 {
		t.Errorf("TestRule_2_3_FailRecorded: %v · تبليغات المسؤول %d", last, monaNotes)
	}
	links := map[string]string{}
	for _, acc := range []string{mona, lina} {
		var l string
		e.DB.QueryRow(`SELECT COALESCE(link, '') FROM notifications WHERE account_id = $1 AND category = 'contract' ORDER BY created_at DESC LIMIT 1`, acc).Scan(&l)
		links[acc] = l
	}
	if links[mona] != "/admin/contracts?open="+k2 || links[lina] != "" {
		t.Errorf("TestFix_C3_ContractLinkNeedsView: منى %q · لينا (manage بس) %q", links[mona], links[lina])
	}
	e.DB.Exec(`UPDATE customers SET active = true, deactivated_at = NULL, reason = NULL WHERE id = $1`, c2)

	// ── ٣ الإيقاف بدل الحذف ──
	if _, err := e.DB.Exec(`DELETE FROM maintenance_contracts WHERE id = $1`, k2); err == nil {
		t.Error("TestRule_3_1_NoDelete: العقد انحذف")
	}
	e.Expect(monaTok, 400, "POST", "/api/v1/contracts/"+k2+"/stop", map[string]any{"reason": "لا"}, "إيقاف بلا سبب")
	e.Must(monaTok, 200, "POST", "/api/v1/contracts/"+k2+"/stop", map[string]any{"reason": "الزبون لغى العقد"})
	e.DB.Exec(`UPDATE maintenance_contracts SET next_visit = $2 WHERE id = $1`, k2, day(0))
	visits := func(k string) int {
		var n int
		e.DB.QueryRow(`SELECT count(*) FROM contract_visits WHERE contract_id = $1`, k).Scan(&n)
		return n
	}
	before := visits(k2)
	if sweep(); bookingsOf(c2) != 0 || visits(k2) != before {
		t.Error("TestRule_3_1_StoppedNoVisits: العقد الموقوف فتح زيارة أو حجز")
	}
	e.Expect(monaTok, 400, "PUT", "/api/v1/contracts/"+k2, body(c2, cam, 2, day(5)), "تعديل عقد موقوف")
	e.Expect(monaTok, 400, "POST", "/api/v1/contracts/"+k2+"/resume", map[string]any{"nextVisit": day(-1)}, "TestRule_3_2_ResumeFuture: موعد فات")
	e.Must(monaTok, 200, "POST", "/api/v1/contracts/"+k2+"/resume", map[string]any{"nextVisit": day(30)})

	// ── ١.٣ التعديل: الزبون ما يتغير ──
	e.Must(monaTok, 200, "PUT", "/api/v1/contracts/"+k2, body(c1, cam, 6, day(40)))
	got = e.Must(monaTok, 200, "GET", "/api/v1/contracts/"+k2, nil)
	if got["customerId"] != c2 || got["intervalMonths"].(float64) != 6 {
		t.Errorf("TestRule_1_3_EditKeepsCustomer: %v %v", got["customerId"], got["intervalMonths"])
	}
	if _, err := e.DB.Exec(`UPDATE contract_visits SET error = 'x' WHERE status <> 'pending'`); err == nil {
		t.Error("TestRule_2_4_VisitsFinal: الزيارة المحسومة تتعدل")
	}
}
