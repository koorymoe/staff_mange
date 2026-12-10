package projects_test

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"alamani/internal/apps/bookings"
	"alamani/internal/apps/files"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/projects"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

func TestProjects(t *testing.T) {
	var ps *projects.Service
	var bk *bookings.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		notifications.Mount(rt, notifications.NewService(e.DB))
		fs := files.New(e.DB, t.TempDir())
		bk = bookings.New(e.DB, wf, fs)
		ps = projects.New(e.DB, wf, e.Eng, fs)
		bk.ToProjects = ps.Inbound
		projects.Mount(rt, ps)
	})
	O, ctx := e.Owner, context.Background()

	// ── الهيكل: الهندسية (مدير) ← إدارة المشاريع (رئيس + عضوين) · الحسابات (محاسب) ──
	u := e.Unit("eng", "eng_projects", "admin_accounts")
	pos := func(unit, kind, code string, rank int) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": rank, "allowsMultiple": true})["id"].(string)
	}
	engPos, headPos := pos(u["eng"], "unit_manager", "eng_head", 70), pos(u["eng_projects"], "unit_manager", "prj_head", 60)
	memPos, accPos := pos(u["eng_projects"], "employee", "prj_member", 10), pos(u["admin_accounts"], "employee", "accountant", 10)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	for p, r := range map[string]string{headPos: role("prj_all", "projects.own", "projects.all"), memPos: role("prj_own", "projects.own"), accPos: role("acc", "projects.confirm_payments")} {
		e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": p, "roleId": r, "scope": "unit"})
	}
	assign := func(acc, p string) {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}
	engHead, engTok := e.Staff("eng", "مدير الهندسية")
	head, headTok := e.Staff("head", "رئيس المشاريع")
	ali, aliTok := e.Staff("ali", "علي مشاريع")
	sara, saraTok := e.Staff("sara", "سارة مشاريع")
	acc, accTok := e.Staff("acc", "محاسب")
	eng2, eng2Tok := e.Staff("engineer", "مهندس")
	assign(engHead, engPos)
	assign(head, headPos)
	assign(ali, memPos)
	assign(sara, memPos)
	assign(acc, accPos)

	// ── زبونين وحجز وعروض (مباشرة بالقاعدة) ──
	var cust, cust2, kind, bkID, bkCode string
	tx, _ := e.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	tx.QueryRow(`INSERT INTO settings_items (kind, code, name_ar) VALUES ('booking_kinds', 'new', 'جديد') RETURNING id`).Scan(&kind)
	tx.QueryRow(`INSERT INTO customers (kind, name, phone) VALUES ('person', 'علي حسن كاظم جواد', '07701234567') RETURNING id`).Scan(&cust)
	tx.QueryRow(`INSERT INTO customers (kind, name, phone) VALUES ('person', 'زبون ثاني كامل الاسم', '07701234568') RETURNING id`).Scan(&cust2)
	tx.QueryRow(`INSERT INTO bookings (customer_id, kind_id, created_at) VALUES ($1, $2, now() - interval '5 days') RETURNING id, code`, cust, kind).Scan(&bkID, &bkCode)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	quote := func(customer, status string, total int64, age time.Duration) string {
		var q string
		tx, _ := e.DB.Begin()
		tx.Exec(`SET LOCAL session_replication_role = replica`)
		n := time.Now().UnixNano() % 10000
		tx.QueryRow(`INSERT INTO quotations (code, customer_id, owner_id, status, decided_at, created_at) VALUES ($1, $2, $3, $4, CASE WHEN $4 = 'accepted' THEN now() - $5::interval END, now() - $5::interval) RETURNING id`,
			"QT-2026-"+strings.Repeat("0", 4-len(itoa(n)))+itoa(n), customer, ali, status, age.String()).Scan(&q) // عروض علي (C46)
		tx.Exec(`INSERT INTO quotation_versions (quotation_id, number, state, subtotal, total, priced_on, valid_until, issued_at, created_by) VALUES ($1, 1, 'issued', $2, $2, current_date, current_date + 15, now(), $3)`, q, total, e.OwnerActor().ID)
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		return q
	}

	// ── ٣.١ الحجوزات تحوّل، والمشاريع تستلم ──
	late := func() int {
		l, err := bk.Follow(ctx, "late")
		if err != nil {
			t.Fatal(err)
		}
		return len(l)
	}
	if late() != 1 {
		t.Fatalf("الحجز صارله 5 أيام = متأخر قبل التحويل")
	}
	if err := bk.Transfer(ctx, e.OwnerActor(), bkID, "projects", "الزبون يريد منظومة كاميرات كاملة لمعمل"); err != nil {
		t.Fatal(err)
	}
	if late() != 0 {
		t.Errorf("TestRule_3_1_LeavesBookingLists")
	}
	var told int
	e.DB.QueryRow(`SELECT count(DISTINCT account_id) FROM notifications WHERE title LIKE 'انحوّل للمشاريع%'`).Scan(&told)
	if told != 3 {
		t.Errorf("التبليغ للمشاريع (رئيس + عضوين): %d", told)
	}
	e.Expect(eng2Tok, 404, "GET", "/api/v1/projects/inbox", nil, "الصندوق للمشاريع")
	in := e.Must(aliTok, 200, "GET", "/api/v1/projects/inbox", nil)["list"].([]any)
	if len(in) != 1 || in[0].(map[string]any)["code"] != bkCode {
		t.Fatalf("TestRule_3_1_Inbox: %v", in)
	}
	transferred := func() int {
		l, err := bk.Follow(ctx, "projects")
		if err != nil {
			t.Fatal(err)
		}
		return len(l)
	}
	if transferred() != 1 {
		t.Error("BOOKINGS ١.٤: المرحّل للمشاريع يطلع بقائمته")
	}
	p1 := e.Must(aliTok, 200, "POST", "/api/v1/projects/inbox/"+bkID+"/receive", map[string]any{"nameAr": "كاميرات معمل الحسن"})["id"].(string)
	if transferred() != 0 {
		t.Error("BOOKINGS ١.٤: اللي انفتحله مشروع يطلع من «المرحّل»")
	}
	e.Expect(saraTok, 400, "POST", "/api/v1/projects/inbox/"+bkID+"/receive", map[string]any{"nameAr": "مرة ثانية"}, "TestRule_3_1_OneBookingOneProject")
	if n := len(e.Must(aliTok, 200, "GET", "/api/v1/projects/inbox", nil)["list"].([]any)); n != 0 {
		t.Errorf("المستلم يطلع من الصندوق: %d", n)
	}

	// ── ٢ الدرجات: العضو مشاريعه، الرئيس الكل، والموجّه إله يشوف بس ──
	p2 := e.Must(saraTok, 201, "POST", "/api/v1/projects", map[string]any{"nameAr": "طاقة شمسية بيت", "customerId": cust2})["id"].(string)
	e.Expect(saraTok, 400, "POST", "/api/v1/projects", map[string]any{"nameAr": "طاقة", "customerId": cust2, "ownerId": ali}, "العضو ما يوجّه لغيره")
	e.Expect(eng2Tok, 404, "POST", "/api/v1/projects", map[string]any{"nameAr": "مشروع", "customerId": cust}, "بلا صلاحية")
	mine := func(tok string) int { return len(e.Must(tok, 200, "GET", "/api/v1/projects", nil)["list"].([]any)) }
	if mine(aliTok) != 1 || mine(saraTok) != 1 || mine(headTok) != 2 {
		t.Errorf("TestRule_2_1_Levels: علي %d سارة %d الرئيس %d", mine(aliTok), mine(saraTok), mine(headTok))
	}
	// أنواع الأعمال (12-10): من القائمة بس، ويتفلتر بيها، وصاحب المشروع بس يغيّره
	var solar, cams string
	e.DB.QueryRow(`SELECT id FROM settings_items WHERE kind = 'project_work_types' AND code = 'solar'`).Scan(&solar)
	e.DB.QueryRow(`SELECT id FROM settings_items WHERE kind = 'project_work_types' AND code = 'cameras'`).Scan(&cams)
	e.Expect(saraTok, 400, "POST", "/api/v1/projects/"+p2+"/work-type", map[string]any{"workTypeId": cust2}, "TestFix_WorkType_FromList")
	e.Must(saraTok, 200, "POST", "/api/v1/projects/"+p2+"/work-type", map[string]any{"workTypeId": solar})
	e.Expect(saraTok, 404, "POST", "/api/v1/projects/"+p1+"/work-type", map[string]any{"workTypeId": solar}, "TestFix_WorkType_OwnerOnly")
	// حدود المراحل (12-10): بلا عينات = 7 أيام؛ المتجاوز يكتب سبب؛ الحد اليدوي يغلب؛ عرض السعر والعقد أقل شي 30
	e.Expect(saraTok, 404, "GET", "/api/v1/projects/stage-limits", nil, "TestFix_StageLimits_Settings")
	lims := e.Must(O, 200, "GET", "/api/v1/projects/stage-limits", nil)["list"].([]any)
	if len(lims) != 7 || lims[0].(map[string]any)["effective"].(float64) != 7 || lims[2].(map[string]any)["effective"].(float64) != 30 {
		t.Errorf("TestFix_StageLimits_Defaults: %v", lims)
	}
	e.Expect(saraTok, 400, "POST", "/api/v1/projects/"+p2+"/delay-reason", map[string]any{"reason": "الزبون مسافر"}, "TestFix_DelayReason_OnlyOver")
	ps.Now = func() time.Time { return time.Now().AddDate(0, 0, 10) }
	pr := e.Must(saraTok, 200, "GET", "/api/v1/me/projects/"+p2, nil)
	if pr["overLimit"] != true || pr["stageLimit"].(float64) != 7 {
		t.Errorf("TestFix_StageLimits_Over: %v", pr)
	}
	e.Expect(aliTok, 404, "POST", "/api/v1/projects/"+p2+"/delay-reason", map[string]any{"reason": "مو مشروعي"}, "TestFix_DelayReason_Owner")
	e.Must(saraTok, 200, "POST", "/api/v1/projects/"+p2+"/delay-reason", map[string]any{"reason": "الزبون مسافر لحد الشهر الجاي"})
	if pr := e.Must(headTok, 200, "GET", "/api/v1/me/projects/"+p2, nil); pr["delayReason"] != "الزبون مسافر لحد الشهر الجاي" {
		t.Errorf("TestFix_DelayReason_Seen: %v", pr["delayReason"])
	}
	e.Expect(O, 400, "PUT", "/api/v1/projects/stage-limits", map[string]any{"stage": 1, "days": 0}, "TestFix_StageLimits_Range")
	e.Must(O, 200, "PUT", "/api/v1/projects/stage-limits", map[string]any{"stage": 1, "days": 20})
	e.Must(O, 200, "PUT", "/api/v1/projects/stage-limits", map[string]any{"stage": 3, "days": 5})
	lims = e.Must(O, 200, "GET", "/api/v1/projects/stage-limits", nil)["list"].([]any)
	if lims[0].(map[string]any)["effective"].(float64) != 20 || lims[2].(map[string]any)["effective"].(float64) != 30 {
		t.Errorf("TestFix_StageLimits_Manual: %v", lims)
	}
	if pr := e.Must(saraTok, 200, "GET", "/api/v1/me/projects/"+p2, nil); pr["overLimit"] != false {
		t.Errorf("TestFix_StageLimits_ManualWins: %v", pr)
	}
	e.Must(O, 200, "PUT", "/api/v1/projects/stage-limits", map[string]any{"stage": 1, "days": nil})
	e.Must(O, 200, "PUT", "/api/v1/projects/stage-limits", map[string]any{"stage": 3, "days": nil})
	ps.Now = nil
	if _, err := e.DB.Exec(`DELETE FROM project_stage_limits`); err == nil {
		t.Error("TestFix_StageLimits_NoDelete")
	}
	if l := e.Must(headTok, 200, "GET", "/api/v1/projects?work="+solar, nil)["list"].([]any); len(l) != 1 || l[0].(map[string]any)["workType"] != "طاقة شمسية" {
		t.Errorf("TestFix_WorkType_Filter: %v", l)
	}
	if l := e.Must(headTok, 200, "GET", "/api/v1/projects?work="+cams, nil)["list"].([]any); len(l) != 0 {
		t.Errorf("TestFix_WorkType_Filter (كاميرات): %v", l)
	}
	e.Expect(saraTok, 404, "GET", "/api/v1/me/projects/"+p1, nil, "TestRule_2_2_NotYoursIsNotFound")
	e.Expect(saraTok, 404, "POST", "/api/v1/projects/"+p1+"/advance", map[string]any{}, "TestRule_2_2_NotYoursIsNotFound (تحريك)")
	e.Must(aliTok, 200, "POST", "/api/v1/projects/"+p1+"/viewers", map[string]any{"accountId": eng2, "active": true})
	d := e.Must(eng2Tok, 200, "GET", "/api/v1/me/projects/"+p1, nil)
	if d["manage"] != false || d["booking"] != bkCode {
		t.Errorf("TestRule_2_1_AssignedViewsOnly: %v", d["manage"])
	}
	e.Expect(eng2Tok, 404, "POST", "/api/v1/projects/"+p1+"/advance", map[string]any{}, "TestRule_2_1_AssignedViewsOnly (ما يحرّك)")
	e.Must(eng2Tok, 201, "POST", "/api/v1/me/projects/"+p1+"/reports", map[string]any{"kind": "survey", "body": "المعمل يحتاج 16 كاميرا وDVR"})
	if n := len(e.Must(eng2Tok, 200, "GET", "/api/v1/me/projects", nil)["list"].([]any)); n != 1 {
		t.Errorf("مشاريعي الموجّهة: %d", n)
	}
	e.Expect(saraTok, 404, "PUT", "/api/v1/projects/"+p2+"/owner", map[string]any{"accountId": ali}, "التوجيه للرئيس")
	e.Must(headTok, 200, "PUT", "/api/v1/projects/"+p2+"/owner", map[string]any{"accountId": ali})
	if mine(aliTok) != 2 || mine(saraTok) != 0 {
		t.Errorf("TestRule_2_1_HeadAssigns: %d %d", mine(aliTok), mine(saraTok))
	}
	e.Expect(headTok, 400, "PUT", "/api/v1/projects/"+p2+"/owner", map[string]any{"accountId": eng2}, "التوجيه لعضو مشاريع بس")

	// ── ١.٣ صور المتابعة ويا اسم المرحلة ──
	jpeg := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte{7}, 100)...)
	pdf := append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte{'x'}, 100)...)
	send := func(tok, path, field, name string, body []byte, extra map[string]string, want int) {
		t.Helper()
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		for k, v := range extra {
			mw.WriteField(k, v)
		}
		fw, _ := mw.CreateFormFile(field, name)
		fw.Write(body)
		mw.Close()
		req := httptest.NewRequest("POST", path, &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		e.Srv.ServeHTTP(w, req)
		if w.Code != want {
			var m map[string]any
			json.Unmarshal(w.Body.Bytes(), &m)
			t.Fatalf("%s: %d (المتوقع %d) %v — %s", path, w.Code, want, m, map[string]string{"contract": "TestRule_4_2_SignNeedsAcceptedQuote", "photos": "TestRule_2_1_AssignedViewsOnly"}[path[strings.LastIndex(path, "/")+1:]])
		}
	}
	send(eng2Tok, "/api/v1/me/projects/"+p1+"/photos", "photo", "site.jpg", jpeg, map[string]string{"caption": "مدخل المعمل"}, 200)
	send(saraTok, "/api/v1/me/projects/"+p1+"/photos", "photo", "site.jpg", jpeg, nil, 404)

	// ── ١.١ المراحل وحدة وحدة، والرجوع بسبب · ١.٢ بانتظار الزبون ──
	adv := func(tok, id string, want int, reason, why string) {
		t.Helper()
		e.Expect(tok, want, "POST", "/api/v1/projects/"+id+"/advance", map[string]any{"reason": reason}, why)
	}
	adv(aliTok, p1, 200, "", "اتصال ← كشف")
	adv(aliTok, p1, 200, "", "كشف ← عرض سعر")
	e.Expect(aliTok, 400, "POST", "/api/v1/projects/"+p1+"/back", map[string]any{}, "TestRule_1_1_BackNeedsReason")
	e.Must(aliTok, 200, "POST", "/api/v1/projects/"+p1+"/back", map[string]any{"reason": "الكشف ناقص طابق"})
	adv(aliTok, p1, 200, "", "كشف ← عرض سعر")
	e.Expect(aliTok, 400, "POST", "/api/v1/projects/"+p1+"/hold", map[string]any{}, "الانتظار بسبب")
	e.Must(aliTok, 200, "POST", "/api/v1/projects/"+p1+"/hold", map[string]any{"reason": "الزبون مسافر"})
	adv(aliTok, p1, 400, "", "TestRule_1_2_HoldBlocksAdvance")
	e.Expect(aliTok, 400, "POST", "/api/v1/projects/"+p1+"/back", map[string]any{"reason": "نرجع"}, "TestRule_1_2_NoBackWhileHold (مراجعة 12-04)")
	e.Must(aliTok, 200, "POST", "/api/v1/projects/"+p1+"/resume", map[string]any{})
	if g := e.Must(aliTok, 200, "GET", "/api/v1/me/projects/"+p1, nil); g["stage"].(float64) != 3 || g["photos"].([]any)[0].(map[string]any)["stageAr"] != "اتصال" {
		t.Errorf("TestRule_1_2_ResumeSameStage + TestRule_1_3_PhotoStage: %v", g["stage"])
	}

	// ── ٤.١ عرض واحد = قيمة العقد · ٤.٢ التوقيع والتعديل يرفع ──
	qOther := quote(cust2, "issued", 500000, 0)
	q1 := quote(cust, "issued", 1000000, 0)
	e.Expect(aliTok, 400, "POST", "/api/v1/projects/"+p1+"/quotation", map[string]any{"quotationId": qOther}, "TestRule_4_1_SameCustomer")
	e.Must(aliTok, 200, "POST", "/api/v1/projects/"+p1+"/quotation", map[string]any{"quotationId": q1})
	e.Expect(aliTok, 400, "POST", "/api/v1/projects/"+p2+"/quotation", map[string]any{"quotationId": q1}, "TestRule_4_1_OneQuotePerProject (لزبون ثاني أصلاً)")
	if v := e.Must(aliTok, 200, "GET", "/api/v1/me/projects/"+p1, nil)["value"]; v != nil {
		t.Errorf("العرض مو مقبول = ماكو قيمة عقد: %v", v)
	}
	send(aliTok, "/api/v1/projects/"+p1+"/contract", "file", "contract.pdf", pdf, nil, 400) // TestRule_4_2_SignNeedsAcceptedQuote
	if g := e.Must(aliTok, 200, "GET", "/api/v1/me/projects/"+p1, nil); g["signed"] != false {
		t.Error("TestRule_4_2_SignNeedsAcceptedQuote")
	}
	e.DB.Exec(`UPDATE quotations SET status = 'accepted', decided_at = now() WHERE id = $1`, q1)
	if v := e.Must(aliTok, 200, "GET", "/api/v1/me/projects/"+p1, nil)["value"]; v == nil || v.(float64) != 1000000 {
		t.Errorf("TestRule_4_1_ValueFromAcceptedQuote: %v", v)
	}
	adv(aliTok, p1, 200, "", "عرض سعر ← عقد")
	send(aliTok, "/api/v1/projects/"+p1+"/contract", "file", "contract.pdf", pdf, nil, 200)
	q2 := quote(cust, "issued", 900000, 0)
	e.Expect(aliTok, 400, "POST", "/api/v1/projects/"+p1+"/quotation", map[string]any{"quotationId": q2}, "TestRule_4_2_SignedFixesQuote")
	e.DB.Exec(`UPDATE quotation_versions SET total = 5 WHERE quotation_id = $1`, q1) // العرض تغيّر بعد التوقيع — القيمة الموقّعة ثابتة
	if _, err := e.DB.Exec(`UPDATE projects SET contract_value = 1 WHERE id = $1`, p1); err == nil {
		t.Error("TestRule_4_2_SignedValueGuarded (بالقاعدة)")
	}
	e.Expect(aliTok, 400, "POST", "/api/v1/projects/"+p1+"/contract-change", map[string]any{"value": 1200000}, "التعديل بسبب")
	e.Must(aliTok, 200, "POST", "/api/v1/projects/"+p1+"/contract-change", map[string]any{"value": 1200000, "reason": "الزبون زاد 4 كاميرات"})
	e.Expect(aliTok, 400, "POST", "/api/v1/projects/"+p1+"/contract-change", map[string]any{"value": 1300000, "reason": "مرة ثانية"}, "طلب وحد ينتظر")
	if v := e.Must(aliTok, 200, "GET", "/api/v1/me/projects/"+p1, nil)["value"].(float64); v != 1000000 {
		t.Errorf("TestRule_4_2_SignedValueFixed (قبل الموافقة): %v", v)
	}
	ts := e.Must(engTok, 200, "GET", "/api/v1/me/approvals/tasks", nil)["list"].([]any)
	if len(ts) != 1 {
		t.Fatalf("TestRule_4_2_ChangeGoesToEngHead: %v", ts)
	}
	e.Must(engTok, 200, "POST", "/api/v1/me/approvals/tasks/"+ts[0].(map[string]any)["id"].(string)+"/decide", map[string]string{"decision": "approve"})
	if v := e.Must(aliTok, 200, "GET", "/api/v1/me/projects/"+p1, nil)["value"].(float64); v != 1200000 {
		t.Errorf("TestRule_4_2_ApprovedChange: %v", v)
	}

	// ── ٤.٤ الدفعات: صاحب المشروع يسجّل، والمحاسب يأكد ──
	e.Expect(aliTok, 400, "POST", "/api/v1/projects/"+p1+"/payments", map[string]any{"amount": 0, "paidOn": apptest.Day(0)}, "مبلغ صفر")
	e.Expect(aliTok, 400, "POST", "/api/v1/projects/"+p1+"/payments", map[string]any{"amount": 100, "paidOn": apptest.Day(3)}, "دفعة بالمستقبل")
	e.Must(aliTok, 201, "POST", "/api/v1/projects/"+p1+"/payments", map[string]any{"amount": 500000, "paidOn": apptest.Day(0), "note": "مقدمة"})
	for _, n := range []int{5, 6, 7} {
		adv(aliTok, p1, 200, "", "المرحلة "+itoa(int64(n)))
	}
	adv(aliTok, p1, 400, "الزبون يدفع بعدين", "TestRule_4_5_NeedsConfirmedPayment (حتى ويا سبب)")
	e.Expect(aliTok, 404, "GET", "/api/v1/projects/payments", nil, "التأكيد للمحاسب")
	pays := e.Must(accTok, 200, "GET", "/api/v1/projects/payments", nil)["list"].([]any)
	if len(pays) != 1 {
		t.Fatalf("تنتظر التأكيد: %v", pays)
	}
	pid := pays[0].(map[string]any)["id"].(string)
	e.Must(accTok, 200, "POST", "/api/v1/projects/payments/"+pid+"/confirm", nil)
	e.Expect(accTok, 400, "POST", "/api/v1/projects/payments/"+pid+"/confirm", nil, "المؤكدة ما تتأكد مرتين")
	// المالك يسجّل ويحاول يأكد دفعته
	e.Must(O, 201, "POST", "/api/v1/projects/"+p1+"/payments", map[string]any{"amount": 1000, "paidOn": apptest.Day(0)})
	own := e.Must(O, 200, "GET", "/api/v1/projects/payments", nil)["list"].([]any)[0].(map[string]any)["id"].(string)
	e.Expect(O, 400, "POST", "/api/v1/projects/payments/"+own+"/confirm", nil, "TestRule_4_4_RecorderCannotConfirm")
	e.Expect(accTok, 400, "POST", "/api/v1/projects/payments/"+own+"/cancel", map[string]any{}, "الإلغاء بسبب")
	e.Must(accTok, 200, "POST", "/api/v1/projects/payments/"+own+"/cancel", map[string]any{"reason": "مكررة"})
	// «فلوس المشاريع»: المؤكد بس ينحسب، والملغية ما تنعد
	e.Expect(aliTok, 404, "GET", "/api/v1/projects/money", nil, "TestFix_ProjectMoney_AccountantOnly")
	for _, x := range e.Must(accTok, 200, "GET", "/api/v1/projects/money", nil)["list"].([]any) {
		if m := x.(map[string]any); m["projectId"] == p1 && (m["paid"].(float64) == 0 || m["unverified"].(float64) != 0 || m["payments"].(float64) != 1) {
			t.Errorf("TestFix_ProjectMoney_Totals: %v", m)
		}
	}
	if l := e.Must(accTok, 200, "GET", "/api/v1/projects/payments?all=1&project="+p1, nil)["list"].([]any); len(l) != 2 {
		t.Errorf("TestFix_ProjectMoney_PaymentsOfProject: %d", len(l))
	}

	// ── ٤.٥ ما يكتمل بلا فلوسه: الباقي (700,000) يحتاج سبب ──
	adv(aliTok, p1, 400, "", "TestRule_4_5_UnpaidNeedsReason")
	adv(aliTok, p1, 200, "الباقي بالتقسيط على 3 أشهر", "اكتمل")
	g := e.Must(aliTok, 200, "GET", "/api/v1/me/projects/"+p1, nil)
	if g["status"] != "done" || g["stage"].(float64) != 8 || g["paid"].(float64) != 500000 || g["unpaidReason"] != "الباقي بالتقسيط على 3 أشهر" {
		t.Errorf("TestRule_4_5_Complete: %v %v %v", g["status"], g["paid"], g["unpaidReason"])
	}
	adv(aliTok, p1, 400, "", "TestRule_1_1_DoneIsFinal")
	e.Expect(accTok, 400, "POST", "/api/v1/projects/payments/"+pid+"/cancel", map[string]any{"reason": "غلط"}, "TestRule_4_5_NoCancelAfterDone (مراجعة 12-04)")
	e.Expect(aliTok, 400, "POST", "/api/v1/projects/"+p1+"/hold", map[string]any{"reason": "بعد الإكمال"}, "المكتمل ما يتوقف")

	// ── ٤.٣ حد 30 يوم: العرض بلا قبول ينبّه صاحبه ورئيسه (مرة وحدة) ──
	qOld := quote(cust2, "issued", 700000, 31*24*time.Hour)
	e.Must(aliTok, 200, "POST", "/api/v1/projects/"+p2+"/quotation", map[string]any{"quotationId": qOld})
	if n, err := ps.Sweep(ctx); err != nil || n != 1 {
		t.Errorf("TestRule_4_3_ThirtyDays: %d %v", n, err)
	}
	ps.Sweep(ctx)
	// المقبول بلا عقد موقّع بعد الحد
	p3 := e.Must(aliTok, 201, "POST", "/api/v1/projects", map[string]any{"nameAr": "كاميرات مخزن", "customerId": cust})["id"].(string)
	e.Must(aliTok, 200, "POST", "/api/v1/projects/"+p3+"/quotation", map[string]any{"quotationId": quote(cust, "accepted", 300000, 31*24*time.Hour)})
	if n, _ := ps.Sweep(ctx); n != 2 {
		t.Errorf("TestRule_4_3_AcceptedUnsigned: %d", n)
	}
	var unsigned int
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE title LIKE '%بلا عقد موقّع%' AND account_id = $1`, ali).Scan(&unsigned)
	if unsigned != 1 {
		t.Errorf("TestRule_4_3_AcceptedUnsigned (تبليغ واحد): %d", unsigned)
	}
	var warned int
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE title LIKE '%بلا قبول%' AND account_id IN ($1, $2)`, ali, head).Scan(&warned)
	if warned != 2 {
		t.Errorf("TestRule_4_3_OwnerAndHeadOnce: %d", warned)
	}

	// ── ١.٢ / ١.٤ الرفض بسبب ونهائي، وماكو حذف ──
	e.Expect(aliTok, 400, "POST", "/api/v1/projects/"+p2+"/reject", map[string]any{}, "الرفض بسبب")
	e.Must(aliTok, 200, "POST", "/api/v1/projects/"+p2+"/reject", map[string]any{"reason": "الزبون اختار شركة ثانية"})
	adv(aliTok, p2, 400, "", "TestRule_1_2_RejectedIsFinal")
	if n := mine(aliTok); n != 1 {
		t.Errorf("المرفوض والمكتمل ما يطلعون بالمفتوحة (يبقى p3): %d", n)
	}
	for _, q := range []string{`DELETE FROM projects`, `DELETE FROM project_payments`, `UPDATE project_events SET note = 'x'`, `UPDATE projects SET status = 'active' WHERE id = '` + p2 + `'`, `UPDATE project_payments SET amount = 1`} {
		if _, err := e.DB.Exec(q); err == nil {
			t.Errorf("TestRule_1_4_Guards: %s", q)
		}
	}
	var code string
	e.DB.QueryRow(`SELECT code FROM projects WHERE id = $1`, p1).Scan(&code)
	if !strings.HasPrefix(code, "PRJ-"+time.Now().Format("2006")+"-0001") {
		t.Errorf("TestRule_1_4_CodeFromDB: %s", code)
	}
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}
