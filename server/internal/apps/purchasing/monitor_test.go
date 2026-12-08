package purchasing_test

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"alamani/internal/apps/notifications"
	"alamani/internal/apps/purchasing"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

func TestPurchasingMonitor(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		notifications.Mount(rt, notifications.NewService(e.DB))
		purchasing.Mount(rt, purchasing.New(e.DB, wf))
	})
	O := e.Owner

	// ── الهيكل: سلاسل التوريد (رئيس) · المشتريات (عضوين) · المراقبة (عضو) ──
	u := e.Unit("supply", "supply_procurement", "admin_monitoring")
	pos := func(unit, kind, code string, rank int) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": rank, "allowsMultiple": true})["id"].(string)
	}
	headPos, buyerPos, monPos := pos(u["supply"], "unit_manager", "supply_head", 60), pos(u["supply_procurement"], "employee", "buyer", 10), pos(u["admin_monitoring"], "employee", "monitor", 10)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	for p, r := range map[string]string{buyerPos: role("buyer", "purchasing.handle"), monPos: role("mon", "purchasing.monitor", "purchasing.reports")} {
		e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": p, "roleId": r, "scope": "unit"})
	}
	assign := func(acc, p string) {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}
	head, headTok := e.Staff("head", "رئيس التوريد")
	buyer, buyerTok := e.Staff("buyer", "مشتري")
	b2, b2Tok := e.Staff("buyer2", "مشتري ٢")
	mon, monTok := e.Staff("mon", "مراقب")
	_, zaidTok := e.Staff("zaid", "زيد")
	assign(head, headPos)
	assign(buyer, buyerPos)
	assign(b2, buyerPos)
	assign(mon, monPos)

	var s1, s2, s3, prod, loc string
	owner := e.OwnerActor().ID
	e.DB.QueryRow(`INSERT INTO suppliers (kind, name_ar, status, created_by) VALUES ('company', 'المورد الأول', 'active', $1) RETURNING id`, owner).Scan(&s1)
	e.DB.QueryRow(`INSERT INTO suppliers (kind, name_ar, status, created_by) VALUES ('company', 'المورد الثاني', 'active', $1) RETURNING id`, owner).Scan(&s2)
	e.DB.QueryRow(`INSERT INTO suppliers (kind, name_ar, status, created_by) VALUES ('company', 'المورد الثالث', 'active', $1) RETURNING id`, owner).Scan(&s3)
	e.DB.QueryRow(`INSERT INTO stock_products (code, name_ar) VALUES ('CAM1', 'كاميرا') RETURNING id`).Scan(&prod)
	e.DB.QueryRow(`SELECT id FROM stock_locations WHERE code = 'main'`).Scan(&loc)

	rate := map[string]any{"price": 3, "quality": 3, "speed": 3, "commitment": 3, "dealing": 3}
	// buy: طلب ← تسعير ← موافقة الرئيس ← «تم» بالسعر الفعلي
	buy := func(tok, product string, qty float64, sup string, price int64) string {
		t.Helper()
		line := map[string]any{"productId": product, "qty": qty}
		if product == "" {
			line = map[string]any{"description": "كيبل شبكة", "qty": qty}
		}
		id := e.Must(zaidTok, 201, "POST", "/api/v1/me/purchasing", map[string]any{"kind": "internal", "lines": []any{line}})["id"].(string)
		l := e.Must(tok, 200, "GET", "/api/v1/purchasing/requests/"+id, nil)["items"].([]any)[0].(map[string]any)["id"].(string)
		e.Must(tok, 200, "POST", "/api/v1/purchasing/requests/"+id+"/price", map[string]any{"lines": []any{map[string]any{"lineId": l, "supplierId": sup, "unitPrice": price}}})
		ts := e.Must(headTok, 200, "GET", "/api/v1/me/approvals/tasks", nil)["list"].([]any)
		e.Must(headTok, 200, "POST", "/api/v1/me/approvals/tasks/"+ts[0].(map[string]any)["id"].(string)+"/decide", map[string]string{"decision": "approve"})
		e.Must(tok, 200, "POST", "/api/v1/purchasing/requests/"+id+"/lines/"+l+"/done", map[string]any{"qty": qty, "unitPrice": price, "locationId": loc, "rating": rate})
		return id
	}
	count := func(kind string) int {
		var n int
		e.DB.QueryRow(`SELECT count(*) FROM purchase_alerts WHERE kind = $1`, kind).Scan(&n)
		return n
	}

	// ── ٣.٤ أغلى من الستاندرد (أرخص سعر آخر 90 يوم) بالنسبة (10٪) ──
	buy(buyerTok, prod, 1, s1, 10000) // أول شراء: ماكو ستاندرد
	buy(buyerTok, prod, 1, s2, 10500) // 5٪ — تحت النسبة
	if n := count("over_standard"); n != 0 {
		t.Errorf("تحت النسبة ما ينبّه: %d", n)
	}
	buy(buyerTok, prod, 2, s2, 12000) // 20٪ فوگ 10,000
	var diff int64
	var pct float64
	e.DB.QueryRow(`SELECT diff, pct FROM purchase_alerts WHERE kind = 'over_standard'`).Scan(&diff, &pct)
	if count("over_standard") != 1 || diff != 4000 || pct != 20 {
		t.Errorf("TestRule_3_4_OverStandard (الفرق بالدينار على الكمية): %d %v", diff, pct)
	}
	if n := count("supplier_raise"); n != 0 {
		t.Errorf("10,500 ← 12,000 = 14.3٪ تحت 15٪: %d", n)
	}

	// ── ٣.٤ المورد رفع سعره (15٪) ──
	buy(buyerTok, prod, 1, s2, 14000) // 16.7٪ فوگ آخر سعر منه (12,000)
	if n := count("supplier_raise"); n != 1 {
		t.Errorf("TestRule_3_4_SupplierRaise: %d", n)
	}

	// ── ٣.٤ الستاندرد اليدوي يغلب المحسوب ──
	e.Expect(monTok, 404, "PUT", "/api/v1/purchasing/standards/"+prod, map[string]any{"price": 15000}, "الستاندرد اليدوي للإعدادات")
	e.Must(O, 200, "PUT", "/api/v1/purchasing/standards/"+prod, map[string]any{"price": 15000, "note": "سعر السوق ارتفع"})
	before := count("over_standard")
	buy(buyerTok, prod, 1, s3, 14500) // تحت 16,500 (اليدوي + 10٪) — بس فوگ أرخص محسوب (10,000) بكثير
	if n := count("over_standard"); n != before {
		t.Errorf("TestRule_3_4_ManualStandardWins: %d → %d", before, n)
	}
	st := e.Must(monTok, 200, "GET", "/api/v1/purchasing/standards", nil)["list"].([]any)[0].(map[string]any)
	if st["price"].(float64) != 15000 || st["manual"] != true || st["last"].(float64) != 14500 {
		t.Errorf("الستاندرد بالصفحة: %v", st)
	}
	// قبول النظام (assets) — OUTPUTS: سجل أسعار لكل مادة (الشراء الفعلي الأحدث أول + تغييرات الستاندرد اليدوي)
	e.Expect(buyerTok, 404, "GET", "/api/v1/purchasing/standards/"+prod+"/history", nil, "سجل الأسعار بصلاحية المراقبة")
	h := e.Must(monTok, 200, "GET", "/api/v1/purchasing/standards/"+prod+"/history", nil)
	if ps := h["purchases"].([]any); len(ps) < 3 || ps[0].(map[string]any)["price"].(float64) != 14500 || ps[0].(map[string]any)["supplier"] == "" {
		t.Errorf("TestFix_Accept_PriceHistory (المشتريات): %v", ps)
	}
	if ss := h["standards"].([]any); len(ss) != 1 || ss[0].(map[string]any)["price"].(float64) != 15000 {
		t.Errorf("TestFix_Accept_PriceHistory (الستاندرد): %v", ss)
	}

	// ── ٣.٤ الميل لمورد (≥70٪ من مشتريات الشخص آخر 90 يوم، وبعد 5 مواد) ──
	// لحد هسه: الأول 10,000 · الثاني 10,500 + 24,000 + 14,000 = 48,500 · الثالث 14,500 → الثاني 66٪
	if n := count("bias"); n != 0 {
		t.Errorf("66٪ تحت 70٪: %d", n)
	}
	buy(buyerTok, "", 1, s2, 50000) // نص حر — يدخل الميل بس مو الستاندرد. الثاني = 98,500 / 123,000 = 80٪
	if n := count("bias"); n != 1 {
		t.Errorf("TestRule_3_4_Bias: %d", n)
	}
	buy(buyerTok, "", 1, s2, 1000)
	if n := count("bias"); n != 1 {
		t.Errorf("TestRule_3_4_BiasOncePerMonth: %d", n)
	}
	buy(b2Tok, "", 1, s2, 1000) // مشتري ثاني: مادة وحدة — أقل من 5 ما ينحسب
	var b2bias int
	e.DB.QueryRow(`SELECT count(*) FROM purchase_alerts WHERE kind = 'bias' AND buyer_id = $1`, b2).Scan(&b2bias)
	if b2bias != 0 {
		t.Errorf("الميل يحتاج 5 مواد: %d", b2bias)
	}

	// ── ٣.٤ اختار الأغلى (اكو عرض أرخص بالنسبة) — التنبيه وياه التبرير ──
	q := e.Must(zaidTok, 201, "POST", "/api/v1/me/purchasing", map[string]any{"kind": "internal", "lines": []any{map[string]any{"productId": prod, "qty": 40}}})["id"].(string)
	ql := e.Must(buyerTok, 200, "GET", "/api/v1/purchasing/requests/"+q, nil)["items"].([]any)[0].(map[string]any)["id"].(string)
	e.Must(buyerTok, 200, "POST", "/api/v1/purchasing/requests/"+q+"/price", map[string]any{"lines": []any{map[string]any{"lineId": ql, "supplierId": s1, "unitPrice": 15000}},
		"quotes": []any{map[string]any{"supplierId": s3, "total": 500000}}, "justification": "الثالث يسلّم بعد شهر"})
	var cq struct {
		diff int64
		just string
	}
	e.DB.QueryRow(`SELECT diff, justification FROM purchase_alerts WHERE kind = 'cheaper_quote'`).Scan(&cq.diff, &cq.just)
	if cq.diff != 100000 || cq.just != "الثالث يسلّم بعد شهر" {
		t.Errorf("TestRule_3_4_CheaperQuote: %+v", cq)
	}

	// ── ٣.١٥ المستلمين: رئيس سلاسل التوريد والمراقبة — والمشتري يطلب منه تبرير ──
	notes := func(acc, like string) int {
		var n int
		e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND title LIKE $2`, acc, like).Scan(&n)
		return n
	}
	total := count("over_standard") + count("supplier_raise") + count("bias") + count("cheaper_quote")
	if notes(mon, "رقابة الشراء:%") != total || notes(head, "رقابة الشراء:%") != total {
		t.Errorf("TestRule_3_15_Recipients: مراقب %d رئيس %d من %d", notes(mon, "رقابة الشراء:%"), notes(head, "رقابة الشراء:%"), total)
	}
	if notes(buyer, "رقابة الشراء:%") != 0 || notes(buyer, "تنبيه رقابة%اكتب التبرير") != total-1 {
		t.Errorf("TestRule_3_15_BuyerJustifies (الأغلى انبرّر وياه): %d %d", notes(buyer, "رقابة الشراء:%"), notes(buyer, "تنبيه رقابة%"))
	}
	if !strings.Contains(func() string {
		var s string
		e.DB.QueryRow(`SELECT title FROM notifications WHERE account_id = $1 AND title LIKE '%أغلى من الستاندرد%'`, mon).Scan(&s)
		return s
	}(), "4,000 دينار") {
		t.Error("التنبيه بيه الفرق بالدينار")
	}

	// ── التبرير: المشتري نفسه، مرة وحدة · المراقبة تشوف، المشتري يشوف تنبيهاته بس ──
	e.Expect(buyerTok, 404, "GET", "/api/v1/purchasing/alerts", nil, "المشتري ما يشوف الرقابة")
	mine := e.Must(buyerTok, 200, "GET", "/api/v1/purchasing/my-alerts?open=1", nil)["list"].([]any)
	if len(mine) != total-1 {
		t.Fatalf("تنبيهاتي المفتوحة: %d", len(mine))
	}
	aid := mine[0].(map[string]any)["id"].(string)
	e.Expect(b2Tok, 404, "POST", "/api/v1/purchasing/alerts/"+aid+"/justify", map[string]any{"justification": "مو إلي"}, "TestRule_3_15_OnlyBuyerJustifies")
	e.Expect(buyerTok, 400, "POST", "/api/v1/purchasing/alerts/"+aid+"/justify", map[string]any{"justification": "لا"}, "تبرير قصير")
	e.Must(buyerTok, 200, "POST", "/api/v1/purchasing/alerts/"+aid+"/justify", map[string]any{"justification": "المورد الوحيد اللي عنده"})
	e.Expect(buyerTok, 404, "POST", "/api/v1/purchasing/alerts/"+aid+"/justify", map[string]any{"justification": "مرة ثانية"}, "التبرير مرة وحدة")
	if l := e.Must(monTok, 200, "GET", "/api/v1/purchasing/alerts?open=1", nil)["list"].([]any); len(l) != total-2 {
		t.Errorf("المراقبة تشوف المفتوحة: %d", len(l))
	}

	// ── ماكو عقوبة: التنبيه ما يتغير ولا ينحذف، ولا ينكتب بأي مكان ثاني ──
	for _, q := range []string{`UPDATE purchase_alerts SET diff = 0`, `DELETE FROM purchase_alerts`, `DELETE FROM purchase_standards`, `UPDATE purchase_standards SET price = 1`} {
		if _, err := e.DB.Exec(q); err == nil {
			t.Errorf("TestRule_3_4_AlertsImmutable: %s", q)
		}
	}

	// ── ٣.٥ التقرير الشهري ──
	month := time.Now().Format("2006-01")
	// شراء الأول (10,000) نرجّعه للشهر السابق
	tx, _ := e.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	tx.Exec(`UPDATE material_lines SET done_at = done_at - interval '1 month' WHERE provided_price = 10000`)
	tx.Commit()
	e.Expect(buyerTok, 404, "GET", "/api/v1/purchasing/report", nil, "التقرير بصلاحية")
	e.Expect(monTok, 400, "GET", "/api/v1/purchasing/report?month=2026-13", nil, "شهر غلط")
	r := e.Must(monTok, 200, "GET", "/api/v1/purchasing/report?month="+month, nil)
	// هالشهر: 10,500 + 24,000 + 14,000 + 14,500 + 50,000 + 1,000 + 1,000 = 115,000
	if r["spend"].(float64) != 115000 || r["prevSpend"].(float64) != 10000 || r["changePct"].(float64) != 1050 {
		t.Errorf("TestRule_3_5_SpendAndPrevMonth: %v %v %v", r["spend"], r["prevSpend"], r["changePct"])
	}
	// چان ممكن نوفّر: أغلى من الستاندرد (4,000 + 4,000) بس — «اختيار الأغلى» (100,000) طلبه ما انشرى بعد فما ينحسب (مراجعة 12-04)
	if r["couldSave"].(float64) != 8000 || r["openNow"].(float64) != 1 {
		t.Errorf("TestRule_3_5_CouldSave: %v open %v", r["couldSave"], r["openNow"])
	}
	cats := r["byCategory"].([]any)
	if len(cats) != 2 || cats[0].(map[string]any)["name"] != "بلا صنف" {
		t.Errorf("TestRule_3_5_ByCategory (الكتالوج بلا صنف، والنص الحر لحاله): %v", cats)
	}
	sups := r["bySupplier"].([]any)
	if sups[0].(map[string]any)["name"] != "المورد الثاني" || sups[0].(map[string]any)["spend"].(float64) != 100500 { // 10,500 + 24,000 + 14,000 + 50,000 + 1,000 + 1,000
		t.Errorf("TestRule_3_5_BySupplier: %v", sups[0])
	}
	if by := r["byBuyer"].([]any); len(by) != 2 || by[0].(map[string]any)["name"] != "مشتري" {
		t.Errorf("TestRule_3_5_ByBuyer: %v", by)
	}
	req := httptest.NewRequest("GET", "/api/v1/purchasing/report.xlsx?month="+month, nil)
	req.Header.Set("Authorization", "Bearer "+monTok)
	w := httptest.NewRecorder()
	e.Srv.ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Type"), "spreadsheetml") || w.Body.Len() < 1000 || !strings.HasPrefix(w.Body.String(), "PK") {
		t.Errorf("TestRule_3_5_Excel: %d %s %d", w.Code, w.Header().Get("Content-Type"), w.Body.Len())
	}

	// ═══ مراجعة 12-04 (ثانية): «چان ممكن نوفّر» والحد الأعلى للسعر ═══
	approveAll := func() {
		for _, x := range e.Must(headTok, 200, "GET", "/api/v1/me/approvals/tasks", nil)["list"].([]any) {
			e.Must(headTok, 200, "POST", "/api/v1/me/approvals/tasks/"+x.(map[string]any)["id"].(string)+"/decide", map[string]string{"decision": "approve"})
		}
	}
	base := r["couldSave"].(float64)
	// P1: partial close-rest still counts whole-request cheaper_quote diff
	p1 := e.Must(zaidTok, 201, "POST", "/api/v1/me/purchasing", map[string]any{"kind": "internal", "lines": []any{map[string]any{"description": "بند أ", "qty": 1}, map[string]any{"description": "بند ب", "qty": 1}}})["id"].(string)
	it := e.Must(buyerTok, 200, "GET", "/api/v1/purchasing/requests/"+p1, nil)["items"].([]any)
	la, lb := it[0].(map[string]any)["id"].(string), it[1].(map[string]any)["id"].(string)
	e.Must(buyerTok, 200, "POST", "/api/v1/purchasing/requests/"+p1+"/price", map[string]any{"lines": []any{map[string]any{"lineId": la, "supplierId": s1, "unitPrice": 300000}, map[string]any{"lineId": lb, "supplierId": s1, "unitPrice": 300000}},
		"quotes": []any{map[string]any{"supplierId": s3, "total": 400000}}, "justification": "تبرير طويل"})
	approveAll()
	e.Must(buyerTok, 200, "POST", "/api/v1/purchasing/requests/"+p1+"/lines/"+la+"/done", map[string]any{"qty": 1, "unitPrice": 300000, "rating": rate})
	e.Must(buyerTok, 200, "POST", "/api/v1/purchasing/requests/"+p1+"/close-rest", map[string]any{"reason": "ب ما متوفر"})
	r2 := e.Must(monTok, 200, "GET", "/api/v1/purchasing/report?month="+month, nil)
	if d := r2["couldSave"].(float64) - base; d != 0 {
		t.Errorf("TestRule_ت39_PartialCloseNotCounted (انشرى نصه وسكّر الباقي): %v", d)
	}
	base = r2["couldSave"].(float64)
	// P2: stale round-1 cheaper_quote after reprice to the cheapest
	p2 := e.Must(zaidTok, 201, "POST", "/api/v1/me/purchasing", map[string]any{"kind": "internal", "lines": []any{map[string]any{"description": "بند ج", "qty": 1}}})["id"].(string)
	lc := e.Must(buyerTok, 200, "GET", "/api/v1/purchasing/requests/"+p2, nil)["items"].([]any)[0].(map[string]any)["id"].(string)
	e.Must(buyerTok, 200, "POST", "/api/v1/purchasing/requests/"+p2+"/price", map[string]any{"lines": []any{map[string]any{"lineId": lc, "supplierId": s1, "unitPrice": 600000}},
		"quotes": []any{map[string]any{"supplierId": s3, "total": 450000}}, "justification": "تبرير طويل"})
	approveAll()
	e.Must(buyerTok, 200, "POST", "/api/v1/purchasing/requests/"+p2+"/reprice", map[string]any{"reason": "نروح للأرخص"})
	e.Must(buyerTok, 200, "POST", "/api/v1/purchasing/requests/"+p2+"/price", map[string]any{"lines": []any{map[string]any{"lineId": lc, "supplierId": s3, "unitPrice": 450000}},
		"quotes": []any{map[string]any{"supplierId": s1, "total": 600000}}})
	approveAll()
	e.Must(buyerTok, 200, "POST", "/api/v1/purchasing/requests/"+p2+"/lines/"+lc+"/done", map[string]any{"qty": 1, "unitPrice": 450000, "rating": rate})
	r3 := e.Must(monTok, 200, "GET", "/api/v1/purchasing/report?month="+month, nil)
	if d := r3["couldSave"].(float64) - base; d != 0 {
		t.Errorf("TestRule_ت39_RepriceDropsOldAlert (الجولة الثانية اختارت الأرخص): %v", d)
	}
	// P3: int64 overflow bypasses the approved-price cap in Done
	p3 := e.Must(zaidTok, 201, "POST", "/api/v1/me/purchasing", map[string]any{"kind": "internal", "lines": []any{map[string]any{"description": "بند د", "qty": 1}}})["id"].(string)
	ld := e.Must(buyerTok, 200, "GET", "/api/v1/purchasing/requests/"+p3, nil)["items"].([]any)[0].(map[string]any)["id"].(string)
	e.Must(buyerTok, 200, "POST", "/api/v1/purchasing/requests/"+p3+"/price", map[string]any{"lines": []any{map[string]any{"lineId": ld, "supplierId": s1, "unitPrice": 1000}}})
	approveAll()
	e.Expect(buyerTok, 400, "POST", "/api/v1/purchasing/requests/"+p3+"/lines/"+ld+"/done", map[string]any{"qty": 1, "unitPrice": 2000, "rating": rate}, "cap works normally")
	var big int64 = 92233720368547759
	code := func() int {
		rq := httptest.NewRequest("POST", "/api/v1/purchasing/requests/"+p3+"/lines/"+ld+"/done", strings.NewReader(fmt.Sprintf(`{"qty":1,"unitPrice":%d,"rating":{"price":3,"quality":3,"speed":3,"commitment":3,"dealing":3}}`, big)))
		rq.Header.Set("Authorization", "Bearer "+buyerTok)
		rq.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		e.Srv.ServeHTTP(w, rq)
		return w.Code
	}()
	var pp int64
	e.DB.QueryRow(`SELECT COALESCE(provided_price,0) FROM material_lines WHERE id::text = $1`, ld).Scan(&pp)
	if code != 400 || pp != 0 {
		t.Errorf("TestRule_3_8_HugePriceNoOverflow: %d %d", code, pp)
	}
}
