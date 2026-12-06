package finance_test

import (
	"context"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"alamani/internal/apps/finance"
	"alamani/internal/apps/notifications"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

func TestFinance(t *testing.T) {
	var fs *finance.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		notifications.Mount(rt, notifications.NewService(e.DB))
		fs = finance.New(e.DB, nil, nil)
		finance.Mount(rt, fs)
	})
	O, ctx := e.Owner, context.Background()

	// ── الهيكل: الحسابات (رئيس + محاسبين) · المراقبة ──
	u := e.Unit("admin_accounts", "admin_monitoring")
	pos := func(unit, kind, code string, rank int) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": rank, "allowsMultiple": true})["id"].(string)
	}
	headPos, accPos, monPos := pos(u["admin_accounts"], "unit_manager", "acc_head", 60), pos(u["admin_accounts"], "employee", "accountant", 10), pos(u["admin_monitoring"], "employee", "monitor", 10)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	for p, r := range map[string]string{headPos: role("head", "finance.audit", "finance.approve", "finance.revenue"), accPos: role("acc", "finance.audit"), monPos: role("mon", "finance.monitor")} {
		e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": p, "roleId": r, "scope": "unit"})
	}
	assign := func(acc, p string) {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}
	head, headTok := e.Staff("head", "رئيس الحسابات")
	acc1, acc1Tok := e.Staff("acc1", "محاسب ١")
	acc2, acc2Tok := e.Staff("acc2", "محاسب ٢")
	mon, monTok := e.Staff("mon", "مراقب")
	coord, _ := e.Staff("coord", "منسق")
	leader, _ := e.Staff("leader", "ليدر")
	_, zaidTok := e.Staff("zaid", "زيد")
	assign(head, headPos)
	assign(acc1, accPos)
	assign(acc2, accPos)
	assign(mon, monPos)
	_ = acc2

	// ── حجوزات منجزة (مباشرة بالقاعدة): بند بـ100,000 لكل حجز ──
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
	booking := func(status, invoice string) (string, string) {
		t.Helper()
		var id, code string
		tx, _ := e.DB.Begin()
		tx.Exec(`SET LOCAL session_replication_role = replica`)
		err := tx.QueryRow(`INSERT INTO bookings (customer_id, kind_id, status, appointment, shift, start_min, duration_minutes, done_at, invoice_no, closed_by)
			VALUES ($1, $2, $3, current_date, 'morning', 600, 60, CASE WHEN $3 IN ('done','closed') THEN now() END, NULLIF($4, ''), CASE WHEN $3 = 'closed' THEN $5::uuid END) RETURNING id, code`,
			cust, kind, status, invoice, owner).Scan(&id, &code)
		if err != nil {
			t.Fatal(err)
		}
		tx.Exec(`INSERT INTO booking_lines (booking_id, service_id, item_code, item_name, qty, price_id, total, added_by) VALUES ($1, $2, 'install', 'تنصيب', 1, $3, 100000, $4)`, id, svc, price, owner)
		tx.Exec(`INSERT INTO booking_crew (booking_id, account_id, role, assigned_by) VALUES ($1, $2, 'leader', $3)`, id, leader, owner)
		tx.Exec(`INSERT INTO booking_events (booking_id, kind, from_status, to_status, data, by_id) VALUES ($1, 'status', 'new', 'confirmed', '{"crew":[]}', $2)`, id, coord)
		// مراجعة 12-04: «الزبون رد» بعدين (بلا crew) من غير المنسّق ما ياخذ الإيراد
		tx.Exec(`INSERT INTO booking_events (booking_id, kind, from_status, to_status, by_id) VALUES ($1, 'status', 'waiting', 'confirmed', $2)`, id, owner)
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		return id, code
	}
	b1, _ := booking("done", "")
	b2, _ := booking("closed", "INV-100")
	b3, c3 := booking("done", "")
	b4, _ := booking("done", "")
	b5, _ := booking("done", "")
	bLive, _ := booking("confirmed", "")

	// ── ١.١ التدقيق للمنجز بس ──
	e.Expect(zaidTok, 404, "GET", "/api/v1/finance/audits", nil, "التدقيق للحسابات")
	todo := e.Must(acc1Tok, 200, "GET", "/api/v1/finance/audits", nil)["list"].([]any)
	if len(todo) != 5 || todo[0].(map[string]any)["expected"].(float64) != 100000 || todo[0].(map[string]any)["leader"] != "ليدر" {
		t.Fatalf("TestRule_1_1_DoneOnly (5 منجز من 6): %d %v", len(todo), todo[0])
	}
	audit := func(tok, b string, want int, body map[string]any, why string) {
		t.Helper()
		e.Expect(tok, want, "PUT", "/api/v1/finance/audits/"+b, body, why)
	}
	audit(acc1Tok, bLive, 400, map[string]any{"verdict": "match", "received": 100000}, "TestRule_1_1_DoneOnly (حجز ما انجز)")
	audit(acc1Tok, b1, 400, map[string]any{"verdict": "mismatch", "received": 90000}, "TestRule_1_1_NoteRequired")
	audit(acc1Tok, b1, 400, map[string]any{"verdict": "match", "received": -1}, "سالب")
	audit(acc1Tok, b1, 200, map[string]any{"verdict": "mismatch", "received": 90000, "note": "الزبون دفع 90 بس والليدر ما گال"}, "غير مطابق")
	audit(acc1Tok, b2, 200, map[string]any{"verdict": "match", "received": 100000}, "مطابق (بيه ورق)")
	audit(acc1Tok, b3, 200, map[string]any{"verdict": "match", "received": 100000}, "مطابق بلا ورق")
	audit(acc1Tok, b4, 400, map[string]any{"verdict": "match", "kind": "credit", "received": 100000}, "آجل بلا باقي")
	audit(acc2Tok, b4, 200, map[string]any{"verdict": "match", "kind": "credit", "received": 40000}, "آجل")
	audit(acc2Tok, b5, 400, map[string]any{"verdict": "match", "kind": "free", "received": 5000, "note": "هدية"}, "TestRule_1_2_FreeIsZero")
	audit(acc2Tok, b5, 400, map[string]any{"verdict": "match", "kind": "free", "received": 0}, "TestRule_1_2_FreeNeedsReason")
	audit(acc2Tok, b5, 200, map[string]any{"verdict": "match", "kind": "free", "received": 0, "note": "زبون VIP — صيانة على حسابنا"}, "مجاني")

	// ١.٤ البلاغ يروح للمراقبة، والمحاسب يشوف بلاغاته هو
	var flagged int
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND title LIKE 'تدقيق %غير مطابق%'`, mon).Scan(&flagged)
	if flagged != 1 {
		t.Errorf("TestRule_1_1_MismatchToMonitor: %d", flagged)
	}
	if n := len(e.Must(acc1Tok, 200, "GET", "/api/v1/finance/audits?list=mine", nil)["list"].([]any)); n != 1 {
		t.Errorf("TestRule_1_4_OwnReports (محاسب ١): %d", n)
	}
	if n := len(e.Must(acc2Tok, 200, "GET", "/api/v1/finance/audits?list=mine", nil)["list"].([]any)); n != 0 {
		t.Errorf("TestRule_1_4_OwnReports (محاسب ٢ ما يشوف بلاغات غيره): %d", n)
	}
	box := e.Must(monTok, 200, "GET", "/api/v1/finance/monitor", nil)["list"].([]any)
	if len(box) != 1 || box[0].(map[string]any)["leader"] != "ليدر" {
		t.Errorf("TestRule_1_4_MonitorSeesAllWithLeader: %v", box)
	}
	e.Expect(acc1Tok, 404, "GET", "/api/v1/finance/monitor", nil, "الصندوق للمراقبة")
	// مراجعة الهجوم L39: «فتح» بالصندوق — المراقبة تقرا الحجز المبلّغ بس (بلا finance.audit)، والمطابق 404
	if d := e.Must(monTok, 200, "GET", "/api/v1/finance/monitor/"+b1, nil); d["verdict"] != "mismatch" || len(d["lines"].([]any)) == 0 {
		t.Errorf("TestFix_L39_MonitorOpensFlagged: %v", d)
	}
	e.Expect(monTok, 404, "GET", "/api/v1/finance/monitor/"+b2, nil, "TestFix_L39_MonitorOnlyFlagged (مطابق)")
	e.Expect(monTok, 404, "GET", "/api/v1/finance/audits/"+b1, nil, "المراقبة ما تدقق")
	e.Expect(acc1Tok, 404, "GET", "/api/v1/finance/monitor/"+b1, nil, "المحاسب مو مراقبة")
	// ١.٤ «المحاسب يشوف تقارير العمل حتى يطابق»: تقرير الليدر من شاشة التدقيق — للحجز اللي بالتدقيق بس
	if _, err := e.DB.Exec(`INSERT INTO booking_reports (booking_id, round, outcome, problems, site_cleaned, customer_informed, by_id) VALUES ($1, 1, 'complete', 'الزبون دفع ناقص', true, true, $2)`, b1, leader); err != nil {
		t.Fatal(err)
	}
	if f := e.Must(acc1Tok, 200, "GET", "/api/v1/finance/audits/"+b1+"/field", nil); f["report"] == nil || f["report"].(map[string]any)["by"] != "ليدر" || f["report"].(map[string]any)["problems"] != "الزبون دفع ناقص" {
		t.Errorf("TestRule_1_4_AccountantSeesWorkReport: %v", f)
	}
	e.Expect(acc1Tok, 404, "GET", "/api/v1/finance/audits/"+bLive+"/field", nil, "TestRule_1_4_FieldOnlyForAudit (حجز ما انجز)")
	e.Expect(zaidTok, 404, "GET", "/api/v1/finance/audits/"+b1+"/field", nil, "تقرير الليدر للحسابات")
	e.Expect(acc1Tok, 404, "GET", "/api/v1/finance/audits/"+b1+"/photos/00000000-0000-0000-0000-000000000001", nil, "صورة مو من الحجز")

	// ── ١.٢ الاعتماد: المطابق بس، برقم فاتورة (إلا الآجل والمجاني) ──
	approve := func(tok, b string, want int, inv, why string) {
		t.Helper()
		e.Expect(tok, want, "POST", "/api/v1/finance/audits/"+b+"/approve", map[string]any{"invoiceNo": inv}, why)
	}
	if n := len(e.Must(headTok, 200, "GET", "/api/v1/finance/audits?list=approval", nil)["list"].([]any)); n != 4 {
		t.Errorf("TestRule_1_2_MatchToApprovalQueue (4 مطابق): %d", n)
	}
	approve(acc1Tok, b2, 404, "", "الاعتماد لرئيس الحسابات")
	approve(headTok, b1, 400, "INV-1", "TestRule_1_2_OnlyMatchApproved")
	approve(headTok, b3, 400, "", "TestRule_1_2_InvoiceRequired")
	approve(headTok, b2, 200, "", "رقم الفاتورة من ورق الحجز")
	approve(headTok, b3, 400, "inv-100", "TestRule_1_2_InvoiceOnce (رقم مستعمل)")
	approve(headTok, b3, 200, "INV-101", "اعتماد")
	approve(headTok, b4, 200, "", "TestRule_1_2_CreditWithoutInvoice")
	approve(headTok, b5, 200, "", "TestRule_1_2_FreeWithoutInvoice")
	approve(headTok, b2, 400, "", "معتمد من قبل")
	audit(acc1Tok, b3, 400, map[string]any{"verdict": "match", "received": 1}, "TestRule_1_2_ApprovedLocked (تعديل المعتمد)")

	// ── ١.٣ التعديل ما يمحي الأصل + سحب الاعتماد بسبب ──
	audit(acc1Tok, b1, 200, map[string]any{"verdict": "match", "received": 90000, "note": "المراقبة: الخصم متفق عليه"}, "تعديل بعد البلاغ")
	d1 := e.Must(acc1Tok, 200, "GET", "/api/v1/finance/audits/"+b1, nil)
	if vs := d1["versions"].([]any); len(vs) != 2 || vs[0].(map[string]any)["verdict"] != "mismatch" || vs[1].(map[string]any)["action"] != "edit" {
		t.Errorf("TestRule_1_3_EditKeepsOriginal: %v", vs)
	}
	if ls := d1["lines"].([]any); len(ls) != 1 || ls[0].(map[string]any)["item"] != "تنصيب" {
		t.Errorf("بنود الحجز للمطابقة: %v", ls)
	}
	e.Expect(headTok, 400, "POST", "/api/v1/finance/audits/"+b3+"/withdraw", map[string]any{}, "TestRule_1_2_WithdrawNeedsReason")
	e.Must(headTok, 200, "POST", "/api/v1/finance/audits/"+b3+"/withdraw", map[string]any{"reason": "رقم الفاتورة غلط"})
	if vs := e.Must(acc1Tok, 200, "GET", "/api/v1/finance/audits/"+b3, nil)["versions"].([]any); len(vs) != 3 || vs[2].(map[string]any)["reason"] != "رقم الفاتورة غلط" {
		t.Errorf("TestRule_1_2_WithdrawKeepsHistory: %v", vs)
	}
	approve(headTok, b3, 200, "INV-102", "إعادة اعتماد")
	approve(headTok, b1, 200, "INV-103", "اعتماد بعد التصحيح")
	// مراجعة 12-04: الحجز انعاد فتحه وانجز من جديد (جولة 2) ← يرجع للتدقيق، والتدقيق القديم ما ينعتمد
	if tx, err := e.DB.Begin(); err == nil {
		tx.Exec(`SET LOCAL session_replication_role = replica`)
		tx.Exec(`UPDATE bookings SET round = round + 1 WHERE id = $1`, b3)
		tx.Commit()
	}
	stale := false
	for _, x := range e.Must(acc1Tok, 200, "GET", "/api/v1/finance/audits", nil)["list"].([]any) {
		if x := x.(map[string]any); x["bookingId"] == b3 {
			stale = x["stale"] == true
		}
	}
	if !stale {
		t.Error("TestRule_1_1_ReopenedBackToAudit (المنعاد فتحه يرجع لقائمة التدقيق ومأشّر)")
	}
	e.Must(headTok, 200, "POST", "/api/v1/finance/audits/"+b3+"/withdraw", map[string]any{"reason": "انعاد فتحه"})
	approve(headTok, b3, 400, "INV-104", "TestRule_1_1_StaleAuditNotApproved (تدقيق الجولة القديمة)")
	audit(acc1Tok, b3, 200, map[string]any{"verdict": "match", "received": 100000}, "تدقيق الجولة الجديدة")
	approve(headTok, b3, 200, "INV-104", "اعتماد الجولة الجديدة")
	for _, q := range []string{`DELETE FROM booking_audits`, `UPDATE booking_audit_versions SET received = 0`, `UPDATE booking_audits SET received = 1 WHERE booking_id = '` + b2 + `'`} {
		if _, err := e.DB.Exec(q); err == nil {
			t.Errorf("TestRule_1_3_Guards: %s", q)
		}
	}

	// ── ٢ الآجل: ينفتح بالباقي، يتسدد بدفعات، والكامل يسكّره ──
	cr := e.Must(acc1Tok, 200, "GET", "/api/v1/finance/credits", nil)["list"].([]any)
	if len(cr) != 1 || cr[0].(map[string]any)["remaining"].(float64) != 60000 {
		t.Fatalf("TestRule_2_1_CreditFromAudit (100,000 − 40,000): %v", cr)
	}
	crID := cr[0].(map[string]any)["id"].(string)
	// FINANCE ٢.٢ «+ إكسل»: نفس صلاحية الشاشة، والحالة الغريبة ما تدخل اسم الملف
	for _, st := range []string{"open", "x\"evil"} {
		req := httptest.NewRequest("GET", "/api/v1/finance/credits/export?status="+url.QueryEscape(st), nil)
		req.Header.Set("Authorization", "Bearer "+acc1Tok)
		w := httptest.NewRecorder()
		e.Srv.ServeHTTP(w, req)
		if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Type"), "spreadsheetml") || w.Header().Get("Content-Disposition") != `attachment; filename="credits-open.xlsx"` || w.Body.Len() < 100 {
			t.Fatalf("TestRule_2_2_CreditsExcel %q: %d %v", st, w.Code, w.Header())
		}
	}
	pay := func(want int, amount int64, day, why string) {
		t.Helper()
		e.Expect(acc1Tok, want, "POST", "/api/v1/finance/credits/"+crID+"/payments", map[string]any{"amount": amount, "paidOn": day}, why)
	}
	pay(400, 70000, apptest.Day(0), "TestRule_2_1_NoOverpay")
	pay(400, 1000, apptest.Day(2), "دفعة بالمستقبل")
	pay(400, 1000, apptest.Day(-1), "TestRule_6_1_PaymentNotBeforeCredit (قبل ما ينفتح الآجل)")
	pay(201, 20000, apptest.Day(0), "دفعة جزئية")
	e.Expect(headTok, 400, "POST", "/api/v1/finance/audits/"+b4+"/withdraw", map[string]any{"reason": "غلط"}, "آجل بيه دفعات ما ينسحب")
	pay(201, 40000, apptest.Day(0), "التسديد")
	if c := e.Must(acc1Tok, 200, "GET", "/api/v1/finance/credits/"+crID, nil); c["status"] != "paid" || c["remaining"].(float64) != 0 || len(c["payments"].([]any)) != 2 {
		t.Errorf("TestRule_2_1_FullPaymentCloses: %v", c)
	}
	pid := e.Must(acc1Tok, 200, "GET", "/api/v1/finance/credits/"+crID, nil)["payments"].([]any)[1].(map[string]any)["id"].(string)
	e.Must(acc1Tok, 200, "POST", "/api/v1/finance/credit-payments/"+pid+"/cancel", map[string]any{"reason": "الشيك رجع"})
	if c := e.Must(acc1Tok, 200, "GET", "/api/v1/finance/credits/"+crID, nil); c["status"] != "open" || c["remaining"].(float64) != 40000 {
		t.Errorf("TestRule_2_1_CancelReopens: %v", c)
	}
	// ٢.٢ المتأخر ينبّه المحاسبين — مرة وحدة
	fs.Now = func() time.Time { return time.Now().AddDate(0, 0, 31) }
	n, err := fs.Sweep(ctx)
	fs.Sweep(ctx)
	fs.Now = time.Now
	var overdue int
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE title LIKE 'آجل متأخر%' AND account_id = $1`, acc1).Scan(&overdue)
	if err != nil || n != 1 || overdue != 1 {
		t.Errorf("TestRule_2_2_OverdueOnce: %d %d %v", n, overdue, err)
	}

	// ── ٦.١ الإيراد = المقبوض فعلاً، تعريف واحد ──
	var proj string
	tx, _ = e.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	tx.QueryRow(`INSERT INTO projects (code, name_ar, customer_id, owner_id, created_by) VALUES ('PRJ-2026-0001', 'مشروع', $1, $2, $2) RETURNING id`, cust, owner).Scan(&proj)
	tx.Exec(`INSERT INTO project_payments (project_id, amount, paid_on, status, recorded_by, decided_by, decided_at) VALUES ($1, 250000, $4, 'confirmed', $2, $3, now())`, proj, owner, head, apptest.Day(0)) // يوم بغداد (current_date بالقاعدة = UTC)
	tx.Exec(`INSERT INTO project_payments (project_id, amount, paid_on, status, recorded_by, decided_by, decided_at, reason) VALUES ($1, 999000, $4, 'cancelled', $2, $3, now(), 'مكررة')`, proj, owner, head, apptest.Day(0))
	tx.Exec(`INSERT INTO project_payments (project_id, amount, paid_on, recorded_by) VALUES ($1, 777000, $3, $2)`, proj, owner, apptest.Day(0))
	tx.Commit()
	e.Expect(acc1Tok, 404, "GET", "/api/v1/finance/revenue?from="+apptest.Day(0)+"&to="+apptest.Day(0), nil, "الإيراد بصلاحية")
	r := e.Must(headTok, 200, "GET", "/api/v1/finance/revenue?from="+apptest.Day(0)+"&to="+apptest.Day(0), nil)
	// الحجوزات: 100,000 (b2) + 100,000 (b3) + 40,000 (b4 الآجل المقبوض) + 0 (b5 مجاني) + 90,000 (b1) = 330,000
	// الآجل: 20,000 (والملغية ما تنحسب) · المشاريع: 250,000 بس (الملغية والمعلّقة لا)
	if r["bookings"].(float64) != 330000 || r["credit"].(float64) != 20000 || r["projects"].(float64) != 250000 || r["total"].(float64) != 600000 {
		t.Errorf("TestRule_6_1_RevenueReceivedOnly: %v", r)
	}
	bc := r["byCoordinator"].([]any)
	if len(bc) != 1 || bc[0].(map[string]any)["name"] != "منسق" || bc[0].(map[string]any)["amount"].(float64) != 350000 || bc[0].(map[string]any)["bookings"].(float64) != 5 { // مراجعة 12-04 (ثانية): الحجوزات + دفعة آجله (20,000)
		t.Errorf("TestRule_6_2_ByCoordinator: %v", bc)
	}
	// المسحوب ما ينحسب
	e.Must(headTok, 200, "POST", "/api/v1/finance/audits/"+b5+"/withdraw", map[string]any{"reason": "مو مجاني — راجع"})
	e.Must(headTok, 200, "POST", "/api/v1/finance/audits/"+b2+"/withdraw", map[string]any{"reason": "مراجعة"})
	if r := e.Must(headTok, 200, "GET", "/api/v1/finance/revenue?from="+apptest.Day(0)+"&to="+apptest.Day(0), nil); r["bookings"].(float64) != 230000 {
		t.Errorf("TestRule_6_1_WithdrawnNotCounted: %v", r["bookings"])
	}
	e.Expect(headTok, 400, "GET", "/api/v1/finance/revenue?from=x&to=y", nil, "فترة غلط")
	if !strings.HasPrefix(c3, "BK-") {
		t.Errorf("رمز الحجز: %s", c3)
	}
}
