package finance_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"alamani/internal/apps/files"
	"alamani/internal/apps/finance"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/settings"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// مراجعة الهجوم (12-06) — كل إصلاح باسم الملاحظة.
func TestAttackReview(t *testing.T) {
	var fs *finance.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		notifications.Mount(rt, notifications.NewService(e.DB))
		settings.Mount(rt, &settings.Service{DB: e.DB})
		fs = finance.New(e.DB, wf, files.New(e.DB, t.TempDir()))
		finance.Mount(rt, fs)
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
	for p, r := range map[string]string{headPos: role("head", "finance.audit", "finance.approve", "finance.revenue", "finance.petty"), accPos: role("acc", "finance.audit")} {
		e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": p, "roleId": r, "scope": "unit"})
	}
	assign := func(acc, p string) {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}
	head, headTok := e.Staff("head", "رئيس الحسابات")
	acc, accTok := e.Staff("acc", "محاسب")
	admin, adminTok := e.Staff("admin1", "مدير الإدارة")
	holder, holderTok := e.Staff("holder", "ماسك الصندوق")
	coord, _ := e.Staff("coord", "منسق")
	leader, _ := e.Staff("leader", "ليدر")
	assign(head, headPos)
	assign(acc, accPos)
	assign(admin, adminPos)
	accActor := core.Actor{ID: acc, Kind: core.Staff}

	owner := e.OwnerActor().ID
	var cust, kind, svc, item, price string
	tx, _ := e.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	tx.QueryRow(`INSERT INTO settings_items (kind, code, name_ar) VALUES ('booking_kinds', 'new', 'جديد') RETURNING id`).Scan(&kind)
	tx.QueryRow(`INSERT INTO customers (kind, name, phone) VALUES ('person', 'علي حسن كاظم جواد', '07701234567') RETURNING id`).Scan(&cust)
	tx.QueryRow(`INSERT INTO services (code, name_ar, category) VALUES ('cam', 'كاميرات', 'cctv') RETURNING id`).Scan(&svc)
	tx.QueryRow(`INSERT INTO service_price_items (service_id, code, name_ar, mode) VALUES ($1, 'install', 'تنصيب', 'fixed') RETURNING id`, svc).Scan(&item)
	tx.QueryRow(`INSERT INTO service_prices (item_id, params, valid_from, reason) VALUES ($1, '{"price":100000}', current_date, 'أول سعر') RETURNING id`, item).Scan(&price)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	// حجز منجز (أو مسكّر بالورق) ببند 100,000
	booking := func(status, invoice string) string {
		t.Helper()
		var id string
		tx, _ := e.DB.Begin()
		tx.Exec(`SET LOCAL session_replication_role = replica`)
		if err := tx.QueryRow(`INSERT INTO bookings (customer_id, kind_id, status, appointment, shift, start_min, duration_minutes, done_at, invoice_no, closed_by)
			VALUES ($1, $2, $3, current_date, 'morning', 600, 60, CASE WHEN $3 IN ('done','closed') THEN now() END, NULLIF($4, ''), CASE WHEN $3 = 'closed' THEN $5::uuid END) RETURNING id`,
			cust, kind, status, invoice, owner).Scan(&id); err != nil {
			t.Fatal(err)
		}
		tx.Exec(`INSERT INTO booking_lines (booking_id, service_id, item_code, item_name, qty, price_id, total, added_by) VALUES ($1, $2, 'install', 'تنصيب', 1, $3, 100000, $4)`, id, svc, price, owner)
		tx.Exec(`INSERT INTO booking_crew (booking_id, account_id, role, assigned_by) VALUES ($1, $2, 'leader', $3)`, id, leader, owner)
		tx.Exec(`INSERT INTO booking_events (booking_id, kind, from_status, to_status, data, by_id) VALUES ($1, 'status', 'new', 'confirmed', '{"crew":[]}', $2)`, id, coord)
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		return id
	}
	// نفس اللي يسويه bookings.Reopen بالقاعدة، والإنجاز من جديد
	reopen := func(b string) {
		t.Helper()
		if _, err := e.DB.Exec(`UPDATE bookings SET status = 'in_progress', round = round + 1, done_at = NULL, invoice_no = NULL, resolution = NULL, closed_by = NULL WHERE id = $1`, b); err != nil {
			t.Fatal(err)
		}
	}
	finish := func(b string) { // الإنجاز بالتطبيق يحتاج تقرير — هنا مباشرة
		t.Helper()
		tx, _ := e.DB.Begin()
		tx.Exec(`SET LOCAL session_replication_role = replica`)
		if _, err := tx.Exec(`UPDATE bookings SET status = 'done', done_at = now() WHERE id = $1`, b); err != nil {
			t.Fatal(err)
		}
		tx.Commit()
	}
	audit := func(tok, b string, want int, body map[string]any, why string) {
		t.Helper()
		e.Expect(tok, want, "PUT", "/api/v1/finance/audits/"+b, body, why)
	}
	approve := func(tok, b string, want int, inv, why string) {
		t.Helper()
		e.Expect(tok, want, "POST", "/api/v1/finance/audits/"+b+"/approve", map[string]any{"invoiceNo": inv}, why)
	}
	creditOf := func(b string) (id string, amount, paid int64, status string) {
		t.Helper()
		if err := e.DB.QueryRow(`SELECT c.id, c.amount, (SELECT COALESCE(sum(p.amount), 0) FROM credit_payments p WHERE p.credit_id = c.id AND p.status = 'active'), c.status
			FROM credits c WHERE c.booking_id = $1 AND c.status <> 'void'`, b).Scan(&id, &amount, &paid, &status); err != nil {
			t.Fatal(err)
		}
		return
	}
	revenue := func() float64 {
		return e.Must(headTok, 200, "GET", "/api/v1/finance/revenue?from="+apptest.Day(0)+"&to="+apptest.Day(0), nil)["bookings"].(float64)
	}

	// ── C1: دفعات الآجل بنفس اللحظة ما تعبر الباقي، والكامل يسكّره ──
	bc := booking("done", "")
	audit(accTok, bc, 200, map[string]any{"verdict": "match", "kind": "credit", "received": 40000}, "آجل")
	approve(headTok, bc, 200, "", "اعتماد الآجل")
	crID, _, _, _ := creditOf(bc)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			fs.Pay(ctx, accActor, crID, finance.PayIn{Amount: 20000, PaidOn: apptest.Day(0), Note: "سباق"})
		}()
	}
	close(start)
	wg.Wait()
	if _, amount, paid, st := creditOf(bc); paid != amount || st != "paid" {
		t.Errorf("TestFix_C1_ConcurrentPaymentsNoOverpay: المدفوع %d من %d (%s)", paid, amount, st)
	}
	// ترتيب ثابت: معاملة ثانية ماسكة القفل وتسجل دفعة، والدفعة اللي تنتظر لازم تشوفها
	bc2 := booking("done", "")
	audit(accTok, bc2, 200, map[string]any{"verdict": "match", "kind": "credit", "received": 40000}, "آجل ٢")
	approve(headTok, bc2, 200, "", "اعتماد الآجل ٢")
	cr2, _, _, _ := creditOf(bc2)
	tx, _ = e.DB.Begin()
	tx.Exec(`SELECT 1 FROM credits WHERE id = $1 FOR UPDATE`, cr2)
	if _, err := tx.Exec(`INSERT INTO credit_payments (credit_id, amount, paid_on, by_id) VALUES ($1, 50000, current_date, $2)`, cr2, acc); err != nil {
		t.Fatal(err)
	}
	done := make(chan error)
	go func() { done <- fs.Pay(ctx, accActor, cr2, finance.PayIn{Amount: 50000, PaidOn: apptest.Day(0)}) }()
	time.Sleep(300 * time.Millisecond)
	tx.Commit()
	if err := <-done; err == nil {
		t.Error("TestFix_C1_WaitingPaymentSeesCommitted: دفعة 50,000 انقبلت والباقي 10,000")
	}
	if _, err := e.DB.Exec(`INSERT INTO credit_payments (credit_id, amount, paid_on, by_id) VALUES ($1, 20000, current_date, $2)`, cr2, acc); err == nil {
		t.Error("TestFix_C1_DBGuardNoOverpay: القاعدة قبلت دفعة تعبر الباقي")
	}

	// ── C1 (الدوّار): طلب التصفية اللي ينتظر القفل يشوف الصرف اللي هسه انسجل ──
	box := e.Must(headTok, 201, "POST", "/api/v1/finance/petty", map[string]any{"nameAr": "صندوق الميدان", "holderId": holder, "ceiling": 100000})["id"].(string)
	tx, _ = e.DB.Begin()
	tx.Exec(`SELECT 1 FROM petty_boxes WHERE id = $1 FOR UPDATE`, box)
	if _, err := tx.Exec(`INSERT INTO petty_moves (box_id, kind, amount, statement, review, by_id) VALUES ($1, 'spend', -5000, 'بنزين مولدة', 'pending', $2)`, box, holder); err != nil {
		t.Fatal(err)
	}
	go func() {
		done <- fs.RequestClose(ctx, core.Actor{ID: head, Kind: core.Staff}, box, "الماسك انتقل")
	}()
	time.Sleep(300 * time.Millisecond)
	tx.Commit()
	if err := <-done; err == nil {
		t.Error("TestFix_C1_PettyCloseSeesPendingSpend: التصفية انطلبت وبالصندوق صرف معلّق")
	}

	// ── C2: ماسك الصندوق ما يسحب تصفية فتحها رئيس الحسابات ──
	var mv int64
	e.DB.QueryRow(`SELECT id FROM petty_moves WHERE box_id = $1 AND review = 'pending'`, box).Scan(&mv)
	e.Must(headTok, 200, "POST", "/api/v1/finance/petty/"+box+"/settle", map[string]any{"approve": []int64{mv}})
	e.Must(headTok, 200, "POST", "/api/v1/finance/petty/"+box+"/close", map[string]any{"reason": "الماسك انتقل"})
	reqs := e.Must(holderTok, 200, "GET", "/api/v1/me/approvals/requests", nil)["list"].([]any)
	if len(reqs) != 1 {
		t.Fatalf("طلب التصفية باسم الماسك: %v", reqs)
	}
	// الجولة الثانية: زر السحب ما يطلع للماسك، والسحب 404 (مثل كل رفض)، والطلب بلا رابط لصفحة الدوّار (ما يفتحها)
	if r0 := reqs[0].(map[string]any); r0["canWithdraw"] != false || r0["link"] != nil {
		t.Errorf("TestFix_C2_NoWithdrawButtonForHolder: canWithdraw=%v link=%v", r0["canWithdraw"], r0["link"])
	}
	e.Expect(holderTok, 404, "POST", "/api/v1/me/approvals/requests/"+reqs[0].(map[string]any)["id"].(string)+"/withdraw", map[string]any{"note": "ما اريد"}, "TestFix_C2_HolderCannotWithdrawClosure")
	var bst, wst string
	e.DB.QueryRow(`SELECT b.status, r.status FROM petty_boxes b JOIN workflow_requests r ON r.subject_id = b.id::text WHERE b.id = $1`, box).Scan(&bst, &wst)
	if bst != "closing" || wst != "pending" {
		t.Errorf("TestFix_C2_HolderCannotWithdrawClosure: الصندوق %s والطلب %s", bst, wst)
	}
	ts := e.Must(adminTok, 200, "GET", "/api/v1/me/approvals/tasks", nil)["list"].([]any)
	if len(ts) != 1 {
		t.Fatalf("التصفية عند الإدارة: %v", ts)
	}
	e.Must(adminTok, 200, "POST", "/api/v1/me/approvals/tasks/"+ts[0].(map[string]any)["id"].(string)+"/decide", map[string]string{"decision": "approve", "note": "تمام"})
	if e.DB.QueryRow(`SELECT status FROM petty_boxes WHERE id = $1`, box).Scan(&bst); bst != "closed" {
		t.Errorf("TestFix_C2_ManagementStillDecides: %s", bst)
	}

	// ── C27: اللي دقق ما يعتمد (إلا المالك) ──
	bs := booking("done", "")
	audit(headTok, bs, 200, map[string]any{"verdict": "match", "received": 100000}, "رئيس الحسابات يدقق")
	if d := e.Must(headTok, 200, "GET", "/api/v1/finance/audits/"+bs, nil); d["selfAudited"] != true {
		t.Errorf("TestFix_C27_SelfAuditedFlag: %v", d["selfAudited"])
	}
	approve(headTok, bs, 400, "INV-S1", "TestFix_C27_NoSelfApproval")
	if _, err := e.DB.Exec(`UPDATE booking_audits SET version = version + 1, status = 'approved', invoice_no = 'INV-S1', approved_by = audited_by, approved_at = now() WHERE booking_id = $1`, bs); err == nil {
		t.Error("TestFix_C27_DBGuard: القاعدة قبلت اعتماد اللي دقق")
	}
	audit(accTok, bs, 200, map[string]any{"verdict": "match", "received": 100000}, "المحاسب يعدّل")
	approve(headTok, bs, 200, "INV-S1", "TestFix_C27_OtherApproves")
	bo := booking("done", "")
	audit(O, bo, 200, map[string]any{"verdict": "match", "received": 100000}, "المالك يدقق")
	approve(O, bo, 200, "INV-O1", "TestFix_C27_OwnerExempt")

	// ── C38 + C42: الحجز المعتمد المنعاد فتحه ينسحب من الإيراد، ويطلع بقوائم الاعتماد بلا 500 ──
	rev := revenue()
	reopen(bs)
	if r := revenue(); r != rev-100000 {
		t.Errorf("TestFix_C38_ReopenedNotRevenue: %v (قبل %v)", r, rev)
	}
	e.Expect(headTok, 200, "GET", "/api/v1/finance/audits?list=approved&from="+apptest.Day(0)+"&to="+apptest.Day(0), nil, "TestFix_C42_ApprovedListLoads")
	e.Expect(headTok, 200, "GET", "/api/v1/finance/audits?list=all&from="+apptest.Day(-30)+"&to="+apptest.Day(0), nil, "TestFix_LeaderInvoices_AllLoads")
	e.Expect(headTok, 400, "GET", "/api/v1/finance/audits?list=all", nil, "TestFix_LeaderInvoices_NeedsRange")
	d := e.Must(headTok, 200, "GET", "/api/v1/finance/audits/"+bs, nil)
	if d["doneAt"] != nil || d["stale"] != true {
		t.Errorf("TestFix_C42_DetailOfReopened: %v %v", d["doneAt"], d["stale"])
	}
	found := false
	for _, x := range e.Must(headTok, 200, "GET", "/api/v1/finance/audits?list=approval", nil)["list"].([]any) {
		found = found || x.(map[string]any)["bookingId"] == bs
	}
	if !found {
		t.Error("TestFix_C38_ReopenedApprovedInApprovalQueue (رئيس الحسابات يشوفه حتى يسحب)")
	}
	e.Must(headTok, 200, "POST", "/api/v1/finance/audits/"+bs+"/withdraw", map[string]any{"reason": "انعاد فتحه"})
	bLive := booking("confirmed", "")
	e.Expect(accTok, 404, "GET", "/api/v1/finance/audits/"+bLive, nil, "TestFix_C42_NotAuditable404")
	e.Expect(accTok, 404, "GET", "/api/v1/finance/audits/00000000-0000-0000-0000-000000000009", nil, "مو موجود")

	// ── C26: آجل بيه دفعة حقيقية ينتقل للتدقيق الجديد بعد إعادة الفتح (بلا إلغاء الدفعة) ──
	bk := booking("done", "")
	audit(accTok, bk, 200, map[string]any{"verdict": "match", "kind": "credit", "received": 40000}, "آجل")
	approve(headTok, bk, 200, "", "اعتماد الآجل")
	ck, _, _, _ := creditOf(bk)
	e.Must(accTok, 201, "POST", "/api/v1/finance/credits/"+ck+"/payments", map[string]any{"amount": 10000, "paidOn": apptest.Day(0)})
	e.Expect(headTok, 400, "POST", "/api/v1/finance/audits/"+bk+"/withdraw", map[string]any{"reason": "غلط"}, "قبل إعادة الفتح: آجل بيه دفعات ما ينسحب")
	reopen(bk)
	e.Must(headTok, 200, "POST", "/api/v1/finance/audits/"+bk+"/withdraw", map[string]any{"reason": "انعاد فتحه"})
	if id, _, paid, _ := creditOf(bk); id != ck || paid != 10000 {
		t.Errorf("TestFix_C26_WithdrawKeepsPaidCredit: %s %d", id, paid)
	}
	finish(bk)
	audit(accTok, bk, 400, map[string]any{"verdict": "match", "kind": "normal", "received": 100000}, "TestFix_C26_StaysCredit")
	audit(accTok, bk, 400, map[string]any{"verdict": "match", "kind": "credit", "received": 95000}, "TestFix_C26_NotBelowPaid (الباقي 5,000 والمدفوع 10,000)")
	audit(accTok, bk, 200, map[string]any{"verdict": "match", "kind": "credit", "received": 30000}, "تدقيق الجولة الجديدة")
	approve(headTok, bk, 200, "", "TestFix_C26_ReapproveCarriesCredit")
	if id, amount, paid, st := creditOf(bk); id != ck || amount != 70000 || paid != 10000 || st != "open" {
		t.Errorf("TestFix_C26_ReapproveCarriesCredit: %s %d %d %s", id, amount, paid, st)
	}
	var cancelled int
	e.DB.QueryRow(`SELECT count(*) FROM credit_payments WHERE credit_id = $1 AND status = 'cancelled'`, ck).Scan(&cancelled)
	if cancelled != 0 {
		t.Errorf("TestFix_C26_NoCancelledPayment: %d", cancelled)
	}
	if _, err := e.DB.Exec(`UPDATE credits SET amount = 1 WHERE id = $1`, ck); err == nil {
		t.Error("TestFix_C26_AmountFixedOutsideCarry")
	}

	// ── C44: رقم الفاتورة بين ورق الحجز والاعتماد، بلا فرق حروف وفراغات ──
	booking("closed", "inv 1001")
	bi := booking("done", "")
	audit(accTok, bi, 200, map[string]any{"verdict": "match", "received": 100000}, "مطابق")
	approve(headTok, bi, 400, "INV 1001", "TestFix_C44_InvoiceAcrossSources (ورق حجز ثاني)")
	approve(headTok, bi, 400, "inv1001 ", "TestFix_C44_InvoiceIgnoresSpaces")
	approve(headTok, bi, 400, "INV-O1", "رقم معتمد على حجز ثاني")
	// الجولة الثانية: نفس المفتاح بكل مكان — فواصل، حروف عريضة، أرقام عربية، حروف اتجاه
	approve(headTok, bi, 400, "inv-1001", "TestFix_C44_SeparatorsAtApproval")
	approve(headTok, bi, 400, "ＩＮＶ 1001", "TestFix_C44_FullWidthInvoice")
	approve(headTok, bi, 400, "INV–١٠٠١", "TestFix_C44_ArabicDigitsAndDash")
	approve(headTok, bi, 400, "INV\u200f1001", "TestFix_C44_InvisibleChars")
	approve(headTok, bi, 200, "inv-55", "رقم جديد")
	// ورق حجز ثاني برقم معتمد (أو بشكل ثاني منه) ينرفض بالقاعدة — رسالة الحجوزات
	bp := booking("done", "")
	for _, inv := range []string{"INV 55", "ｉｎｖ／５５"} {
		if _, err := e.DB.Exec(`UPDATE bookings SET status = 'closed', invoice_no = $2, closed_by = $3 WHERE id = $1`, bp, inv, owner); err == nil || !strings.Contains(err.Error(), "bookings: رقم الفاتورة مستعمل على الحجز") {
			t.Errorf("TestFix_C44_PaperworkChecksApproved (%s): %v", inv, err)
		}
	}
	if _, err := e.DB.Exec(`UPDATE bookings SET status = 'closed', invoice_no = 'inv 1001 ' WHERE id = $1`, bp); err == nil {
		t.Error("TestFix_C44_PaperworkChecksPaperwork: ورق حجز ثاني بنفس الرقم انقبل")
	}
	// اعتمادين سوا بنفس الرقم (بشكلين) على حجزين: واحد بس يعبر
	ra, rb := booking("done", ""), booking("done", "")
	audit(accTok, ra, 200, map[string]any{"verdict": "match", "received": 100000}, "مطابق")
	audit(accTok, rb, 200, map[string]any{"verdict": "match", "received": 100000}, "مطابق")
	tx, _ = e.DB.Begin()
	if _, err := tx.Exec(`UPDATE booking_audits SET version = version + 1, status = 'approved', invoice_no = 'RACE-77', approved_by = $2, approved_at = now() WHERE booking_id = $1`, ra, owner); err != nil {
		t.Fatal(err)
	}
	go func() { done <- fs.Approve(ctx, core.Actor{ID: head, Kind: core.Staff}, rb, "race 77") }()
	time.Sleep(300 * time.Millisecond)
	tx.Commit()
	if err := <-done; err == nil || !strings.Contains(err.Error(), "رقم الفاتورة مستعمل") {
		t.Errorf("TestFix_C44_ConcurrentApprovalsSameKey: %v", err)
	}
	booking("closed", "INV/55") // قديم قبل الحماية (بلا trigger) — فحص الأرقام يلگاه

	// ── L30 + C44 بفحص الأرقام (للمالك) ──
	bh := booking("done", "")
	audit(accTok, bh, 200, map[string]any{"verdict": "match", "received": 150000}, "مستلم أكبر من المتوقع")
	approve(headTok, bh, 200, "INV-H1", "اعتماد")
	got := map[string][]string{}
	for _, g := range e.Must(O, 200, "GET", "/api/v1/finance/checks", nil)["list"].([]any) {
		gm := g.(map[string]any)
		for _, it := range gm["items"].([]any) {
			got[gm["key"].(string)] = append(got[gm["key"].(string)], it.(map[string]any)["detail"].(string))
		}
	}
	if len(got["received_over_expected"]) != 1 {
		t.Errorf("TestFix_L30_ReceivedOverExpected: %v", got["received_over_expected"])
	}
	if len(got["duplicate_invoice"]) != 1 || strings.Count(got["duplicate_invoice"][0], "BK-") != 2 {
		t.Errorf("TestFix_C44_ChecksBothSources (inv-55 معتمد ويا INV/55 بالورق): %v", got["duplicate_invoice"])
	}

	// ── C44 جولة ٣: المفتاح حروف وأرقام بس — كل رمز مخفي أو فاصل ينشال، والرقم الفارغ ينرفض ──
	headActor := core.Actor{ID: head, Kind: core.Staff}
	approveErr := func(b, inv, want, why string) {
		t.Helper()
		if err := fs.Approve(ctx, headActor, b, inv); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s (%+q): %v", why, inv, err)
		}
	}
	b3 := booking("done", "")
	audit(accTok, b3, 200, map[string]any{"verdict": "match", "received": 100000}, "مطابق")
	// BK بورق «inv 1001» ومعتمد «INV-1001» من فوگ — كل شكل من هذني نفس الرقم
	for _, inv := range []string{"inv\u20601001", "inv\u061c1001", "inv\u034f1001", "inv\u180e1001", "inv\u20621001", "inv\u31641001",
		"inv\u115f1001", "inv\u11601001", "inv\uffa01001", "inv\u206f1001", "inv\u00ad1001", "\ufeffinv1001", "inv\u202e1001\u202c", "inv\U000e00201001",
		"inv(1001)", "inv*1001", "inv~1001", "inv'1001", "inv\u00b71001", "inv\u00ab1001\u00bb", "inv\"1001\"", "inv&1001", "inv%1001", "inv!1001", "inv\u20131001",
		"inv\u0640\u06401001", "inv\ufe0f1001", "\u24d8\u24dd\u24e51001", "INV\u0661\u0660\u0660\u0661", "inv\u06f1\u06f0\u06f0\u06f1", "\U0001d422\U0001d427\U0001d42f\U0001d7cf\U0001d7ce\U0001d7ce\U0001d7cf", "\uff29\uff2e\uff36\uff11\uff10\uff10\uff11"} {
		approveErr(b3, inv, "رقم الفاتورة مستعمل على الحجز", "TestFix_C44_R3_SameKeyRejected")
	}
	for _, inv := range []string{"\u200b", "\u061c\u2060", "\u0640\u0640\u0640", "--", "( )", "\u3164", "#", "\u034f"} {
		approveErr(b3, inv, "رقم الفاتورة لازم بيه حرف أو رقم", "TestFix_C44_R3_EmptyKeyRejected")
	}
	// القاعدة بنفسها (بلا فحص Go): الاعتماد والورق
	if _, err := e.DB.Exec(`UPDATE booking_audits SET version = version + 1, status = 'approved', invoice_no = E'\u200b', approved_by = $2, approved_at = now() WHERE booking_id = $1`, b3, owner); err == nil || !strings.Contains(err.Error(), "finance: رقم الفاتورة لازم بيه حرف أو رقم") {
		t.Errorf("TestFix_C44_R3_EmptyKeyTriggerApproval: %v", err)
	}
	for inv, want := range map[string]string{"\u200b\u061c": "bookings: رقم الفاتورة لازم بيه حرف أو رقم", "inv\u061c1001": "bookings: رقم الفاتورة مستعمل على الحجز", "INV(1001)": "bookings: رقم الفاتورة مستعمل على الحجز"} {
		if _, err := e.DB.Exec(`UPDATE bookings SET status = 'closed', invoice_no = $2, closed_by = $3 WHERE id = $1`, b3, inv, owner); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("TestFix_C44_R3_PaperworkTrigger (%+q): %v", inv, err)
		}
	}
	// الشغل الصحيح يبقى: رقم جديد (حروف عربية وأرقام عربية) ينعتمد، وشكله الثاني على حجز ثاني ينرفض
	approve(headTok, b3, 200, "ف-\u0661\u0660\u0660\u0663", "TestFix_C44_R3_ArabicInvoiceStillWorks")
	b4 := booking("done", "")
	audit(accTok, b4, 200, map[string]any{"verdict": "match", "received": 100000}, "مطابق")
	approveErr(b4, "ف 1003", "رقم الفاتورة مستعمل على الحجز", "TestFix_C44_R3_ArabicSameKey")
	approveErr(b4, "ف\u064e(1003)", "رقم الفاتورة مستعمل على الحجز", "TestFix_C44_R3_ArabicMarksIgnored")
	approve(headTok, b4, 200, "inv 1004", "رقم جديد")
	// بيانات قبل الإصلاح (بلا trigger): نفس الرقم برمز مخفي، ورقم فارغ — فحص الأرقام يلگاهم
	booking("closed", "INV\u061cH1")
	booking("closed", "\u200b")
	got = map[string][]string{}
	for _, g := range e.Must(O, 200, "GET", "/api/v1/finance/checks", nil)["list"].([]any) {
		gm := g.(map[string]any)
		for _, it := range gm["items"].([]any) {
			got[gm["key"].(string)] = append(got[gm["key"].(string)], it.(map[string]any)["ref"].(string)+" "+it.(map[string]any)["detail"].(string))
		}
	}
	if len(got["duplicate_invoice"]) != 2 {
		t.Errorf("TestFix_C44_R3_ChecksHiddenChars (INV\u061cH1 = INV-H1): %v", got["duplicate_invoice"])
	}
	if n := strings.Count(strings.Join(got["done_no_invoice"], "|"), "رقم الفاتورة فارغ"); n != 1 {
		t.Errorf("TestFix_C44_R3_ChecksBlankInvoice: %v", got["done_no_invoice"])
	}

	// مراجعة الهجوم L39: محد ماسك finance.monitor ← بلاغ «غير مطابق» يوصل المالك، ويفتحه من الصندوق (قراءة)
	bf := booking("done", "")
	audit(accTok, bf, 200, map[string]any{"verdict": "price_error", "received": 80000, "note": "السعر غلط بالبند"}, "خطأ بالسعر")
	var link string
	e.DB.QueryRow(`SELECT link FROM notifications WHERE account_id = $1 AND title LIKE 'تدقيق %خطأ%'`, owner).Scan(&link)
	if link != "/admin/finance-monitor" {
		t.Errorf("TestFix_L39_FlagReachesOwner: %q", link)
	}
	if d := e.Must(O, 200, "GET", "/api/v1/finance/monitor/"+bf, nil); d["verdict"] != "price_error" {
		t.Errorf("TestFix_L39_MonitorOpens: %v", d)
	}
	e.Must(O, 200, "GET", "/api/v1/finance/monitor/"+bf+"/field", nil)
}
