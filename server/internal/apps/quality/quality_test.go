package quality_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"alamani/internal/apps/customers"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/quality"
	"alamani/internal/apps/settings"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

func TestComplaints(t *testing.T) {
	now := time.Now()
	var qs *quality.Service
	var cs *customers.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		notifications.Mount(rt, notifications.NewService(e.DB))
		settings.Mount(rt, &settings.Service{DB: e.DB})
		qs = quality.New(e.DB)
		qs.Now = func() time.Time { return now }
		cs = customers.New(e.DB, wf)
		cs.Open = qs
		customers.Mount(rt, cs)
		quality.Mount(rt, qs)
	})
	O := e.Owner
	ctx := context.Background()

	u := e.Unit("quality", "bookings")
	pos := func(unit, kind, code string, rank int, multi bool) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": rank, "allowsMultiple": multi})["id"].(string)
	}
	qHead := pos(u["quality"], "unit_manager", "q_head", 60, false)
	qMember := pos(u["quality"], "employee", "q_member", 10, true)
	bTech := pos(u["bookings"], "technician", "b_tech", 10, true)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	team := role("q_team", "quality.view", "quality.handle")
	lead := role("q_lead", "quality.reassign", "quality.manage_settings")
	for _, p := range []string{qHead, qMember} {
		e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": p, "roleId": team, "scope": "unit"})
	}
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": qHead, "roleId": lead, "scope": "unit"})

	hana, hanaTok := e.Staff("hana", "هناء") // رئيسة الجودة
	sami, samiTok := e.Staff("sami", "سامي")
	rana, ranaTok := e.Staff("rana", "رنا")
	omar, omarTok := e.Staff("omar", "عمر") // فني — أي موظف يسجل
	for acc, p := range map[string]string{hana: qHead, sami: qMember, rana: qMember, omar: bTech} {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}
	cust := func(name, phone string) string {
		return e.Must(O, 201, "POST", "/api/v1/customers", map[string]any{"kind": "person", "name": name, "phone": phone})["id"].(string)
	}
	c1 := cust("أحمد علي حسين كاظم", "07701111111")
	c2 := cust("زيد علي حسين كاظم", "07702222222")
	vipC := cust("سعد علي حسين كاظم", "07703333333")
	e.DB.Exec(`UPDATE customers SET vip = true, vip_title = 'محافظ' WHERE id = $1`, vipC)
	cat := e.Must(O, 201, "POST", "/api/v1/settings/manage/complaint_types", map[string]any{"code": "late", "nameAr": "تأخير الكادر"})["id"].(string)

	report := func(tok string, want int, body map[string]any, why string) string {
		t.Helper()
		code, out := e.Call(tok, "POST", "/api/v1/me/complaints", body)
		if code != want {
			t.Fatalf("%s: %d (المتوقع %d) %v", why, code, want, out)
		}
		id, _ := out["id"].(string)
		return id
	}
	get := func(id string) map[string]any { return e.Must(hanaTok, 200, "GET", "/api/v1/complaints/"+id, nil) }
	ownerNotes := func() int {
		var n int
		e.DB.QueryRow(`SELECT count(*) FROM notifications n JOIN accounts a ON a.id = n.account_id WHERE a.is_owner AND n.category = 'complaint'`).Scan(&n)
		return n
	}

	// ── ٥.١ أي موظف يسجل، الزبون إجباري، والوصف ──
	report(omarTok, 400, map[string]any{"customerId": c1, "description": "قصير"[:0]}, "بلا وصف")
	report(omarTok, 400, map[string]any{"description": "الكادر تأخر ساعتين"}, "بلا زبون")
	report(omarTok, 400, map[string]any{"customerId": c1, "categoryId": "00000000-0000-0000-0000-000000000000", "description": "الكادر تأخر ساعتين"}, "نوع مو من القائمة")
	// بلا وحدة جودة بالإعدادات: ماكو مكلّف، والمالك يتبلّغ
	early := report(omarTok, 201, map[string]any{"customerId": c1, "description": "الكادر تأخر ساعتين"}, "قبل الإعدادات")
	if get(early)["assigneeId"] != nil || ownerNotes() != 1 {
		t.Error("بلا وحدة جودة: لازم بلا مكلّف والمالك يتبلّغ")
	}

	// ── الإعدادات (٦.١) ──
	e.Expect(samiTok, 404, "PUT", "/api/v1/quality/settings", map[string]any{}, "العضو يغيّر الإعدادات")
	e.Expect(hanaTok, 400, "PUT", "/api/v1/quality/settings", map[string]any{"unitId": u["quality"], "contactHours": 0, "resolveDays": 3, "vipHours": 24, "followupHours": 24}, "مهلة صفر")
	e.Must(hanaTok, 200, "PUT", "/api/v1/quality/settings", map[string]any{"unitId": u["quality"], "contactHours": 2, "resolveDays": 3, "vipHours": 24, "followupHours": 24})

	// ── ٥.٣ التكليف التلقائي للأقل حملاً ──
	k1 := report(omarTok, 201, map[string]any{"customerId": c1, "categoryId": cat, "bookingRef": "BK-1", "description": "الكادر تأخر ساعتين", "employeeId": omar}, "شكوى 1")
	k2 := report(omarTok, 201, map[string]any{"customerId": c2, "description": "الكاميرا ما تشتغل بالليل"}, "شكوى 2")
	k3 := report(omarTok, 201, map[string]any{"customerId": c2, "description": "ما ردوا عالتلفون"}, "شكوى 3")
	load := map[string]int{}
	for _, k := range []string{k1, k2, k3} {
		load[get(k)["assigneeId"].(string)]++
	}
	if len(load) != 3 || load[hana] != 1 || load[sami] != 1 || load[rana] != 1 {
		t.Errorf("التوزيع على الأقل حملاً (3 بالوحدة، كل واحد وحدة): %v", load)
	}
	if c := get(k1); c["status"] != "new" || c["category"] != "تأخير الكادر" || c["employeeConfirmed"] != false {
		t.Errorf("الشكوى الجديدة: %v", c)
	}

	// ── ٤.٢/٦.٣ VIP: تطلع فوق، مهلة 24 ساعة، والمالك يتبلّغ فوري ──
	before := ownerNotes()
	kv := report(omarTok, 201, map[string]any{"customerId": vipC, "description": "الجهاز طفى"}, "شكوى VIP")
	cv := get(kv)
	if cv["vip"] != true || ownerNotes() != before+1 {
		t.Errorf("VIP: %v", cv["vip"])
	}
	due, _ := time.Parse(time.RFC3339Nano, cv["resolveDue"].(string))
	if d := due.Sub(now); d < 23*time.Hour || d > 25*time.Hour {
		t.Errorf("مهلة VIP 24 ساعة: %v", d)
	}
	if l := e.Must(hanaTok, 200, "GET", "/api/v1/complaints?status=open", nil)["list"].([]any); l[0].(map[string]any)["id"] != kv {
		t.Error("الـVIP لازم تطلع فوق")
	}

	// ── ٥.٢ الحالات: المكلّف بس يشتغل ──
	who := map[string]string{hana: hanaTok, sami: samiTok, rana: ranaTok}
	act := func(id string, tok string, want int, step, note, why string) {
		t.Helper()
		e.Expect(tok, want, "POST", "/api/v1/complaints/"+id+"/act", map[string]string{"step": step, "note": note}, why)
	}
	a1 := who[get(k1)["assigneeId"].(string)]
	notA1 := samiTok
	if a1 == samiTok {
		notA1 = ranaTok
	}
	act(k1, notA1, 404, "contact", "اتصلت", "غير المكلّف")
	act(k1, omarTok, 404, "contact", "اتصلت", "بلا صلاحية")
	act(k1, a1, 400, "contact", "", "بلا ملاحظة")
	act(k1, a1, 400, "handled", "حلّيتها", "تمت المعالجة قبل الاتصال")
	act(k1, a1, 400, "close", "راضي", "إغلاق قبل المعالجة")
	act(k1, a1, 200, "contact", "اتصلت بالزبون، اعتذرنا وحددنا موعد", "أول اتصال")
	act(k1, a1, 200, "handled", "الكادر رجع وصلّح", "تمت المعالجة")
	act(k1, a1, 200, "reopen", "الزبون گال بعدها", "الزبون مو راضي")
	act(k1, a1, 200, "handled", "انحلت فعلاً", "تمت مرة ثانية")
	act(k1, a1, 200, "close", "اتصلت وتأكدت إنه راضي", "إغلاق")
	// المغلقة ما تتغير — والمكلّف بيها ينگله «مغلقة» صريح (400) مو «مو موجودة» (404)؛ الغريب يبقى 404
	if code, out := e.Call(a1, "POST", "/api/v1/complaints/"+k1+"/act", map[string]string{"step": "note", "note": "بعد الإغلاق"}); code != 400 || !strings.Contains(fmt.Sprint(out["error"]), "مغلقة") {
		t.Errorf("TestAccept_ClosedComplaintMessage: %d %v", code, out)
	}
	act(k1, notA1, 404, "note", "بعد الإغلاق", "غير المكلّف بالمغلقة")
	if c := get(k1); c["status"] != "closed" || c["closeKind"] != "satisfied" || len(c["events"].([]any)) < 7 {
		t.Errorf("بعد الإغلاق: %v", c["status"])
	}
	a2 := who[get(k2)["assigneeId"].(string)]
	act(k2, a2, 200, "no_answer", "اتصلت 3 مرات", "سدّها — الزبون ما يرد")
	if c := get(k2); c["closeKind"] != "no_answer" {
		t.Error("سدّها")
	}

	// ── ٥.٥ الموظف المسبّب: دليل بس، والتأكيد يحتاج موظف ──
	a3 := who[get(k3)["assigneeId"].(string)]
	e.Expect(a3, 400, "POST", "/api/v1/complaints/"+k3+"/employee", map[string]any{"confirmed": true, "note": "تأكد"}, "تأكيد بلا موظف")
	e.Must(a3, 200, "POST", "/api/v1/complaints/"+k3+"/employee", map[string]any{"employeeId": omar, "confirmed": true, "note": "سجل المكالمات يبين ما رد"})
	if c := get(k3); c["employeeConfirmed"] != true || c["employee"] != "عمر" {
		t.Error("ربط الموظف")
	}

	// ── ٥.٥ «والموظف يگدر يعترض»: يتبلّغ، يشوف الشكوى والدليل بلا الزبون، يعترض مرة، ورئيسة الجودة تحسم ──
	nots := func(acc, like string) int {
		var n int
		e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND title LIKE $2`, acc, like).Scan(&n)
		return n
	}
	if nots(omar, "%انربطت بيك%") != 1 {
		t.Error("TestRule_5_5_EmployeeNotified")
	}
	onMe := e.Must(omarTok, 200, "GET", "/api/v1/me/complaints/on-me", nil)["list"].([]any)
	if len(onMe) != 1 || onMe[0].(map[string]any)["evidence"] != "سجل المكالمات يبين ما رد" || onMe[0].(map[string]any)["customerName"] != nil || onMe[0].(map[string]any)["objection"] != nil {
		t.Fatalf("TestRule_5_5_OnMe (الدليل بلا الزبون): %v", onMe)
	}
	if l := e.Must(samiTok, 200, "GET", "/api/v1/me/complaints/on-me", nil)["list"].([]any); len(l) != 0 {
		t.Error("كل واحد يشوف اللي عليه بس")
	}
	e.Expect(samiTok, 404, "POST", "/api/v1/me/complaints/"+k3+"/object", map[string]any{"reason": "مو آني"}, "اعتراض على شكوى مو عليه")
	e.Expect(omarTok, 400, "POST", "/api/v1/me/complaints/"+k3+"/object", map[string]any{"reason": "لا"}, "بلا سبب")
	e.Must(omarTok, 200, "POST", "/api/v1/me/complaints/"+k3+"/object", map[string]any{"reason": "الزبون غيّر الموعد بنفسه — عندي رسالته"})
	e.Expect(omarTok, 400, "POST", "/api/v1/me/complaints/"+k3+"/object", map[string]any{"reason": "مرة ثانية"}, "TestRule_5_5_ObjectOnce")
	if nots(hana, "%اعتراض على ربط%") != 1 {
		t.Error("TestRule_5_5_ObjectionToQualityHead")
	}
	objs := get(k3)["objections"].([]any)
	oid := objs[0].(map[string]any)["id"].(string)
	e.Expect(samiTok, 404, "POST", "/api/v1/complaints/"+k3+"/objections/"+oid, map[string]any{"accept": true, "note": "تمام"}, "الحسم لرئيسة الجودة")
	e.Expect(hanaTok, 400, "POST", "/api/v1/complaints/"+k3+"/objections/"+oid, map[string]any{"accept": true}, "الحسم بسبب")
	e.Must(hanaTok, 200, "POST", "/api/v1/complaints/"+k3+"/objections/"+oid, map[string]any{"accept": true, "note": "الرسالة تثبت الزبون غيّر الموعد"})
	e.Expect(hanaTok, 400, "POST", "/api/v1/complaints/"+k3+"/objections/"+oid, map[string]any{"accept": false, "note": "رجعت"}, "المحسوم ما يتغير")
	if o := e.Must(omarTok, 200, "GET", "/api/v1/me/complaints/on-me", nil)["list"].([]any)[0].(map[string]any)["objection"].(map[string]any); o["status"] != "accepted" || nots(omar, "%انقبل اعتراضك%") != 1 {
		t.Errorf("TestRule_5_5_ObjectionDecided: %v", o)
	}
	if c := get(k3); c["employeeId"] != nil || c["employeeConfirmed"] != false {
		t.Errorf("TestRule_5_5_AcceptRemovesLink: %v %v", c["employeeId"], c["employeeConfirmed"])
	}
	e.Expect(a3, 400, "POST", "/api/v1/complaints/"+k3+"/employee", map[string]any{"employeeId": omar, "confirmed": true, "note": "رجعته"}, "TestRule_5_5_AcceptedNotRelinked")
	if _, err := e.DB.Exec(`UPDATE complaint_objections SET reason = 'غيرته'`); err == nil {
		t.Error("الاعتراض ما يتعدل")
	}

	// ── التبديل: رئيسة الجودة بس، ولواحد بوحدة الجودة ──
	e.Expect(samiTok, 404, "POST", "/api/v1/complaints/"+k3+"/assign", map[string]string{"to": sami, "reason": "آخذها"}, "العضو يبدّل")
	e.Expect(hanaTok, 400, "POST", "/api/v1/complaints/"+k3+"/assign", map[string]string{"to": omar, "reason": "لعمر"}, "لواحد برّا الجودة")
	e.Expect(hanaTok, 400, "POST", "/api/v1/complaints/"+k3+"/assign", map[string]string{"to": sami}, "بلا سبب")
	to := hana
	if get(k3)["assigneeId"] == hana {
		to = sami
	}
	e.Must(hanaTok, 200, "POST", "/api/v1/complaints/"+k3+"/assign", map[string]string{"to": to, "reason": "توزيع الحمل"})
	if get(k3)["assigneeId"] != to {
		t.Error("التبديل")
	}

	// ── فلاتر: نوع المشكلة، الموظف المسبّب، التاريخ ──
	count := func(qs string) int {
		return len(e.Must(hanaTok, 200, "GET", "/api/v1/complaints?status="+qs, nil)["list"].([]any))
	}
	var byCat, byEmp, total int
	e.DB.QueryRow(`SELECT count(*) FILTER (WHERE category_id = $1), count(*) FILTER (WHERE employee_id = $2), count(*) FROM complaints`, cat, omar).Scan(&byCat, &byEmp, &total)
	if got := count("&category=" + cat); got != byCat || byCat == 0 || byCat == total {
		t.Errorf("TestFilter_Category: %d ≠ %d (من %d)", got, byCat, total)
	}
	if got := count("&employee=" + omar); got != byEmp || byEmp == 0 {
		t.Errorf("TestFilter_Employee: %d ≠ %d", got, byEmp)
	}
	if count("&from="+apptest.Day(1)) != 0 || count("&from="+apptest.Day(0)+"&to="+apptest.Day(0)) != total {
		t.Error("TestFilter_DateRange (بتوقيت بغداد)")
	}
	e.Expect(hanaTok, 400, "GET", "/api/v1/complaints?from=أمس", nil, "تاريخ غلط")
	e.Expect(hanaTok, 400, "GET", "/api/v1/complaints?from="+apptest.Day(1)+"&to="+apptest.Day(0), nil, "من بعد لـ")
	opts := e.Must(hanaTok, 200, "GET", "/api/v1/complaints-filters", nil)
	if len(opts["categories"].([]any)) == 0 || len(opts["employees"].([]any)) != 1 {
		t.Errorf("TestFilter_Options: الموظفين المربوطين بشكوى بس — %v", opts["employees"])
	}

	// ── ٦.٥ المتأخر: يبين، وينبلغ مرة وحدة ──
	now = now.Add(3 * time.Hour)
	if l := e.Must(hanaTok, 200, "GET", "/api/v1/complaints?overdue=1", nil)["list"].([]any); len(l) < 2 {
		t.Errorf("بعد 3 ساعات الجديدة متأخرة عن الاتصال: %d", len(l))
	}
	n1, err := qs.Sweep(ctx)
	if err != nil || n1 < 2 {
		t.Errorf("الفاحص: %d %v", n1, err)
	}
	// TestAccept_OrphanAssigned (٥.٣): اللي انسجلت قبل وحدة الجودة ما تبقى «بلا مكلّف» — الشغل الدوري يوزعها ويبلّغ المكلّف
	if c := get(early); c["assigneeId"] == nil {
		t.Error("TestAccept_OrphanAssigned: الشكوى اللي قبل الإعدادات بقت بلا مكلّف بعد الشغل الدوري")
	} else {
		var nn int
		e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND link = $2`, c["assigneeId"], "/admin/complaints?open="+early).Scan(&nn)
		var ev int
		e.DB.QueryRow(`SELECT count(*) FROM complaint_events WHERE complaint_id = $1 AND event = 'assigned' AND actor_id IS NULL`, early).Scan(&ev)
		if nn == 0 || ev != 1 {
			t.Errorf("TestAccept_OrphanAssigned: تبليغ المكلّف %d، حدث التكليف %d", nn, ev)
		}
	}
	if n2, _ := qs.Sweep(ctx); n2 != 0 {
		t.Error("المتأخر انبلغ مرتين")
	}
	now = now.Add(24 * time.Hour)
	if n3, _ := qs.Sweep(ctx); n3 < 1 {
		t.Error("الـVIP بعد 24 ساعة لازم ينبلغ إنه ما انحل")
	}

	// ── ٥.٦ الزبون اللي عنده شكوى مفتوحة يطلع أول ويا العدد ──
	page, err := cs.Search(ctx, "", false, 0)
	if err != nil || len(page.List) == 0 || page.Open[page.List[0].ID] == 0 {
		t.Errorf("صاحب الشكوى المفتوحة أول: %v %v", page.Open, err)
	}

	// ── المسجّل يتابع اللي سجلها (بلا الموظف المسبّب) ──
	mine := e.Must(omarTok, 200, "GET", "/api/v1/me/complaints", nil)["list"].([]any)
	if len(mine) != 5 { // قبل الإعدادات + 3 + VIP
		t.Errorf("عمر سجّل 5: %d", len(mine))
	}
	for _, x := range mine {
		if x.(map[string]any)["employee"] != nil {
			t.Error("المسجّل ما يشوف الموظف المسبّب")
		}
	}
	e.Expect(omarTok, 404, "GET", "/api/v1/complaints", nil, "عمر يشوف كل الشكاوى")

	// ── اختيارات الشاشات ──
	if l := e.Must(omarTok, 200, "GET", "/api/v1/me/complaints/customers?q=أحمد", nil)["list"].([]any); len(l) != 1 || l[0].(map[string]any)["label"] != "CUST-00001 — أحمد علي حسين كاظم (…1111)" {
		t.Errorf("بحث المسجّل عن الزبون (كود واسم وآخر 4 أرقام بس): %v", l)
	}
	if l := e.Must(samiTok, 200, "GET", "/api/v1/quality/staff", nil)["list"].([]any); len(l) != 4 {
		t.Errorf("الموظفين: %d", len(l))
	}
	e.Expect(samiTok, 404, "GET", "/api/v1/quality/units", nil, "العضو يشوف الوحدات للإعدادات")

	// ── القاعدة ──
	for _, q := range []string{
		`DELETE FROM complaints`,
		`UPDATE complaints SET status = 'new' WHERE id = '` + k1 + `'`,
		`UPDATE complaints SET description = 'تغيير' WHERE id = '` + k3 + `'`,
		`DELETE FROM complaint_events`,
		`UPDATE complaint_events SET note = 'x'`,
		`DELETE FROM quality_settings`,
	} {
		if _, err := e.DB.Exec(q); err == nil {
			t.Errorf("القاعدة قبلت: %s", q)
		}
	}
	// الرفض: الربط يبقى، والموظف يتبلّغ بالسبب
	k4 := report(omarTok, 201, map[string]any{"customerId": c1, "categoryId": cat, "description": "الكادر وصل متأخر ساعة"}, "شكوى 4")
	e.Must(who[get(k4)["assigneeId"].(string)], 200, "POST", "/api/v1/complaints/"+k4+"/employee", map[string]any{"employeeId": omar, "confirmed": true, "note": "الكادر تأخر بسجل المراحل"})
	e.Must(omarTok, 200, "POST", "/api/v1/me/complaints/"+k4+"/object", map[string]any{"reason": "الزحمة سدت الطريق — ما بيدي"})
	o4 := get(k4)["objections"].([]any)[0].(map[string]any)["id"].(string)
	e.Must(hanaTok, 200, "POST", "/api/v1/complaints/"+k4+"/objections/"+o4, map[string]any{"accept": false, "note": "المراحل تبين انطلق متأخر"})
	if c := get(k4); c["employeeConfirmed"] != true || nots(omar, "%انرفض اعتراضك%") != 1 {
		t.Errorf("TestRule_5_5_RejectKeepsLink: %v", c["employeeConfirmed"])
	}
}
