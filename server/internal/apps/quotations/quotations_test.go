package quotations_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"alamani/internal/apps/bookings"
	"alamani/internal/apps/customers"
	"alamani/internal/apps/files"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/quotations"
	"alamani/internal/apps/services"
	"alamani/internal/apps/settings"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

func TestQuotations(t *testing.T) {
	var qs *quotations.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		notifications.Mount(rt, notifications.NewService(e.DB))
		settings.Mount(rt, &settings.Service{DB: e.DB})
		customers.Mount(rt, customers.New(e.DB, wf))
		bk := bookings.New(e.DB, wf, files.New(e.DB, t.TempDir()))
		bookings.Mount(rt, bk)
		qs = quotations.New(e.DB, wf, e.Eng, bk)
		quotations.Mount(rt, qs)
	})
	O, ctx := e.Owner, context.Background()

	// ── ١.١ ثلاث درجات: رئيس (الكل) · عضو مشاريع (عروضه) · مبيعات (يسوي بس) ──
	u := e.Unit("projects", "sales")
	pos := func(unit, kind, code string, rank int) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": rank, "allowsMultiple": true})["id"].(string)
	}
	head, member, seller := pos(u["projects"], "unit_manager", "pm_head", 60), pos(u["projects"], "employee", "pm_member", 10), pos(u["sales"], "employee", "seller", 10)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	for p, r := range map[string]string{
		head:   role("q_all", "quotations.create", "quotations.own", "quotations.all", "quotations.settings", "bookings.view"),
		member: role("q_own", "quotations.create", "quotations.own"),
		seller: role("q_create", "quotations.create"),
	} {
		e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": p, "roleId": r, "scope": "unit"})
	}
	ali, aliTok := e.Staff("ali", "علي")
	omar, omarTok := e.Staff("omar", "عمر")
	sara, saraTok := e.Staff("sara", "سارة")
	_, zaidTok := e.Staff("zaid", "زيد")
	for acc, p := range map[string]string{ali: head, omar: member, sara: seller} {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}

	sv, own := services.New(e.DB), e.OwnerActor()
	cam, _ := sv.Create(ctx, own, services.SvcIn{Code: "cctv", NameAr: "كاميرات", Category: "cctv"})
	item, _ := sv.AddItem(ctx, own, cam, services.ItemIn{Code: "install", NameAr: "تنصيب كاميرا", Mode: "per_unit", UnitLabel: "كاميرا"})
	if _, err := sv.SetPrice(ctx, own, item, services.PriceIn{Params: services.Params{Amount: 50000}, From: apptest.Day(0), Reason: "سعر"}); err != nil {
		t.Fatal(err)
	}
	cust := e.Must(O, 201, "POST", "/api/v1/customers", map[string]any{"kind": "person", "name": "أحمد علي حسين كاظم", "phone": "07701234567", "address": map[string]string{"text": "الجادرية"}})["id"].(string)
	kind := e.Must(O, 201, "POST", "/api/v1/settings/manage/booking_kinds", map[string]any{"code": "new", "nameAr": "جديد"})["id"].(string)

	// ── ٥.١ قالب الشروط الافتراضي ──
	e.Expect(omarTok, 404, "POST", "/api/v1/quotations/settings/terms", map[string]any{"name": "عام", "body": "الدفع 50٪ مقدماً"}, "العضو يكتب القوالب")
	terms := e.Must(aliTok, 201, "POST", "/api/v1/quotations/settings/terms", map[string]any{"name": "عام", "body": "الدفع 50٪ مقدماً والباقي بعد التسليم.", "isDefault": true})["id"].(string)
	e.Must(aliTok, 200, "PUT", "/api/v1/quotations/settings", map[string]any{"validityDays": 15, "discountLimitPct": 5, "taxPct": 10, "companyName": "شركة الأماني للأنظمة الأمنية"})
	e.Expect(aliTok, 400, "PUT", "/api/v1/quotations/settings", map[string]any{"validityDays": 15, "discountLimitPct": 5, "taxPct": 10, "companyName": strings.Repeat("شركة ", 200)}, "TestFix_L16_CompanyNameLength")

	svcLine := func(qty float64) map[string]any {
		return map[string]any{"kind": "service", "serviceId": cam, "item": "install", "qty": qty}
	}
	manual := map[string]any{"kind": "manual", "description": "كيبل شبكة إضافي", "unitLabel": "متر", "qty": 20, "unitPrice": 1000}
	create := func(tok string, want int, body map[string]any, why string) map[string]any {
		t.Helper()
		code, out := e.Call(tok, "POST", "/api/v1/quotations", body)
		if code != want {
			t.Fatalf("%s: %d (المتوقع %d) %v", why, code, want, out)
		}
		return out
	}
	create(zaidTok, 404, map[string]any{"customerId": cust, "lines": []any{svcLine(1)}}, "بلا درجة")
	create(omarTok, 400, map[string]any{"customerId": cust, "lines": []any{}}, "بلا بنود")
	create(omarTok, 400, map[string]any{"customerId": cust, "lines": []any{map[string]any{"kind": "manual", "description": "x", "qty": 1, "unitPrice": -5}}}, "TestRule_2_2_NoNegativePrice")
	create(omarTok, 400, map[string]any{"customerId": cust, "lines": []any{svcLine(-1)}}, "TestRule_2_2_NoNegativeQty")

	// عضو المشاريع: 4 كاميرات (200,000) + كيبل (20,000) = 220,000
	q1 := create(omarTok, 201, map[string]any{"customerId": cust, "lines": []any{svcLine(4), manual}, "notes": "بيت طابقين"}, "عرض صحيح")
	id1 := q1["id"].(string)
	// مراجعة الهجوم L28: % و _ بالبحث حرفية — مو «كل شي»
	if l := e.Must(aliTok, 200, "GET", "/api/v1/quotations?q=%25", nil)["list"].([]any); len(l) != 0 {
		t.Errorf("TestFix_L28_LikeEscaped: %d", len(l))
	}
	if l := e.Must(aliTok, 200, "GET", "/api/v1/quotations?q=qt-", nil)["list"].([]any); len(l) != 1 {
		t.Errorf("البحث العادي: %d", len(l))
	}
	if !strings.HasPrefix(q1["code"].(string), "QT-"+time.Now().Format("2006")+"-0001") {
		t.Errorf("TestRule_3_6_CodeFromDB: %v", q1["code"])
	}
	d := e.Must(omarTok, 200, "GET", "/api/v1/quotations/"+id1, nil)
	v := d["versions"].([]any)[0].(map[string]any)
	if v["sums"].(map[string]any)["subtotal"].(float64) != 220000 || v["terms"] != "الدفع 50٪ مقدماً والباقي بعد التسليم." || v["state"] != "draft" {
		t.Errorf("TestRule_5_1_DefaultTerms + المجموع: %v", v)
	}

	// ── ٢.٢ بند المنتج من كتالوج المخزن: الوصف والوحدة منه، والسعر حر ──
	var prod, off string
	e.DB.QueryRow(`INSERT INTO stock_products (code, name_ar, model, unit_label, default_price) VALUES ('GT06', 'جهاز تتبع', 'GT06N', 'جهاز', 45000) RETURNING id`).Scan(&prod)
	e.DB.QueryRow(`INSERT INTO stock_products (code, name_ar, active, reason) VALUES ('OLD1', 'جهاز قديم', false, 'ما نبيعه') RETURNING id`).Scan(&off)
	create(omarTok, 400, map[string]any{"customerId": cust, "lines": []any{map[string]any{"kind": "product", "productId": off, "qty": 1, "unitPrice": 1}}}, "TestRule_2_2_ProductFromActiveCatalog")
	qp := create(omarTok, 201, map[string]any{"customerId": cust, "lines": []any{map[string]any{"kind": "product", "productId": prod, "qty": 2, "unitPrice": 50000}}}, "بند منتج")
	pl := e.Must(omarTok, 200, "GET", "/api/v1/quotations/"+qp["id"].(string), nil)["versions"].([]any)[0].(map[string]any)["lines"].([]any)[0].(map[string]any)
	if pl["description"] != "جهاز تتبع (GT06N)" || pl["unitLabel"] != "جهاز" || pl["productId"] != prod || pl["total"].(float64) != 100000 {
		t.Errorf("TestRule_2_2_ProductLineFromCatalog: %v", pl)
	}
	if _, err := e.DB.Exec(`INSERT INTO quotation_lines (version_id, sort, kind, description, qty, unit_price, total, product_id) SELECT version_id, 9, 'manual', 'x', 1, 1, 1, product_id FROM quotation_lines WHERE product_id IS NOT NULL LIMIT 1`); err == nil {
		t.Error("product_id بس لبند المنتج")
	}

	// ── ١.١–١.٢ الرؤية: مو إلك = «مو موجود» ──
	e.Expect(saraTok, 404, "GET", "/api/v1/quotations/"+id1, nil, "TestRule_1_2_NotYoursIsNotFound")
	e.Must(aliTok, 200, "GET", "/api/v1/quotations/"+id1, nil)
	if l := e.Must(saraTok, 200, "GET", "/api/v1/quotations", nil)["list"].([]any); len(l) != 0 {
		t.Error("المبيعات تشوف عروض غيرها")
	}

	// ── ٢.١ سعر الخدمة من الكتالوج — ما يتعدل باليد ──
	e.Must(omarTok, 200, "PUT", "/api/v1/quotations/"+id1+"/draft", map[string]any{"lines": []any{map[string]any{"kind": "service", "serviceId": cam, "item": "install", "qty": 4, "unitPrice": 1}, manual},
		"discount": map[string]any{"kind": "pct", "value": 5}})
	v = e.Must(omarTok, 200, "GET", "/api/v1/quotations/"+id1, nil)["versions"].([]any)[0].(map[string]any)
	if l := v["lines"].([]any)[0].(map[string]any); l["total"].(float64) != 200000 || l["unitPrice"].(float64) != 50000 {
		t.Errorf("TestRule_2_1_ServicePriceFromCatalog: %v", l)
	}

	// ── ٢.٣ خصم على الحد (5٪) يمشي ── ٢.٤ الضريبة 10٪ بعد الخصم
	if r := e.Must(omarTok, 200, "POST", "/api/v1/quotations/"+id1+"/issue", nil); r["result"] != "issued" {
		t.Fatalf("الإصدار: %v", r)
	}
	d = e.Must(omarTok, 200, "GET", "/api/v1/quotations/"+id1, nil)
	v = d["versions"].([]any)[0].(map[string]any)
	sums := v["sums"].(map[string]any)
	if d["status"] != "issued" || sums["discount"].(float64) != 11000 || sums["tax"].(float64) != 20900 || sums["total"].(float64) != 229900 || v["validUntil"] != apptest.Day(15) {
		t.Errorf("TestRule_2_4_TaxAfterDiscount + ٣.٣ الصلاحية: %v %v", sums, v["validUntil"])
	}
	if !strings.Contains(v["words"].(string), "مائتان وتسعة وعشرون ألف وتسعمائة") {
		t.Errorf("TestRule_2_5_Words: %v", v["words"])
	}

	// ── ٣.٢ المُصدَر لقطة: ما يتعدل لا بالـAPI ولا بالقاعدة ──
	e.Expect(omarTok, 400, "PUT", "/api/v1/quotations/"+id1+"/draft", map[string]any{"lines": []any{svcLine(1)}}, "TestRule_3_2_IssuedIsSnapshot")
	for why, q := range map[string]string{
		"تعديل نسخة مُصدَرة":   `UPDATE quotation_versions SET total = 1 WHERE quotation_id = '` + id1 + `'`,
		"تعديل بند مُصدَر":     `UPDATE quotation_lines SET total = 1 WHERE version_id IN (SELECT id FROM quotation_versions WHERE quotation_id = '` + id1 + `')`,
		"حذف عرض":              `DELETE FROM quotations WHERE id = '` + id1 + `'`,
		"قفزة لمقبول من مسودة": `INSERT INTO quotations (code, customer_id, owner_id, status) VALUES ('QT-2000-9999', '` + cust + `', '` + omar + `', 'accepted')`,
		"تغيير الزبون":         `UPDATE quotations SET customer_id = customer_id, owner_id = '` + ali + `' WHERE id = '` + id1 + `'`,
	} {
		if _, err := e.DB.Exec(q); err == nil {
			t.Errorf("TestRule_DBGuard: %s مشى", why)
		}
	}
	p := e.Must(omarTok, 200, "GET", "/api/v1/quotations/"+id1+"/print/1", nil)
	if p["company"] != "شركة الأماني للأنظمة الأمنية" || p["customer"] != "أحمد علي حسين كاظم" || len(p["lines"].([]any)) != 2 {
		t.Errorf("TestRule_5_2_Print: %v", p)
	}

	// ── ٣.٢ نسخة جديدة: v1 تبقى وتنطبع، وv2 مسودة ──
	e.Expect(saraTok, 404, "POST", "/api/v1/quotations/"+id1+"/revise", nil, "المبيعات تدير بعد الإصدار")
	e.Must(omarTok, 200, "POST", "/api/v1/quotations/"+id1+"/revise", nil)
	e.Must(omarTok, 200, "PUT", "/api/v1/quotations/"+id1+"/draft", map[string]any{"lines": []any{svcLine(6), manual}, "discount": map[string]any{"kind": "amount", "value": 40000}})
	e.Expect(omarTok, 404, "GET", "/api/v1/quotations/"+id1+"/print/2", nil, "المسودة ما تنطبع للزبون")
	e.Must(omarTok, 200, "GET", "/api/v1/quotations/"+id1+"/print/1", nil)

	// ── ٢.٣ خصم فوگ الحد (40,000 من 320,000 = 12.5٪) ← موافقة رئيس الوحدة ──
	if r := e.Must(omarTok, 200, "POST", "/api/v1/quotations/"+id1+"/issue", nil); r["result"] != "pending" {
		t.Fatalf("TestRule_2_3_OverLimitNeedsApproval: %v", r)
	}
	e.Expect(omarTok, 400, "PUT", "/api/v1/quotations/"+id1+"/draft", map[string]any{"lines": []any{svcLine(1)}}, "تعديل وهو بانتظار الموافقة")
	tasks := e.Must(aliTok, 200, "GET", "/api/v1/me/approvals/tasks", nil)["list"].([]any)
	if len(tasks) != 1 {
		t.Fatalf("الخصم لازم يروح لرئيس الوحدة: %v", tasks)
	}
	e.Must(aliTok, 200, "POST", "/api/v1/me/approvals/tasks/"+tasks[0].(map[string]any)["id"].(string)+"/decide", map[string]string{"decision": "reject", "note": "كثير"})
	if d := e.Must(omarTok, 200, "GET", "/api/v1/quotations/"+id1, nil); d["status"] != "draft" {
		t.Errorf("الرفض يرجّعه مسودة: %v", d["status"])
	}
	e.Must(omarTok, 200, "POST", "/api/v1/quotations/"+id1+"/issue", nil)
	tasks = e.Must(aliTok, 200, "GET", "/api/v1/me/approvals/tasks", nil)["list"].([]any)
	e.Must(aliTok, 200, "POST", "/api/v1/me/approvals/tasks/"+tasks[0].(map[string]any)["id"].(string)+"/decide", map[string]string{"decision": "approve"})
	d = e.Must(omarTok, 200, "GET", "/api/v1/quotations/"+id1, nil)
	if d["status"] != "issued" || d["version"].(float64) != 2 {
		t.Errorf("الموافقة تُصدِر v2: %v %v", d["status"], d["version"])
	}

	// ── ٤.٢ القبول ← حجز «جديد» بنفس بنود الخدمات وأسعارها ──
	e.Must(omarTok, 200, "POST", "/api/v1/quotations/"+id1+"/accept", nil)
	e.Expect(omarTok, 400, "POST", "/api/v1/quotations/"+id1+"/reject", map[string]any{"reason": "غيّر رأيه"}, "المقبول ما ينرفض")
	if _, err := sv.SetPrice(ctx, own, item, services.PriceIn{Params: services.Params{Amount: 70000}, From: apptest.Day(1), Reason: "سعر باچر"}); err != nil {
		t.Fatal(err)
	}
	// مراجعة الهجوم C30: حجز عادي لنفس الزبون والخدمة قبل دقيقة ما ينرجع بدل حجز العرض (چان بلا ربط وبسعر القائمة)
	staffBk := e.Must(O, 201, "POST", "/api/v1/bookings", map[string]any{"customerId": cust, "kindId": kind, "services": []any{map[string]any{"serviceId": cam, "lines": []any{map[string]any{"item": "install", "qty": 1}}}}})["id"].(string)
	booking := e.Must(omarTok, 201, "POST", "/api/v1/quotations/"+id1+"/booking", map[string]any{"kindId": kind})
	var linked string
	e.DB.QueryRow(`SELECT COALESCE(booking_id::text, '') FROM quotations WHERE id = $1`, id1).Scan(&linked)
	if booking["existing"] == true || booking["id"] == staffBk || linked != booking["id"] {
		t.Errorf("TestFix_C30_QuoteNotMergedIntoStaffBooking: %v، الربط %q", booking, linked)
	}
	b := e.Must(aliTok, 200, "GET", "/api/v1/bookings/"+booking["id"].(string), nil)
	if b["source"] != "quotation" || b["total"].(float64) != 300000 || len(b["lines"].([]any)) != 1 {
		t.Errorf("TestRule_4_2_AcceptedBecomesBooking: %v %v %d", b["source"], b["total"], len(b["lines"].([]any)))
	}
	// الخصم والضريبة والبند الحر ما ينتقلون للحجز — بس ما يضيعون: ينكتبون بملاحظاته حتى المحاسب يطابق على المتفق
	if n, _ := b["notes"].(string); !strings.Contains(n, "⚠️ من عرض") || !strings.Contains(n, "خصم 40,000") || !strings.Contains(n, "ضريبة") || !strings.Contains(n, "بنود ما انتقلت") {
		t.Errorf("TestRule_4_2_QuoteGapNoted: %q", n)
	}
	e.Expect(omarTok, 400, "POST", "/api/v1/quotations/"+id1+"/booking", map[string]any{"kindId": kind}, "التحويل مرتين")

	// ── ٣.٣ الصلاحية: تنبيه قبل يومين، وبعدها «منتهي»، والقبول بعد الانتهاء ممنوع ──
	q2 := create(saraTok, 201, map[string]any{"customerId": cust, "lines": []any{manual}}, "المبيعات تسوي")["id"].(string)
	e.Must(saraTok, 200, "POST", "/api/v1/quotations/"+q2+"/issue", nil)
	e.Expect(saraTok, 404, "POST", "/api/v1/quotations/"+q2+"/accept", nil, "TestRule_1_1_CreateLevelCannotManage")
	qs.Now = func() time.Time { return time.Now().AddDate(0, 0, 13) }
	if w, x, err := qs.Sweep(ctx); err != nil || w != 1 || x != 0 {
		t.Errorf("TestRule_3_3_WarnTwoDaysBefore: %d %d %v", w, x, err)
	}
	qs.Now = func() time.Time { return time.Now().AddDate(0, 0, 16) }
	if _, x, _ := qs.Sweep(ctx); x != 1 {
		t.Errorf("TestRule_3_3_Expires: %d", x)
	}
	if d := e.Must(aliTok, 200, "GET", "/api/v1/quotations/"+q2, nil); d["status"] != "expired" {
		t.Errorf("منتهي: %v", d["status"])
	}
	e.Expect(aliTok, 400, "POST", "/api/v1/quotations/"+q2+"/accept", nil, "قبول المنتهي")
	e.Must(aliTok, 200, "POST", "/api/v1/quotations/"+q2+"/revise", nil) // التجديد = نسخة جديدة
	qs.Now = time.Now

	// ── ٣.٤ الرفض والسحب بسبب، وماكو حذف ──
	q3 := create(omarTok, 201, map[string]any{"customerId": cust, "lines": []any{svcLine(1)}}, "عرض ثالث")["id"].(string)
	e.Expect(saraTok, 404, "PUT", "/api/v1/quotations/"+q3+"/draft", map[string]any{"lines": []any{svcLine(9)}}, "TestRule_1_2_CannotEditOthers")
	e.Expect(saraTok, 404, "POST", "/api/v1/quotations/"+q3+"/issue", nil, "TestRule_1_2_CannotEditOthers (إصدار)")
	e.Expect(omarTok, 400, "POST", "/api/v1/quotations/"+q3+"/withdraw", map[string]any{}, "سحب بلا سبب")
	e.Must(omarTok, 200, "POST", "/api/v1/quotations/"+q3+"/withdraw", map[string]any{"reason": "الزبون ما يرد"})
	e.Expect(omarTok, 400, "POST", "/api/v1/quotations/"+q3+"/issue", nil, "TestRule_3_4_WithdrawnIsFinal")
	if c2 := create(omarTok, 201, map[string]any{"customerId": cust, "lines": []any{svcLine(1)}}, "خامس (بعد عرض المنتج)"); !strings.HasSuffix(c2["code"].(string), "-0005") {
		t.Errorf("التسلسل: %v", c2["code"])
	}
	e.Must(aliTok, 200, "POST", "/api/v1/quotations/settings/terms/"+terms+"/stop", map[string]any{"reason": "تغيّرت السياسة"})
	if v := e.Must(omarTok, 200, "GET", "/api/v1/quotations/"+id1, nil)["versions"].([]any); v[len(v)-1].(map[string]any)["terms"] == nil {
		t.Error("TestRule_5_1_TermsSnapshot: إيقاف القالب ما يمس العروض القديمة")
	}
	var n int
	e.DB.QueryRow(`SELECT count(*) FROM audit_log WHERE target_type = 'quotation' AND reason = 'حاول يفتح عرض مو إله' AND outcome = 'denied'`).Scan(&n)
	if n != 1 {
		t.Errorf("TestRule_1_2_LoggedAttempt: %d", n)
	}
	// مراجعة 12-04: المالك يقرّ خصمه فوگ الحد بنفسه (چان العرض يعلگ «ينتظر» ومساره مقبول)
	qo := create(O, 201, map[string]any{"customerId": cust, "lines": []any{svcLine(2)}, "discount": map[string]any{"kind": "pct", "value": 20}}, "عرض المالك")
	if r := e.Must(O, 200, "POST", "/api/v1/quotations/"+qo["id"].(string)+"/issue", nil); r["result"] != "issued" {
		t.Errorf("TestRule_2_3_OwnerDiscountIssued: %v", r)
	}

	// ── البروشور (نقل من القديم 12-09): صاحب العرض يحفظه، وغيره «مو موجود»، والقاعدة تحمي الشكل ──
	prof := map[string]any{"services": []string{"cctv", "network"}, "manual": true, "theme": "classic", "warranty": map[string]string{"cctv": "سنتان"}, "includes": []string{"التجهيز", "التركيب"}}
	e.Must(omarTok, 200, "PUT", "/api/v1/quotations/"+id1+"/profile", prof)
	e.Expect(saraTok, 404, "PUT", "/api/v1/quotations/"+id1+"/profile", prof, "TestRule_Profile_NotYours")
	e.Expect(omarTok, 400, "PUT", "/api/v1/quotations/"+id1+"/profile", map[string]any{"theme": "x"}, "TestRule_Profile_Theme")
	e.Expect(omarTok, 400, "PUT", "/api/v1/quotations/"+id1+"/profile", map[string]any{"includes": []string{"النقل"}}, "TestRule_Profile_Includes")
	e.Expect(omarTok, 400, "PUT", "/api/v1/quotations/"+id1+"/profile", map[string]any{"services": []string{"cctv", "cctv"}}, "TestRule_Profile_NoDup")
	e.Expect(omarTok, 400, "PUT", "/api/v1/quotations/"+id1+"/profile", map[string]any{"color": "red"}, "TestRule_Profile_StrictJSON")
	if p, _ := e.Must(omarTok, 200, "GET", "/api/v1/quotations/"+id1, nil)["profile"].(map[string]any); p == nil || p["theme"] != "classic" {
		t.Errorf("TestRule_Profile_Saved: %v", p)
	}
	e.DB.QueryRow(`SELECT count(*) FROM audit_log WHERE target_type = 'quotation' AND reason = 'حفظ بروشور العرض'`).Scan(&n)
	if n != 1 {
		t.Errorf("TestRule_Profile_Audited: %d", n)
	}
}
