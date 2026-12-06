package projects_test

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http/httptest"
	"testing"

	"alamani/internal/apps/files"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/projects"
	"alamani/internal/apps/quotations"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// مراجعة الهجوم 12-06 — projects: منو يفتح رابط التبليغ، العروض اللي ما تشوفها، سقف الدفعات وتاريخها، وسبب الحالة.
func TestFix_ProjectsAttack(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		notifications.Mount(rt, notifications.NewService(e.DB))
		fs := files.New(e.DB, t.TempDir())
		projects.Mount(rt, projects.New(e.DB, wf, e.Eng, fs))
	})
	O := e.Owner
	u := e.Unit("eng", "eng_projects", "ops_staff", "admin_monitoring", "admin_accounts", "field")
	pos := func(unit, kind, code string, rank int) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": rank, "allowsMultiple": true})["id"].(string)
	}
	engPos, headPos, memPos := pos(u["eng"], "unit_manager", "eng_head", 70), pos(u["eng_projects"], "unit_manager", "prj_head", 60), pos(u["eng_projects"], "employee", "prj_member", 10)
	crewPos, monPos, accPos, techPos := pos(u["ops_staff"], "employee", "staffer", 10), pos(u["admin_monitoring"], "employee", "monitor", 10), pos(u["admin_accounts"], "employee", "acc", 10), pos(u["field"], "technician", "tech", 10)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	for p, r := range map[string]string{headPos: role("all", "projects.own", "projects.all"), memPos: role("own", "projects.own", "quotations.create", "quotations.own"),
		crewPos: role("crew", "projects.crew"), monPos: role("mon", "projects.monitor"), accPos: role("acc", "projects.confirm_payments")} {
		e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": p, "roleId": r, "scope": "unit"})
	}
	engHead, engTok := e.Staff("eng", "مدير الهندسية") // بلا أي صلاحية مشاريع
	head, headTok := e.Staff("head", "رئيس المشاريع")
	ali, aliTok := e.Staff("ali", "علي مشاريع")
	sara, _ := e.Staff("sara", "سارة مشاريع")
	crew, crewTok := e.Staff("crew", "إدارة الكوادر")
	mon, monTok := e.Staff("mon", "مراقب")
	acc, accTok := e.Staff("acc", "محاسب")
	t1, t1Tok := e.Staff("tech1", "فني ١")
	t2, t2Tok := e.Staff("tech2", "فني ٢")
	for a, p := range map[string]string{engHead: engPos, head: headPos, ali: memPos, sara: memPos, crew: crewPos, mon: monPos, acc: accPos, t1: techPos, t2: techPos} {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": a, "positionId": p, "startDate": apptest.Day(0)})
	}
	var cust string
	e.DB.QueryRow(`INSERT INTO customers (kind, name, phone) VALUES ('person', 'علي حسن كاظم جواد', '07701234567') RETURNING id`).Scan(&cust)
	n := 0
	quote := func(owner, status string, total int64, ageDays int) string {
		n++
		var q string
		tx, _ := e.DB.Begin()
		tx.Exec(`SET LOCAL session_replication_role = replica`)
		tx.QueryRow(`INSERT INTO quotations (code, customer_id, owner_id, status, decided_at, created_at) VALUES ($1, $2, $3, $4, CASE WHEN $4 = 'accepted' THEN now() END, now() - make_interval(days => $5)) RETURNING id`,
			fmt.Sprintf("QT-2026-8%03d", n), cust, owner, status, ageDays).Scan(&q)
		tx.Exec(`INSERT INTO quotation_versions (quotation_id, number, state, subtotal, total, priced_on, valid_until, issued_at, created_by) VALUES ($1, 1, 'issued', $2, $2, current_date, current_date + 15, now(), $3)`, q, total, owner)
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		return q
	}
	newProject := func(name string) string {
		return e.Must(aliTok, 201, "POST", "/api/v1/projects", map[string]any{"nameAr": name, "customerId": cust})["id"].(string)
	}
	p1, p2, p3 := newProject("كاميرات معمل"), newProject("طاقة شمسية"), newProject("مخزن")
	linkOf := func(acc, like string) string {
		var l string
		e.DB.QueryRow(`SELECT link FROM notifications WHERE account_id = $1 AND title LIKE $2 ORDER BY created_at DESC LIMIT 1`, acc, like).Scan(&l)
		return l
	}
	mine := func(tok, p string) bool {
		for _, x := range e.Must(tok, 200, "GET", "/api/v1/me/projects", nil)["list"].([]any) {
			if x.(map[string]any)["id"] == p {
				return true
			}
		}
		return false
	}

	// ── C16: كادر الزيارة الموافق عليها يشوف المشروع (والتبليغ يفتحه)، والملغية ما تعطي وصول ──
	tomorrow := apptest.Day(1)
	v1 := e.Must(aliTok, 201, "POST", "/api/v1/projects/"+p1+"/visits", map[string]any{"date": tomorrow, "start": "10:00", "durationMinutes": 60, "suggested": []string{t1}})["id"].(string)
	e.Expect(t1Tok, 404, "GET", "/api/v1/me/projects/"+p1, nil, "قبل الموافقة ما يشوف")
	e.Must(crewTok, 200, "POST", "/api/v1/projects/visits/"+v1+"/decide", map[string]any{"approve": true, "crew": []string{t1}})
	if l := linkOf(t1, "عندك زيارة مشروع%"); l != "/me/projects?id="+p1 {
		t.Errorf("TestFix_C16_CrewLink: %q", l)
	}
	if code, _ := e.Call(t1Tok, "GET", "/api/v1/me/projects/"+p1, nil); code != 200 || !mine(t1Tok, p1) {
		t.Errorf("TestFix_C16_CrewSeesProject: %d، بالقائمة %v", code, mine(t1Tok, p1))
	}
	e.Expect(t1Tok, 201, "POST", "/api/v1/me/projects/"+p1+"/reports", map[string]any{"kind": "visit", "body": "ركبنا 4 كاميرات"}, "TestFix_C16_CrewReports")
	e.Expect(t2Tok, 404, "GET", "/api/v1/me/projects/"+p1, nil, "فني مو بالكادر")
	v2 := e.Must(aliTok, 201, "POST", "/api/v1/projects/"+p2+"/visits", map[string]any{"date": tomorrow, "start": "14:00", "durationMinutes": 60})["id"].(string)
	e.Must(crewTok, 200, "POST", "/api/v1/projects/visits/"+v2+"/decide", map[string]any{"approve": true, "crew": []string{t2}})
	e.Must(aliTok, 200, "POST", "/api/v1/projects/visits/"+v2+"/cancel", map[string]any{"reason": "الزبون أجّل"})
	if code, _ := e.Call(t2Tok, "GET", "/api/v1/me/projects/"+p2, nil); code != 404 || mine(t2Tok, p2) {
		t.Errorf("TestFix_C16_CancelledVisitNoAccess: %d", code)
	}

	// ── C18: مدير الهندسية يفتح المتصعّد (قراءة) ورابطه يفتح — وغير المتصعّد «مو موجود» ──
	e.Expect(engTok, 404, "GET", "/api/v1/me/projects/"+p1, nil, "قبل التصعيد")
	e.Must(monTok, 200, "POST", "/api/v1/projects/"+p1+"/escalate", map[string]any{"reason": "واكف وما يرد"})
	if l := linkOf(engHead, "📌 تصعيد%"); l != "/me/projects?id="+p1 {
		t.Errorf("TestFix_C18_EscalationLink: %q", l)
	}
	if code, d := e.Call(engTok, "GET", "/api/v1/me/projects/"+p1, nil); code != 200 || d["manage"] != false || d["upload"] != false || !mine(engTok, p1) {
		t.Errorf("TestFix_C18_EngHeadOpensEscalated: %d %v %v", code, d["manage"], d["upload"])
	}
	if d := e.Must(t1Tok, 200, "GET", "/api/v1/me/projects/"+p1, nil); d["upload"] != true {
		t.Errorf("TestFix_C16: الكادر يرفع (زر الرفع يطلع): %v", d["upload"])
	}
	e.Expect(engTok, 404, "POST", "/api/v1/me/projects/"+p1+"/reports", map[string]any{"kind": "note", "body": "ملاحظة"}, "القراءة بس")
	e.Expect(engTok, 404, "GET", "/api/v1/me/projects/"+p2, nil, "TestFix_C18_NotEscalatedStaysHidden")
	// تعديل العقد: اللي ينتظر قراره يفتح المشروع، وبعد القرار يرجع «مو موجود»
	e.Must(aliTok, 200, "POST", "/api/v1/projects/"+p2+"/quotation", map[string]any{"quotationId": quote(ali, "accepted", 1000000, 0)})
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "contract.pdf")
	fw.Write(append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte{'x'}, 100)...))
	mw.Close()
	req := httptest.NewRequest("POST", "/api/v1/projects/"+p2+"/contract", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+aliTok)
	w := httptest.NewRecorder()
	e.Srv.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("توقيع العقد: %d %s", w.Code, w.Body.String())
	}
	e.Expect(aliTok, 400, "POST", "/api/v1/projects/"+p2+"/contract-change", map[string]any{"value": quotations.MaxAmount + 1, "reason": "رقم خيالي"}, "TestFix_C14_ContractCap")
	e.Expect(aliTok, 400, "POST", "/api/v1/projects/"+p2+"/contract-change", map[string]any{"value": 0, "reason": "رقم ما انقرا"}, "TestFix_C33_ContractZero")
	e.Expect(aliTok, 400, "POST", "/api/v1/projects/"+p2+"/contract-change", map[string]any{"value": nil, "reason": "رقم ما انقرا"}, "TestFix_C33_ContractNull")
	e.Must(aliTok, 200, "POST", "/api/v1/projects/"+p2+"/contract-change", map[string]any{"value": 1200000, "reason": "الزبون زاد"})
	var wfLink string
	e.DB.QueryRow(`SELECT link FROM workflow_requests WHERE flow = 'projects.contract_change'`).Scan(&wfLink)
	if code, _ := e.Call(engTok, "GET", "/api/v1/me/projects/"+p2, nil); code != 200 || wfLink != "/me/projects?id="+p2 {
		t.Errorf("TestFix_C18_ContractApproverOpens: %d %q", code, wfLink)
	}
	ts := e.Must(engTok, 200, "GET", "/api/v1/me/approvals/tasks", nil)["list"].([]any)
	e.Must(engTok, 200, "POST", "/api/v1/me/approvals/tasks/"+ts[0].(map[string]any)["id"].(string)+"/decide", map[string]string{"decision": "approve"})
	e.Expect(engTok, 404, "GET", "/api/v1/me/projects/"+p2, nil, "بعد القرار الوصول ينتهي")
	// باقي روابط المشاريع نفس الرابط
	var bad int
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE category = 'projects' AND link LIKE '/admin/projects?id=%'`).Scan(&bad)
	if bad != 0 {
		t.Errorf("TestFix_C18_OneLink: %d تبليغ لصفحة تحتاج projects.own", bad)
	}

	// ── C46: عروض غيرك ما تطلع ولا تنربط — الرئيس يربط عرض صاحب المشروع، والمالك الكل ──
	qSara, qAli := quote(sara, "issued", 500000, 0), quote(ali, "issued", 600000, 0)
	quotes := func(tok, p string) map[string]bool {
		out := map[string]bool{}
		for _, x := range e.Must(tok, 200, "GET", "/api/v1/projects/options?project="+p, nil)["quotes"].([]any) {
			out[x.(map[string]any)["id"].(string)] = true
		}
		return out
	}
	if q := quotes(aliTok, p3); q[qSara] || !q[qAli] {
		t.Errorf("TestFix_C46_OptionsOnlyVisible: %v", q)
	}
	if q := quotes(headTok, p3); q[qSara] || !q[qAli] {
		t.Errorf("TestFix_C46_HeadSeesProjectOwnersQuote: %v", q)
	}
	if q := quotes(O, p3); !q[qSara] || !q[qAli] {
		t.Errorf("المالك يشوف كل العروض: %v", q)
	}
	e.Expect(aliTok, 400, "POST", "/api/v1/projects/"+p3+"/quotation", map[string]any{"quotationId": qSara}, "TestFix_C46_LinkOthersQuote")
	e.Expect(headTok, 400, "POST", "/api/v1/projects/"+p3+"/quotation", map[string]any{"quotationId": qSara}, "TestFix_C46_HeadLinkStranger")
	e.Expect(aliTok, 404, "GET", "/api/v1/projects/options?project="+p3+"x", nil, "مشروع مو موجود")

	// ── L45: الدفعة ما تسبق بداية الشغل (المشروع/عرضه) ──
	e.Expect(aliTok, 400, "POST", "/api/v1/projects/"+p3+"/payments", map[string]any{"amount": 100000, "paidOn": apptest.Day(-5)}, "TestFix_L45_PaymentBeforeProject")
	qOld := quote(ali, "accepted", 1000000, 10)
	e.Must(aliTok, 200, "POST", "/api/v1/projects/"+p3+"/quotation", map[string]any{"quotationId": qOld})
	e.Expect(aliTok, 201, "POST", "/api/v1/projects/"+p3+"/payments", map[string]any{"amount": 100000, "paidOn": apptest.Day(-5)}, "بعد العرض الأقدم ينقبل")
	e.Expect(aliTok, 400, "POST", "/api/v1/projects/"+p3+"/payments", map[string]any{"amount": 100000, "paidOn": apptest.Day(-11)}, "قبل العرض")

	// ── C14: سقف الدفعة (API والقاعدة)، والقوائم ما تطيح ──
	e.Expect(aliTok, 400, "POST", "/api/v1/projects/"+p3+"/payments", map[string]any{"amount": int64(9000000000000000000), "paidOn": apptest.Day(0)}, "TestFix_C14_PaymentCap")
	e.Expect(aliTok, 400, "POST", "/api/v1/projects/"+p3+"/payments", map[string]any{"amount": quotations.MaxAmount + 1, "paidOn": apptest.Day(0)}, "TestFix_C14_PaymentCap (+1)")
	if _, err := e.DB.Exec(`INSERT INTO project_payments (project_id, amount, paid_on, recorded_by) VALUES ($1, 9000000000000000000, current_date, $2)`, p3, ali); err == nil {
		t.Error("TestFix_C14_DBCap: القاعدة قبلت مبلغ خيالي")
	}
	e.Must(O, 200, "GET", "/api/v1/projects", nil)
	e.Must(monTok, 200, "GET", "/api/v1/projects/followup", nil)

	// ── L44: «يرجع يمشي» يشيل سبب التوقف، والمكتمل يبين سبب الباقي بس ──
	pay := e.Must(accTok, 200, "GET", "/api/v1/projects/payments", nil)["list"].([]any)[0].(map[string]any)["id"].(string)
	e.Must(accTok, 200, "POST", "/api/v1/projects/payments/"+pay+"/confirm", nil)
	for i := 0; i < 6; i++ {
		e.Must(aliTok, 200, "POST", "/api/v1/projects/"+p3+"/advance", map[string]any{})
	}
	e.Must(aliTok, 200, "POST", "/api/v1/projects/"+p3+"/hold", map[string]any{"reason": "الزبون مسافر"})
	e.Must(aliTok, 200, "POST", "/api/v1/projects/"+p3+"/resume", map[string]any{"reason": "رجع"})
	if r := e.Must(aliTok, 200, "GET", "/api/v1/me/projects/"+p3, nil)["reason"]; r != nil {
		t.Errorf("TestFix_L44_ResumeClearsReason: %v", r)
	}
	tx, _ := e.DB.Begin() // سبب قديم بقى (بيانات قبل الإصلاح)
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	tx.Exec(`UPDATE projects SET reason = 'رجع' WHERE id = $1`, p3)
	tx.Commit()
	e.Must(aliTok, 200, "POST", "/api/v1/projects/"+p3+"/advance", map[string]any{"reason": "الباقي يندفع بعد شهر"})
	if d := e.Must(aliTok, 200, "GET", "/api/v1/me/projects/"+p3, nil); d["status"] != "done" || d["reason"] != nil || d["unpaidReason"] != "الباقي يندفع بعد شهر" {
		t.Errorf("TestFix_L44_DoneShowsUnpaidReason: %v %v %v", d["status"], d["reason"], d["unpaidReason"])
	}
}
