package purchasing_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"alamani/internal/apps/notifications"
	"alamani/internal/apps/purchasing"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

func TestPurchasing(t *testing.T) {
	var ps *purchasing.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		notifications.Mount(rt, notifications.NewService(e.DB))
		ps = purchasing.New(e.DB, wf)
		purchasing.Mount(rt, ps)
	})
	O, ctx := e.Owner, context.Background()

	// ── الهيكل: سلاسل التوريد (رئيس) · المشتريات والمخزن (عضو) · الإدارة (رئيس) · التقنيين (عضو) ──
	u := e.Unit("supply", "supply_procurement", "admin", "bizdev_tech")
	pos := func(unit, kind, code string, rank int) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": rank, "allowsMultiple": true})["id"].(string)
	}
	headPos, buyerPos := pos(u["supply"], "unit_manager", "supply_head", 60), pos(u["supply_procurement"], "employee", "buyer", 10)
	adminPos, techPos := pos(u["admin"], "unit_manager", "admin_head", 60), pos(u["bizdev_tech"], "employee", "bizdev", 10)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	for p, r := range map[string]string{buyerPos: role("buyer", "purchasing.handle", "purchasing.suppliers_company"), techPos: role("techsup", "purchasing.suppliers_tech")} {
		e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": p, "roleId": r, "scope": "unit"})
	}
	assign := func(acc, p string) {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}
	head, headTok := e.Staff("head", "رئيس التوريد")
	admin, adminTok := e.Staff("admin1", "مدير الإدارة")
	buyer, buyerTok := e.Staff("buyer", "مشتريات")
	tech, techTok := e.Staff("tech", "تقنيين")
	zaid, zaidTok := e.Staff("zaid", "زيد")
	_, otherTok := e.Staff("other", "غيره")
	assign(head, headPos)
	assign(admin, adminPos)
	assign(buyer, buyerPos)
	assign(tech, techPos)
	_ = zaid

	tasks := func(tok string) []any {
		return e.Must(tok, 200, "GET", "/api/v1/me/approvals/tasks", nil)["list"].([]any)
	}
	decide := func(tok, decision string) {
		t.Helper()
		ts := tasks(tok)
		if len(ts) != 1 {
			t.Fatalf("مهام الموافقة: %v", ts)
		}
		e.Must(tok, 200, "POST", "/api/v1/me/approvals/tasks/"+ts[0].(map[string]any)["id"].(string)+"/decide", map[string]string{"decision": decision, "note": "ملاحظة القرار"})
	}

	// ── ٣.١٢ / ٣.١٣ الموردين: نوعين بصلاحيتين، والجديد معلّق لحد موافقة المالك ──
	sup := func(tok, kind, name string) string {
		return e.Must(tok, 201, "POST", "/api/v1/purchasing/suppliers/"+kind, map[string]any{"nameAr": name, "phone": "07701112233"})["id"].(string)
	}
	e.Expect(techTok, 404, "POST", "/api/v1/purchasing/suppliers/company", map[string]any{"nameAr": "مورد"}, "TestRule_3_13_KindPermission (التقنيين ما يضيف مورد شركة)")
	e.Expect(buyerTok, 404, "GET", "/api/v1/purchasing/suppliers/technician", nil, "TestRule_3_13_KindPermission (المشتريات ما تشوف موردين التقنيين)")
	s1, s2 := sup(buyerTok, "company", "مكتب الرافدين"), sup(buyerTok, "company", "شركة النور")
	e.Expect(buyerTok, 400, "POST", "/api/v1/purchasing/suppliers/company", map[string]any{"nameAr": "مكتب  الرافدين"}, "اسم مكرر")
	t1 := sup(techTok, "technician", "فني حر")
	if l := e.Must(buyerTok, 200, "GET", "/api/v1/purchasing/suppliers/company", nil)["list"].([]any); len(l) != 2 || l[0].(map[string]any)["status"] != "pending" {
		t.Fatalf("TestRule_3_12_NewSupplierPending: %v", l)
	}
	if n := len(tasks(O)); n != 3 {
		t.Fatalf("TestRule_3_12_OwnerApprovesSupplier (مسار المالك): %d", n)
	}
	for _, tk := range tasks(O) {
		e.Must(O, 200, "POST", "/api/v1/me/approvals/tasks/"+tk.(map[string]any)["id"].(string)+"/decide", map[string]string{"decision": "approve"})
	}
	if l := e.Must(techTok, 200, "GET", "/api/v1/purchasing/suppliers/technician", nil)["list"].([]any); l[0].(map[string]any)["status"] != "active" {
		t.Errorf("المورد انوافق عليه = فعال: %v", l)
	}
	// مراجعة الهجوم C32: تبليغ القرار يودي صاحب مورد التقنيين لصفحته (purchasing.suppliers_tech)، مو موردين الشركة
	var link string
	e.DB.QueryRow(`SELECT link FROM notifications WHERE account_id = $1 AND category = 'purchasing' AND title LIKE '%فني حر%'`, tech).Scan(&link)
	if link != "/admin/tech-suppliers" {
		t.Errorf("TestFix_C32_TechSupplierLink: %q", link)
	}
	s3 := sup(buyerTok, "company", "مورد معلّق") // يبقى معلّق
	e.Must(buyerTok, 201, "POST", "/api/v1/purchasing/suppliers/company/"+s1+"/contacts", map[string]any{"note": "اتصلت وسألت عن الأسعار"})
	if l := e.Must(buyerTok, 200, "GET", "/api/v1/purchasing/suppliers/company", nil)["list"].([]any); func() bool {
		for _, x := range l {
			if x.(map[string]any)["id"] == s1 {
				return x.(map[string]any)["lastContact"] == nil
			}
		}
		return true
	}() {
		t.Error("آخر تواصل")
	}
	_ = t1

	// ── ٣.٩ أي موظف يطلب: كتالوج أو نص حر، للزبون لازم حجز حي ──
	var prod, mainLoc, cust, kindItem, bk, bkDead string
	e.DB.QueryRow(`INSERT INTO stock_products (code, name_ar, unit_label) VALUES ('CAM1', 'كاميرا', 'قطعة') RETURNING id`).Scan(&prod)
	e.DB.QueryRow(`SELECT id FROM stock_locations WHERE code = 'main'`).Scan(&mainLoc)
	tx, _ := e.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	tx.QueryRow(`INSERT INTO settings_items (kind, code, name_ar) VALUES ('booking_kinds', 'new', 'جديد') RETURNING id`).Scan(&kindItem)
	tx.QueryRow(`INSERT INTO customers (kind, name, phone) VALUES ('person', 'علي حسن كاظم جواد', '07701234567') RETURNING id`).Scan(&cust)
	tx.QueryRow(`INSERT INTO bookings (customer_id, kind_id) VALUES ($1, $2) RETURNING code`, cust, kindItem).Scan(&bk)
	tx.QueryRow(`INSERT INTO bookings (customer_id, kind_id, status, cancel_reason) VALUES ($1, $2, 'cancelled', 'الزبون لغى') RETURNING code`, cust, kindItem).Scan(&bkDead)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	req := func(tok string, want int, body map[string]any, why string) map[string]any {
		t.Helper()
		code, out := e.Call(tok, "POST", "/api/v1/me/purchasing", body)
		if code != want {
			t.Fatalf("%s: %d (المتوقع %d) %v", why, code, want, out)
		}
		return out
	}
	lines := []any{map[string]any{"productId": prod, "qty": 10}, map[string]any{"description": "شريط عازل", "unitLabel": "لفة", "qty": 2}}
	req(zaidTok, 400, map[string]any{"kind": "internal", "lines": []any{}}, "بلا مواد")
	req(zaidTok, 400, map[string]any{"kind": "customer", "bookingCode": bkDead, "lines": lines}, "TestRule_3_9_CustomerNeedsLiveBooking (ملغي)")
	req(zaidTok, 400, map[string]any{"kind": "internal", "lines": []any{map[string]any{"description": "x", "qty": 1}}}, "نص حر قصير")
	r1 := req(zaidTok, 201, map[string]any{"kind": "internal", "note": "للمكتب", "lines": lines}, "طلب احتياج")
	id1 := r1["id"].(string)
	if !strings.HasPrefix(r1["code"].(string), "MR-"+time.Now().Format("2006")+"-0001") {
		t.Errorf("TestRule_3_6_CodeFromDB: %v", r1["code"])
	}
	e.Expect(otherTok, 404, "GET", "/api/v1/me/purchasing/"+id1, nil, "TestRule_3_9_OwnRequestsOnly (طلب غيرك = مو موجود)")
	e.Expect(zaidTok, 404, "GET", "/api/v1/purchasing/requests", nil, "الطالب ما يشوف كل الطلبات")
	d := e.Must(zaidTok, 200, "GET", "/api/v1/me/purchasing/"+id1, nil)
	items := d["items"].([]any)
	if items[0].(map[string]any)["description"] != "كاميرا" || d["statusAr"] != "بانتظار التوفير" {
		t.Errorf("TestRule_3_9_CatalogOrFreeText: %v", d)
	}
	l1, l2 := items[0].(map[string]any)["id"].(string), items[1].(map[string]any)["id"].(string)

	// ── ٣.٨ التسعير ← الموافقة قبل الشراء ──
	price := func(tok string, want int, id string, body map[string]any, why string) {
		t.Helper()
		code, out := e.Call(tok, "POST", "/api/v1/purchasing/requests/"+id+"/price", body)
		if code != want {
			t.Fatalf("%s: %d (المتوقع %d) %v", why, code, want, out)
		}
	}
	rate := map[string]any{"price": 4, "quality": 5, "speed": 3, "commitment": 4, "dealing": 5}
	early := map[string]any{"qty": 1, "unitPrice": 1, "supplierId": s1, "locationId": mainLoc, "rating": rate}
	e.Expect(buyerTok, 400, "POST", "/api/v1/purchasing/requests/"+id1+"/lines/"+l1+"/done", early, "TestRule_3_8_NoBuyBeforeApproval (قبل التسعير)")
	price(buyerTok, 400, id1, map[string]any{"lines": []any{map[string]any{"lineId": l1, "supplierId": s3, "unitPrice": 30000}, map[string]any{"lineId": l2, "supplierId": s1, "unitPrice": 5000}}}, "TestRule_3_12_PendingSupplierCannotSell")
	price(buyerTok, 400, id1, map[string]any{"lines": []any{map[string]any{"lineId": l1, "supplierId": s1, "unitPrice": 30000}}}, "سعّر كل المواد")
	price(buyerTok, 200, id1, map[string]any{"lines": []any{map[string]any{"lineId": l1, "supplierId": s1, "unitPrice": 30000}, map[string]any{"lineId": l2, "supplierId": s1, "unitPrice": 5000}}}, "تسعير 310,000")
	e.Expect(zaidTok, 400, "POST", "/api/v1/me/purchasing/"+id1+"/withdraw", map[string]any{"reason": "ما أحتاجه"}, "السحب بعد التسعير")
	e.Expect(buyerTok, 400, "POST", "/api/v1/purchasing/requests/"+id1+"/lines/"+l1+"/done", early, "TestRule_3_8_NoBuyBeforeApproval (بانتظار الموافقة)")
	if len(tasks(adminTok)) != 0 {
		t.Error("تحت الحد ما يوصل للإدارة")
	}
	decide(headTok, "approve")
	if st := e.Must(buyerTok, 200, "GET", "/api/v1/purchasing/requests/"+id1, nil)["status"]; st != "buying" {
		t.Fatalf("TestRule_3_8_ApprovedIsBuying: %v", st)
	}

	// ── ٣.١ / ٣.١١ / ٣.١٤ «تم»: التقييم إجباري، الكتالوج يدخل المخزن، الجزء يتبلّغ ──
	done := func(want int, id, line string, body map[string]any, why string) {
		t.Helper()
		code, out := e.Call(buyerTok, "POST", "/api/v1/purchasing/requests/"+id+"/lines/"+line+"/done", body)
		if code != want {
			t.Fatalf("%s: %d (المتوقع %d) %v", why, code, want, out)
		}
	}
	done(400, id1, l1, map[string]any{"qty": 10, "unitPrice": 31000, "locationId": mainLoc}, "TestRule_3_14_RatingRequired")
	done(400, id1, l1, map[string]any{"qty": 10, "unitPrice": 31000, "rating": rate}, "مادة كتالوج بلا موقع")
	done(400, id1, l1, map[string]any{"qty": 11, "unitPrice": 31000, "locationId": mainLoc, "rating": rate}, "أكثر من المطلوب")
	done(200, id1, l1, map[string]any{"qty": 10, "unitPrice": 31000, "locationId": mainLoc, "rating": rate}, "تم الكاميرات")
	done(400, id1, l1, map[string]any{"qty": 10, "unitPrice": 31000, "locationId": mainLoc}, "TestRule_3_1_DoneIsFinal")
	var bal float64
	e.DB.QueryRow(`SELECT COALESCE(sum(qty), 0) FROM stock_moves WHERE product_id = $1 AND location_id = $2`, prod, mainLoc).Scan(&bal)
	if bal != 10 {
		t.Errorf("TestRule_3_11_CatalogIntoStock: %v", bal)
	}
	done(200, id1, l2, map[string]any{"qty": 1, "unitPrice": 5000}, "تم جزء (التقييم انسجل من قبل لنفس المورد)")
	var partial, full int
	e.DB.QueryRow(`SELECT count(*) FILTER (WHERE title LIKE 'توفّر 1 من 2%'), count(*) FILTER (WHERE title LIKE 'تم توفير طلب المواد%') FROM notifications WHERE account_id = $1`, zaid).Scan(&partial, &full)
	if partial != 1 || full != 1 {
		t.Errorf("TestRule_3_1_PartialNotified: %d %d", partial, full)
	}
	if st := e.Must(zaidTok, 200, "GET", "/api/v1/me/purchasing/"+id1, nil)["status"]; st != "done" {
		t.Errorf("كل المواد تمّت = تم التوفير: %v", st)
	}
	var stockMoves int
	e.DB.QueryRow(`SELECT count(*) FROM stock_moves WHERE ref LIKE 'MR-%'`).Scan(&stockMoves)
	if stockMoves != 1 {
		t.Errorf("النص الحر ما يدخل المخزن: %d", stockMoves)
	}

	// ── ٣.١٠ العرضين على المجموع + ٣.٨ فوگ حد الموافقة يرفع للإدارة، والرفض يرجع للتسعير ──
	e.Must(O, 200, "PUT", "/api/v1/purchasing/settings", map[string]any{"twoQuoteLimit": 500000, "approveLimit": 500000, "pctOverStandard": 10, "pctSupplierRaise": 15, "pctBias": 70})
	e.Expect(buyerTok, 404, "PUT", "/api/v1/purchasing/settings", map[string]any{"twoQuoteLimit": 1}, "الإعدادات للنطاق الكامل")
	r2 := req(zaidTok, 201, map[string]any{"kind": "customer", "bookingCode": strings.ToLower(bk), "lines": []any{map[string]any{"productId": prod, "qty": 30}}}, "طلب للزبون")
	id2 := r2["id"].(string)
	d2 := e.Must(buyerTok, 200, "GET", "/api/v1/purchasing/requests/"+id2, nil)
	if d2["booking"] != bk || d2["customer"] != "علي حسن كاظم جواد" {
		t.Errorf("TestRule_3_1_CustomerShowsBooking: %v", d2)
	}
	l3 := d2["items"].([]any)[0].(map[string]any)["id"].(string)
	one := []any{map[string]any{"lineId": l3, "supplierId": s1, "unitPrice": 20000}} // 600,000
	price(buyerTok, 400, id2, map[string]any{"lines": one}, "TestRule_3_10_TwoQuotesOverLimit")
	price(buyerTok, 400, id2, map[string]any{"lines": one, "quotes": []any{map[string]any{"supplierId": s2, "total": 550000}}}, "TestRule_3_10_CheaperNeedsJustification")
	price(buyerTok, 400, id2, map[string]any{"lines": one, "quotes": []any{map[string]any{"supplierId": s1, "total": 550000}}}, "العرض الثاني من نفس المورد")
	price(buyerTok, 200, id2, map[string]any{"lines": one, "quotes": []any{map[string]any{"supplierId": s2, "total": 550000}}, "justification": "الثاني ما عنده الكمية كلها"}, "تسعير بعرضين")
	decide(headTok, "approve")
	if st := e.Must(buyerTok, 200, "GET", "/api/v1/purchasing/requests/"+id2, nil)["status"]; st != "approval" {
		t.Fatalf("TestRule_3_8_OverLimitGoesUp (بعد سلاسل التوريد يروح للإدارة): %v", st)
	}
	decide(adminTok, "reject")
	if st := e.Must(buyerTok, 200, "GET", "/api/v1/purchasing/requests/"+id2, nil)["status"]; st != "new" {
		t.Fatalf("TestRule_3_8_RejectedBackToPricing: %v", st)
	}
	price(buyerTok, 200, id2, map[string]any{"lines": []any{map[string]any{"lineId": l3, "supplierId": s2, "unitPrice": 18000}}, "quotes": []any{map[string]any{"supplierId": s1, "total": 600000}}}, "جولة ثانية أرخص")
	decide(headTok, "approve")
	decide(adminTok, "approve")
	d2 = e.Must(buyerTok, 200, "GET", "/api/v1/purchasing/requests/"+id2, nil)
	if d2["status"] != "buying" || d2["round"].(float64) != 2 || len(d2["quotes"].([]any)) != 4 {
		t.Fatalf("جولتين وعروضهن محفوظة: %v", d2)
	}
	done(400, id2, l3, map[string]any{"qty": 30, "unitPrice": 20000, "locationId": mainLoc, "rating": rate}, "TestRule_3_8_DoneNotAboveApproved (مراجعة 12-04: 20,000 > 18,000 + 10٪)")
	done(200, id2, l3, map[string]any{"qty": 30, "unitPrice": 18000, "locationId": mainLoc, "rating": rate}, "تم للزبون")
	var toBooking float64
	e.DB.QueryRow(`SELECT COALESCE(sum(-m.qty), 0) FROM stock_moves m JOIN bookings b ON b.id = m.booking_id WHERE m.kind = 'issue' AND b.code = $1`, bk).Scan(&toBooking)
	e.DB.QueryRow(`SELECT COALESCE(sum(qty), 0) FROM stock_moves WHERE product_id = $1`, prod).Scan(&bal)
	if toBooking != 30 || bal != 10 {
		t.Errorf("TestRule_3_11_CustomerIssuedToBooking: %v %v", toBooking, bal)
	}

	// ── الرفض والسحب ──
	r3 := req(zaidTok, 201, map[string]any{"kind": "internal", "lines": []any{map[string]any{"description": "قرطاسية", "qty": 1}}}, "ثالث")
	e.Expect(buyerTok, 400, "POST", "/api/v1/purchasing/requests/"+r3["id"].(string)+"/reject", map[string]any{}, "الرفض بلا سبب")
	e.Must(buyerTok, 200, "POST", "/api/v1/purchasing/requests/"+r3["id"].(string)+"/reject", map[string]any{"reason": "موجودة بالمخزن"})
	e.Expect(buyerTok, 400, "POST", "/api/v1/purchasing/requests/"+r3["id"].(string)+"/reject", map[string]any{"reason": "مرة ثانية"}, "المحسوم ما ينعاد")
	r4 := req(zaidTok, 201, map[string]any{"kind": "internal", "lines": []any{map[string]any{"description": "قرطاسية", "qty": 1}}}, "رابع")
	e.Must(zaidTok, 200, "POST", "/api/v1/me/purchasing/"+r4["id"].(string)+"/withdraw", map[string]any{"reason": "ما أحتاجها"})

	// ── ٣.٩ «للشراء» من العُدد ← طلب احتياج باسم صاحب طلب الأداة ──
	tx2, _ := e.DB.BeginTx(ctx, nil)
	if err := ps.FromTools(ctx, tx2, e.OwnerActor(), zaid, "00000000-0000-0000-0000-0000000000aa", "دريل", 1); err != nil {
		t.Fatal(err)
	}
	tx2.Commit()
	var src string
	e.DB.QueryRow(`SELECT source FROM material_requests WHERE tool_request_id IS NOT NULL AND requester_id = $1`, zaid).Scan(&src)
	if src != "tools" {
		t.Errorf("TestRule_3_9_FromTools: %q", src)
	}

	// ── الحمايات ──
	for _, q := range []string{
		`DELETE FROM suppliers WHERE id = '` + s1 + `'`,
		`UPDATE material_lines SET provided_price = 1 WHERE id = '` + l1 + `'`,
		`UPDATE supplier_ratings SET price = 1`,
		`UPDATE material_requests SET status = 'new' WHERE id = '` + id1 + `'`,
		`DELETE FROM material_quotes`,
	} {
		if _, err := e.DB.Exec(q); err == nil {
			t.Errorf("TestRule_3_1_Guards: %s", q)
		}
	}
	if l := e.Must(buyerTok, 200, "GET", "/api/v1/purchasing/suppliers/company", nil)["list"].([]any); func() bool {
		for _, x := range l {
			if m := x.(map[string]any); m["id"] == s1 {
				return m["rating"].(float64) != 4.2 || m["ratings"].(float64) != 1
			}
		}
		return true
	}() {
		t.Error("TestRule_3_14_SupplierAverage (4+5+3+4+5)/5 = 4.2")
	}
	// ── مراجعة 12-04: تقسيم المواد على موردين مو «عرض ثاني»، والإرجاع للتسعير، والتسكير باللي تم ──
	rq4 := req(zaidTok, 201, map[string]any{"kind": "internal", "lines": []any{map[string]any{"description": "راوتر", "qty": 1}, map[string]any{"description": "سويچ", "qty": 1}}}, "رابع")
	idq4 := rq4["id"].(string)
	itq4 := e.Must(buyerTok, 200, "GET", "/api/v1/purchasing/requests/"+idq4, nil)["items"].([]any)
	aq4, bq4 := itq4[0].(map[string]any)["id"].(string), itq4[1].(map[string]any)["id"].(string)
	price(buyerTok, 400, idq4, map[string]any{"lines": []any{map[string]any{"lineId": aq4, "supplierId": s1, "unitPrice": 300000}, map[string]any{"lineId": bq4, "supplierId": s2, "unitPrice": 300000}}}, "TestRule_3_10_SplitIsNotSecondQuote")
	price(buyerTok, 200, idq4, map[string]any{"lines": []any{map[string]any{"lineId": aq4, "supplierId": s1, "unitPrice": 100000}, map[string]any{"lineId": bq4, "supplierId": s2, "unitPrice": 100000}}}, "تحت الحد")
	decide(headTok, "approve")
	e.Expect(buyerTok, 400, "POST", "/api/v1/purchasing/requests/"+idq4+"/close-rest", map[string]any{"reason": "ماكو"}, "التسكير قبل ما تتم مادة")
	e.Expect(buyerTok, 400, "POST", "/api/v1/purchasing/requests/"+idq4+"/reprice", map[string]any{}, "الإرجاع بلا سبب")
	e.Must(buyerTok, 200, "POST", "/api/v1/purchasing/requests/"+idq4+"/reprice", map[string]any{"reason": "المورد رفع السعر"})
	if st := e.Must(buyerTok, 200, "GET", "/api/v1/purchasing/requests/"+idq4, nil)["status"]; st != "new" {
		t.Errorf("TestRule_3_8_ReturnToPricing: %v", st)
	}
	price(buyerTok, 200, idq4, map[string]any{"lines": []any{map[string]any{"lineId": aq4, "supplierId": s1, "unitPrice": 120000}, map[string]any{"lineId": bq4, "supplierId": s2, "unitPrice": 100000}}}, "تسعير جديد")
	decide(headTok, "approve")
	done(200, idq4, aq4, map[string]any{"qty": 1, "unitPrice": 120000, "rating": rate}, "تم الراوتر")
	e.Expect(buyerTok, 400, "POST", "/api/v1/purchasing/requests/"+idq4+"/reprice", map[string]any{"reason": "غلط"}, "TestRule_3_8_NoRepriceAfterDone (الإرجاع بعد ما تمت مادة)")
	e.Must(buyerTok, 200, "POST", "/api/v1/purchasing/requests/"+idq4+"/close-rest", map[string]any{"reason": "السويچ مقطوع بالسوگ"})
	if st := e.Must(zaidTok, 200, "GET", "/api/v1/me/purchasing/"+idq4, nil)["status"]; st != "done" {
		t.Errorf("TestRule_3_1_CloseRest: %v", st)
	}
}
