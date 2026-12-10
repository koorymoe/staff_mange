package finance_test

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"alamani/internal/apps/files"
	"alamani/internal/apps/finance"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/projects"
	_ "alamani/internal/apps/purchasing" // كلفة المشروع تقرا طلبات المواد
	"alamani/internal/apps/settings"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

func TestFinancePhaseB(t *testing.T) {
	var fs *finance.Service
	var ps *projects.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		notifications.Mount(rt, notifications.NewService(e.DB))
		settings.Mount(rt, &settings.Service{DB: e.DB})
		fl := files.New(e.DB, t.TempDir())
		fs = finance.New(e.DB, wf, fl)
		finance.Mount(rt, fs)
		ps = projects.New(e.DB, wf, e.Eng, fl)
	})
	O, ctx := e.Owner, context.Background()

	u := e.Unit("admin_accounts", "admin")
	pos := func(unit, kind, code string, rank int) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": rank, "allowsMultiple": true})["id"].(string)
	}
	headPos, accPos, adminPos := pos(u["admin_accounts"], "unit_manager", "acc_head", 60), pos(u["admin_accounts"], "employee", "accountant", 10), pos(u["admin"], "unit_manager", "admin_head", 60)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	for p, r := range map[string]string{headPos: role("head", "finance.audit", "finance.petty", "finance.vouchers"), accPos: role("acc", "finance.audit", "finance.vouchers")} {
		e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": p, "roleId": r, "scope": "unit"})
	}
	assign := func(acc, p string) {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}
	head, headTok := e.Staff("head", "رئيس الحسابات")
	acc1, acc1Tok := e.Staff("acc1", "محاسب ١")
	acc2, acc2Tok := e.Staff("acc2", "محاسب ٢")
	admin, adminTok := e.Staff("admin1", "مدير الإدارة")
	holder, holderTok := e.Staff("holder", "ماسك الصندوق")
	emp, empTok := e.Staff("emp", "موظف")
	assign(head, headPos)
	assign(acc1, accPos)
	assign(acc2, accPos)
	assign(admin, adminPos)
	_ = emp

	tasks := func(tok string) []any {
		return e.Must(tok, 200, "GET", "/api/v1/me/approvals/tasks", nil)["list"].([]any)
	}
	decide := func(tok, decision string) {
		t.Helper()
		ts := tasks(tok)
		if len(ts) != 1 {
			t.Fatalf("مهام الموافقة: %v", ts)
		}
		e.Must(tok, 200, "POST", "/api/v1/me/approvals/tasks/"+ts[0].(map[string]any)["id"].(string)+"/decide", map[string]string{"decision": decision, "note": "قرار"})
	}

	// ── ٣ المصاريف: إيصال إجباري ← المحاسب يدقق ← الموافقة بحدود القرار ──
	fuel := e.Must(O, 201, "POST", "/api/v1/settings/manage/expense_types", map[string]any{"code": "fuel", "nameAr": "وقود"})["id"].(string)
	jpeg := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte{7}, 100)...)
	submit := func(tok string, amount, day string, withReceipt bool, want int) map[string]any {
		t.Helper()
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		for k, v := range map[string]string{"typeId": fuel, "amount": amount, "description": "بنزين سيارة الشركة", "spentOn": day} {
			mw.WriteField(k, v)
		}
		if withReceipt {
			fw, _ := mw.CreateFormFile("receipt", "r.jpg")
			fw.Write(jpeg)
		}
		mw.Close()
		req := httptest.NewRequest("POST", "/api/v1/me/expenses", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		e.Srv.ServeHTTP(w, req)
		var m map[string]any
		json.Unmarshal(w.Body.Bytes(), &m)
		if w.Code != want {
			t.Fatalf("مصروف: %d (المتوقع %d) %v", w.Code, want, m)
		}
		return m
	}
	submit(empTok, "50000", apptest.Day(0), false, 400) // TestRule_3_1_ReceiptRequired
	submit(empTok, "50000", apptest.Day(2), true, 400)
	x1 := submit(empTok, "50000", apptest.Day(0), true, 201)
	if !strings.HasPrefix(x1["code"].(string), "EX-"+time.Now().Format("2006")+"-0001") {
		t.Errorf("رقم المصروف: %v", x1["code"])
	}
	ex1 := x1["id"].(string)
	if n := len(e.Must(acc1Tok, 200, "GET", "/api/v1/me/expenses", nil)["list"].([]any)); n != 0 {
		t.Errorf("TestRule_3_1_OwnExpensesOnly: %d", n)
	}
	e.Expect(acc1Tok, 404, "GET", "/api/v1/me/expenses/"+ex1+"/receipt", nil, "إيصال غيرك")
	e.Expect(empTok, 404, "POST", "/api/v1/finance/expenses/"+ex1+"/check", map[string]any{"ok": true}, "الموظف ما يدقق")
	e.Expect(acc1Tok, 400, "POST", "/api/v1/finance/expenses/"+ex1+"/check", map[string]any{"ok": false}, "الناقص بسبب")
	e.Must(acc1Tok, 200, "POST", "/api/v1/finance/expenses/"+ex1+"/check", map[string]any{"ok": false, "reason": "الإيصال ما مقروء"})
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("receipt", "r2.jpg")
	fw.Write(jpeg)
	mw.Close()
	req := httptest.NewRequest("POST", "/api/v1/me/expenses/"+ex1+"/resubmit", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+empTok)
	w := httptest.NewRecorder()
	e.Srv.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("TestRule_3_2_ReturnedResubmit: %d %s", w.Code, w.Body.String())
	}
	e.Must(acc1Tok, 200, "POST", "/api/v1/finance/expenses/"+ex1+"/check", map[string]any{"ok": true})
	if len(tasks(adminTok)) != 0 {
		t.Error("تحت السقف ما يوصل للإدارة")
	}
	decide(headTok, "approve")
	if st := e.Must(empTok, 200, "GET", "/api/v1/me/expenses", nil)["list"].([]any)[0].(map[string]any)["status"]; st != "approved" {
		t.Errorf("TestRule_3_2_ApprovedByHead: %v", st)
	}
	// فوگ السقف (500,000): الحسابات ثم الإدارة
	ex2 := submit(empTok, "600000", apptest.Day(0), true, 201)["id"].(string)
	e.Must(acc2Tok, 200, "POST", "/api/v1/finance/expenses/"+ex2+"/check", map[string]any{"ok": true})
	decide(headTok, "approve")
	if len(tasks(adminTok)) != 1 {
		t.Fatalf("TestRule_3_2_OverLimitGoesUp")
	}
	decide(adminTok, "approve")
	// اللي رفع المصروف ما يدققه، وما يوافق عليه (رئيس الحسابات يرفع مصروفه)
	x3 := submit(acc1Tok, "10000", apptest.Day(0), true, 201)
	ex3 := x3["id"].(string)
	// قبول النظام (finance): «مصروف جديد يحتاج تدقيق» ما يوصل لصاحبه — هو ما يگدر يدققه؛ باقي المدققين يوصلهم
	newExp := func(acc string) (n int) {
		e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND title LIKE $2`, acc, "مصروف جديد "+x3["code"].(string)+"%").Scan(&n)
		return
	}
	if newExp(acc1) != 0 || newExp(acc2) != 1 || newExp(head) != 1 {
		t.Errorf("TestAccept_Finance_NewExpenseNotSelf: صاحبه %d · المحاسب الثاني %d · الرئيس %d", newExp(acc1), newExp(acc2), newExp(head))
	}
	e.Expect(acc1Tok, 400, "POST", "/api/v1/finance/expenses/"+ex3+"/check", map[string]any{"ok": true}, "TestRule_3_2_NoSelfCheck")
	ex4 := submit(headTok, "10000", apptest.Day(0), true, 201)["id"].(string)
	e.Must(acc1Tok, 200, "POST", "/api/v1/finance/expenses/"+ex4+"/check", map[string]any{"ok": true})
	if len(tasks(headTok)) != 0 {
		t.Errorf("TestRule_3_2_NoSelfApproval (رئيس الحسابات ما توصله موافقة مصروفه)")
	}
	_ = ex3

	// ── ٤ الدوّار ──
	e.Expect(headTok, 400, "POST", "/api/v1/finance/petty", map[string]any{"nameAr": "صندوقي", "holderId": head, "ceiling": 100000}, "TestRule_4_2_NotForSelf")
	e.Expect(empTok, 404, "GET", "/api/v1/finance/petty-holders", nil, "قائمة الماسكين للحسابات")
	hs := e.Must(headTok, 200, "GET", "/api/v1/finance/petty-holders", nil)["list"].([]any)
	box := e.Must(headTok, 201, "POST", "/api/v1/finance/petty", map[string]any{"nameAr": "صندوق الميدان", "holderId": holder, "ceiling": 100000})["id"].(string)
	if n := len(e.Must(headTok, 200, "GET", "/api/v1/finance/petty-holders", nil)["list"].([]any)); n != len(hs)-1 {
		t.Errorf("اللي عنده صندوق يطلع من القائمة: %d من %d", n, len(hs))
	}
	e.Expect(headTok, 400, "POST", "/api/v1/finance/petty", map[string]any{"nameAr": "ثاني", "holderId": holder, "ceiling": 50000}, "ماسك صندوقين")
	spend := func(want int, amount int64, st, why string) {
		t.Helper()
		e.Expect(holderTok, want, "POST", "/api/v1/me/petty/spend", map[string]any{"amount": amount, "statement": st}, why)
	}
	spend(400, 1000, "اكل", "TestRule_4_1_StatementRequired")
	spend(201, 30000, "بنزين مولدة", "صرف ١")
	spend(201, 20000, "قطعة غيار", "صرف ٢")
	spend(400, 60000, "شراء أدوات", "TestRule_4_1_NoNegative (الباقي 50,000)")
	e.Expect(empTok, 200, "GET", "/api/v1/me/petty", nil, "بلا صندوق")
	mb := e.Must(holderTok, 200, "GET", "/api/v1/me/petty", nil)["box"].(map[string]any)
	if mb["balance"].(float64) != 50000 || mb["pending"].(float64) != 2 {
		t.Fatalf("رصيد الصندوق: %v", mb)
	}
	moves := mb["moves"].([]any)
	m1, m2 := int64(moves[1].(map[string]any)["id"].(float64)), int64(moves[0].(map[string]any)["id"].(float64))
	hActor := core.Actor{ID: holder, Kind: core.Staff}
	if _, err := fs.Settle(ctx, hActor, box, finance.SettleIn{Approve: []int64{m1}}); err == nil {
		t.Error("TestRule_4_2_HolderCannotSettle")
	}
	if err := fs.Topup(ctx, hActor, box, 1000, "تعبئة"); err == nil {
		t.Error("TestRule_4_2_HolderCannotTopup")
	}
	e.Expect(headTok, 400, "POST", "/api/v1/finance/petty/"+box+"/close", map[string]any{"reason": "نهاية الموسم"}, "التصفية بعد التسوية")
	e.Expect(headTok, 400, "POST", "/api/v1/finance/petty/"+box+"/settle", map[string]any{"reject": map[string]string{itoa(m2): ""}}, "رفض بلا سبب")
	r := e.Must(headTok, 200, "POST", "/api/v1/finance/petty/"+box+"/settle", map[string]any{"approve": []int64{m1}, "reject": map[string]string{itoa(m2): "ماكو إيصال"}})
	if r["refill"].(float64) != 30000 {
		t.Errorf("TestRule_4_2_SettleRefills: %v", r)
	}
	if b := e.Must(headTok, 200, "GET", "/api/v1/finance/petty/"+box, nil); b["balance"].(float64) != 80000 || b["pending"].(float64) != 0 {
		t.Errorf("الرصيد بعد التسوية (المرفوض ما يتعبّى): %v", b["balance"])
	}
	e.Expect(headTok, 400, "POST", "/api/v1/finance/petty/"+box+"/topup", map[string]any{"amount": 30000}, "TestRule_4_1_TopupWithinCeiling")
	e.Must(headTok, 200, "POST", "/api/v1/finance/petty/"+box+"/topup", map[string]any{"amount": 20000})
	e.Must(headTok, 200, "POST", "/api/v1/finance/petty/"+box+"/close", map[string]any{"reason": "الماسك انتقل"})
	spend(400, 1000, "بنزين مولدة", "الصندوق بالتصفية")
	decide(adminTok, "approve")
	var bal int64
	var st string
	e.DB.QueryRow(`SELECT (SELECT COALESCE(sum(amount), 0) FROM petty_moves WHERE box_id = b.id), b.status FROM petty_boxes b WHERE b.id = $1`, box).Scan(&bal, &st)
	if bal != 0 || st != "closed" {
		t.Errorf("TestRule_4_2_CloseRaises: %d %s", bal, st)
	}
	for _, q := range []string{`DELETE FROM petty_moves`, `UPDATE petty_moves SET amount = -1 WHERE kind = 'spend'`, `UPDATE petty_boxes SET status = 'active'`} {
		if _, err := e.DB.Exec(q); err == nil {
			t.Errorf("TestRule_4_Guards: %s", q)
		}
	}

	// ── ٥ السندات ──
	var cust, proj string
	tx, _ := e.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	tx.QueryRow(`INSERT INTO customers (kind, name, phone) VALUES ('person', 'علي حسن كاظم جواد', '07701234567') RETURNING id`).Scan(&cust)
	tx.QueryRow(`INSERT INTO projects (code, name_ar, customer_id, owner_id, created_by) VALUES ('PRJ-2026-0001', 'مشروع', $1, $2, $2) RETURNING id`, cust, e.OwnerActor().ID).Scan(&proj)
	tx.Commit()
	now := time.Now().In(time.FixedZone("BGW", 3*3600)).Format("2006-01-02T15:04")
	voucher := func(tok string, want int, body map[string]any, why string) map[string]any {
		t.Helper()
		body["paidAt"] = now
		code, out := e.Call(tok, "POST", "/api/v1/finance/vouchers", body)
		if code != want {
			t.Fatalf("%s: %d (المتوقع %d) %v", why, code, want, out)
		}
		return out
	}
	voucher(empTok, 404, map[string]any{"target": "external", "externalName": "شركة", "amount": 1, "recipient": "أحمد"}, "السندات للحسابات")
	voucher(acc1Tok, 400, map[string]any{"target": "project", "projectCode": "PRJ-1999-0001", "amount": 1, "recipient": "أحمد"}, "مشروع مو موجود")
	v1 := voucher(acc1Tok, 201, map[string]any{"target": "project", "projectCode": "prj-2026-0001", "amount": 150000, "recipient": "مقاول الكهرباء"}, "سند مشروع")
	if !strings.HasPrefix(v1["code"].(string), "PV-"+time.Now().Format("2006")+"-0001") {
		t.Errorf("TestRule_5_1_SerialFromDB: %v", v1["code"])
	}
	v2 := voucher(acc1Tok, 201, map[string]any{"target": "external", "externalName": "مكتب الإعلانات", "amount": 2000000, "recipient": "سعد"}, "فوگ السقف")
	vm := e.Must(acc1Tok, 200, "GET", "/api/v1/finance/vouchers", nil)
	if vm["issued"].(float64) != 150000 {
		t.Errorf("TestRule_5_2_OverLimitPending (المعلّق ما ينحسب): %v", vm["issued"])
	}
	decide(adminTok, "approve")
	if vm := e.Must(acc1Tok, 200, "GET", "/api/v1/finance/vouchers", nil); vm["issued"].(float64) != 2150000 {
		t.Errorf("TestRule_5_2_ApprovedIssued: %v", vm["issued"])
	}
	e.Expect(acc1Tok, 400, "POST", "/api/v1/finance/vouchers/"+v2["id"].(string)+"/cancel", map[string]any{}, "الإلغاء بسبب")
	e.Must(acc1Tok, 200, "POST", "/api/v1/finance/vouchers/"+v2["id"].(string)+"/cancel", map[string]any{"reason": "انصرف مرتين"})
	if vm := e.Must(acc1Tok, 200, "GET", "/api/v1/finance/vouchers", nil); vm["issued"].(float64) != 150000 || len(vm["list"].([]any)) != 2 {
		t.Errorf("TestRule_5_2_CancelledKeptNotCounted: %v", vm)
	}
	if _, err := e.DB.Exec(`UPDATE vouchers SET amount = 1`); err == nil {
		t.Error("TestRule_5_2_NoEdit")
	}
	v3 := voucher(acc1Tok, 201, map[string]any{"target": "project", "projectCode": "PRJ-2026-0001", "amount": 50000, "recipient": "مقاول ثاني"}, "سند مشروع ٢")
	e.Must(acc2Tok, 200, "POST", "/api/v1/finance/vouchers/"+v3["id"].(string)+"/cancel", map[string]any{"reason": "غلط بالمشروع"})
	// قبول النظام (finance): سجل السندات بترتيب الرقم (الأحدث فوگ) — حتى لو وقت الصرف المكتوب أقدم
	e.Must(acc1Tok, 201, "POST", "/api/v1/finance/vouchers", map[string]any{"target": "external", "externalName": "محطة الوقود", "amount": 30000, "recipient": "حسين", "paidAt": now[:8] + "01T00:00"})
	var codes []string
	for _, x := range e.Must(acc1Tok, 200, "GET", "/api/v1/finance/vouchers", nil)["list"].([]any) {
		codes = append(codes, x.(map[string]any)["code"].(string))
	}
	if len(codes) != 4 || !sort.SliceIsSorted(codes, func(i, j int) bool { return codes[i] > codes[j] }) {
		t.Errorf("TestAccept_Finance_VouchersByNumber: %v", codes)
	}
	m, err := ps.Materials(ctx, e.OwnerActor(), proj)
	if err != nil || m.Cost != 150000 || len(m.Lines) != 1 || m.Lines[0].Source != "voucher" {
		t.Errorf("TestRule_5_3_VoucherIntoProjectCost: %+v %v", m, err)
	}

	// ── ٦.٣ فحص الأرقام — للمالك ──
	var kind string
	tx, _ = e.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	tx.QueryRow(`INSERT INTO settings_items (kind, code, name_ar) VALUES ('booking_kinds', 'new', 'جديد') RETURNING id`).Scan(&kind)
	for _, b := range []struct{ status, invoice string }{{"done", ""}, {"closed", "INV-7"}, {"closed", " inv-7"}, {"closed", "INV-8"}} {
		if _, err := tx.Exec(`INSERT INTO bookings (customer_id, kind_id, status, appointment, shift, start_min, duration_minutes, done_at, invoice_no, closed_by) VALUES ($1, $2, $3, current_date, 'morning', 600, 60, now(), NULLIF($4, ''), $5)`, cust, kind, b.status, b.invoice, e.OwnerActor().ID); err != nil {
			t.Fatal(err)
		}
	}
	// دفعات مشروع بنفس المبلغ: المتقاربة (≤3 أيام) تطلع كأزواج متتالية، والبعيدة لا
	for _, off := range []int{0, 1, 2, 12} { // 4 دفعات: 3 متقاربة (سطرين متتاليين) + وحدة بعيدة
		if _, err := tx.Exec(`INSERT INTO project_payments (project_id, amount, paid_on, recorded_by) VALUES ($1, 77000, current_date - $2::int, $3)`, proj, off, e.OwnerActor().ID); err != nil {
			t.Fatal(err)
		}
	}
	tx.Commit()
	e.Expect(headTok, 404, "GET", "/api/v1/finance/checks", nil, "TestRule_6_3_OwnerOnly")
	e.Expect(O, 400, "POST", "/api/v1/authz/roles", map[string]any{"code": "checks", "nameAr": "دور الفحص", "actions": []string{"finance.checks"}}, "TestRule_6_3_OwnerOnly (ما ينعطى بدور)")
	groups := e.Must(O, 200, "GET", "/api/v1/finance/checks", nil)["list"].([]any)
	count := map[string]int{}
	for _, g := range groups {
		gm := g.(map[string]any)
		count[gm["key"].(string)] = len(gm["items"].([]any))
	}
	if count["done_no_invoice"] != 1 || count["duplicate_invoice"] != 1 || count["no_crew"] != 4 || count["duplicate_project_payment"] != 2 {
		t.Errorf("TestRule_6_3_Checks: %v", count)
	}
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}
