package services_test

import (
	"context"
	"testing"
	"time"

	"alamani/internal/apps/services"
	"alamani/internal/apps/settings"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

func TestServices(t *testing.T) {
	var svc *services.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		settings.Mount(rt, &settings.Service{DB: e.DB})
		svc = services.New(e.DB)
		services.Mount(rt, svc)
	})
	O := e.Owner
	ctx := context.Background()

	// ── ١.٢ التطوير يدير الخدمات، والأسعار للرئيس بس ──
	u := e.Unit("dev")
	pos := func(kind, code string, rank int, multi bool) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": u["dev"], "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": rank, "allowsMultiple": multi})["id"].(string)
	}
	head := pos("unit_manager", "dev_head", 60, false)
	member := pos("employee", "dev_member", 10, true)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	mgr := role("svc_manage", "services.manage")
	pr := role("svc_prices", "services.manage_prices")
	for p, r := range map[string]string{member: mgr, head: pr} {
		e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": p, "roleId": r, "scope": "unit"})
	}
	ali, aliTok := e.Staff("ali", "علي")    // رئيس
	omar, omarTok := e.Staff("omar", "عمر") // عضو
	_, zaidTok := e.Staff("zaid", "زيد")    // موظف عادي
	for acc, p := range map[string]string{ali: head, omar: member} {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}
	skill := e.Must(O, 201, "POST", "/api/v1/settings/manage/skills", map[string]any{"code": "gps_install", "nameAr": "تركيب جي بي اس"})["id"].(string)

	// ── ٢ الإعدادات: SLA افتراضي 48، مهارة من القائمة، مسؤول منصب فعال ──
	e.Expect(zaidTok, 404, "POST", "/api/v1/services", map[string]any{"code": "gps", "nameAr": "جي بي اس", "category": "gps"}, "موظف عادي يضيف خدمة")
	e.Expect(omarTok, 400, "POST", "/api/v1/services", map[string]any{"code": "GPS X", "nameAr": "جي بي اس", "category": "gps"}, "رمز غلط")
	e.Expect(omarTok, 400, "POST", "/api/v1/services", map[string]any{"code": "gps", "nameAr": "جي بي اس", "category": "boats"}, "نوع مو معروف")
	e.Expect(omarTok, 400, "POST", "/api/v1/services", map[string]any{"code": "gps", "nameAr": "جي بي اس", "category": "gps", "skills": []string{u["dev"]}}, "مهارة مو من القائمة")
	e.Expect(omarTok, 400, "POST", "/api/v1/services", map[string]any{"code": "gps", "nameAr": "جي بي اس", "category": "gps", "ownerPositionId": u["dev"]}, "مسؤول مو منصب")
	gps := e.Must(omarTok, 201, "POST", "/api/v1/services", map[string]any{"code": "gps", "nameAr": "تركيب جي بي اس", "category": "gps",
		"skills": []string{skill, skill}, "requiresDevices": true, "minPhotos": 2, "ownerPositionId": head})["id"].(string)
	e.Expect(omarTok, 400, "POST", "/api/v1/services", map[string]any{"code": "gps", "nameAr": "ثانية", "category": "gps"}, "رمز مكرر")
	m := e.Must(omarTok, 200, "GET", "/api/v1/services/manage", nil)["services"].([]any)[0].(map[string]any)
	if m["slaHours"].(float64) != 48 || len(m["skills"].([]any)) != 1 || m["ownerPosition"] != "منصب dev_head" || m["minPhotos"].(float64) != 2 {
		t.Errorf("TestRule_2_Settings: %v", m)
	}

	// ── ٣.١ بنود بأنماطها ──
	item := func(code, mode string) string {
		return e.Must(omarTok, 201, "POST", "/api/v1/services/"+gps+"/items", map[string]any{"code": code, "nameAr": "بند " + code, "mode": mode, "unitLabel": "جهاز"})["id"].(string)
	}
	e.Expect(omarTok, 400, "POST", "/api/v1/services/"+gps+"/items", map[string]any{"code": "x1", "nameAr": "بند", "mode": "magic"}, "نمط مو معروف")
	install := item("install", "fixed")
	devices := item("devices", "tiers")
	cable := item("cable", "base_extra") // ٣.١ النمطين الجداد (دازاي 12-03)
	e.Expect(omarTok, 400, "POST", "/api/v1/services/"+gps+"/items", map[string]any{"code": "install", "nameAr": "مكرر", "mode": "fixed"}, "رمز بند مكرر")

	// ── ١.٢ العضو ما يحط سعر؛ الرئيس يحط ──
	price := func(tok string, want int, it string, params map[string]any, from, why string) {
		t.Helper()
		e.Expect(tok, want, "POST", "/api/v1/services/items/"+it+"/prices", map[string]any{"params": params, "from": from, "reason": "تسعيرة 2026"}, why)
	}
	price(omarTok, 404, install, map[string]any{"amount": 25000}, apptest.Day(0), "TestRule_1_2_MemberCannotPrice")
	price(aliTok, 400, install, map[string]any{"amount": 25000}, apptest.Day(-1), "TestRule_3_2_NoBackdating")
	price(aliTok, 400, install, map[string]any{"amount": 0}, apptest.Day(0), "مبلغ صفر")
	price(aliTok, 400, devices, map[string]any{"bands": []map[string]any{{"upTo": 0, "amount": 1000}, {"upTo": 5, "amount": 900}}}, apptest.Day(0), "شرائح غلط")
	price(aliTok, 201, install, map[string]any{"amount": 25000}, apptest.Day(0), "سعر التركيب")
	price(aliTok, 201, devices, map[string]any{"bands": []map[string]any{{"upTo": 2, "amount": 50000}, {"upTo": 0, "amount": 40000}}}, apptest.Day(0), "سعر الأجهزة")
	price(aliTok, 400, install, map[string]any{"amount": 30000}, apptest.Day(0), "نفس اليوم مرتين")
	price(aliTok, 400, cable, map[string]any{"amount": 12000}, apptest.Day(0), "مقطوع بلا كمية مشمولة")
	price(aliTok, 201, cable, map[string]any{"amount": 12000, "included": 20, "extra": 1400}, apptest.Day(0), "مقطوع + زيادة")
	if q := e.Must(zaidTok, 200, "POST", "/api/v1/services/quote", map[string]any{"serviceId": gps, "lines": []map[string]any{{"item": "cable", "qty": 30}}}); q["total"].(float64) != 12000+10*1400 {
		t.Errorf("TestRule_3_1_BaseExtra بالحاسبة: %v", q["total"])
	}

	// ── ٣.٢ حاسبة السعر: كل سطر يرجع رقم السعر اللي حسب بيه ──
	q := e.Must(zaidTok, 200, "POST", "/api/v1/services/quote", map[string]any{"serviceId": gps, "lines": []map[string]any{{"item": "install", "qty": 1}, {"item": "devices", "qty": 3}}})
	if q["total"].(float64) != 25000+2*50000+40000 || q["lines"].([]any)[0].(map[string]any)["priceId"] == "" {
		t.Errorf("TestRule_3_2_QuoteUsesCurrentPrice: %v", q)
	}
	e.Expect(zaidTok, 400, "POST", "/api/v1/services/quote", map[string]any{"serviceId": gps, "lines": []map[string]any{{"item": "nope", "qty": 1}}}, "بند مو موجود")

	// ── ٣.٢ سعر جديد من باجر: يسكّر القديم باليوم، واليوم يبقى بالقديم، وباجر بالجديد ──
	price(aliTok, 201, install, map[string]any{"amount": 30000}, apptest.Day(1), "سعر باجر")
	price(aliTok, 400, install, map[string]any{"amount": 35000}, apptest.Day(1), "سعر يتداخل ويا باجر")
	hist := e.Must(aliTok, 200, "GET", "/api/v1/services/items/"+install+"/prices", nil)["list"].([]any)
	if len(hist) != 2 || hist[1].(map[string]any)["to"] != apptest.Day(0) || hist[0].(map[string]any)["to"] != nil {
		t.Errorf("TestRule_3_2_NewPriceClosesOld: %v", hist)
	}
	line := []services.Line{{Item: "install", Qty: 1}}
	now, _ := services.QuoteAt(ctx, e.DB, gps, line, time.Now())
	tom, _ := services.QuoteAt(ctx, e.DB, gps, line, time.Now().AddDate(0, 0, 1))
	if now.Total != 25000 || tom.Total != 30000 || now.Lines[0].PriceID == tom.Lines[0].PriceID {
		t.Errorf("TestRule_3_2_PriceByDay: اليوم %d باجر %d", now.Total, tom.Total)
	}
	if _, err := services.QuoteAt(ctx, e.DB, gps, line, time.Now().AddDate(0, 0, -5)); err == nil {
		t.Error("يوم قبل أي سعر لازم يرجع خطأ، مو صفر")
	}
	l := e.Must(zaidTok, 200, "GET", "/api/v1/services", nil)["list"].([]any)[0].(map[string]any)["items"].([]any)
	for _, x := range l {
		if it := x.(map[string]any); it["code"] == "install" && (it["current"].(map[string]any)["params"].(map[string]any)["amount"].(float64) != 25000 || it["next"] == nil) {
			t.Errorf("القائمة: الحالي والقادم %v", it)
		}
	}

	// ── الإيقاف بسبب، والموقوف يطلع من الحاسبة والقائمة العامة ──
	e.Expect(omarTok, 400, "POST", "/api/v1/services/items/"+devices+"/active", map[string]any{"active": false}, "إيقاف بلا سبب")
	e.Must(omarTok, 200, "POST", "/api/v1/services/items/"+devices+"/active", map[string]any{"active": false, "reason": "ما نبيع أجهزة"})
	e.Expect(zaidTok, 400, "POST", "/api/v1/services/quote", map[string]any{"serviceId": gps, "lines": []map[string]any{{"item": "devices", "qty": 1}}}, "بند موقوف بالحاسبة")
	price(aliTok, 400, devices, map[string]any{"bands": []map[string]any{{"upTo": 0, "amount": 1}}}, apptest.Day(2), "سعر لبند موقوف")
	e.Must(omarTok, 200, "POST", "/api/v1/services/"+gps+"/active", map[string]any{"active": false, "reason": "توقفنا"})
	if l := e.Must(zaidTok, 200, "GET", "/api/v1/services", nil)["list"].([]any); len(l) != 0 {
		t.Error("الخدمة الموقوفة طلعت للموظف")
	}
	e.Must(omarTok, 200, "POST", "/api/v1/services/"+gps+"/active", map[string]any{"active": true})
	e.Must(omarTok, 200, "PUT", "/api/v1/services/"+gps, map[string]any{"nameAr": "تركيب جي بي اس للسيارات", "category": "gps", "slaHours": 24})

	// ── حراسة القاعدة: ماكو حذف، الرمز والنمط والسعر ما يتغيرون ──
	for why, sql := range map[string]string{
		"حذف خدمة":    `DELETE FROM services WHERE id = '` + gps + `'`,
		"تغيير رمز":   `UPDATE services SET code = 'gps2' WHERE id = '` + gps + `'`,
		"تغيير النمط": `UPDATE service_price_items SET mode = 'per_unit' WHERE id = '` + install + `'`,
		"تعديل سعر":   `UPDATE service_prices SET params = '{"amount":1}' WHERE item_id = '` + install + `'`,
		"حذف سعر":     `DELETE FROM service_prices WHERE item_id = '` + install + `'`,
	} {
		if _, err := e.DB.Exec(sql); err == nil {
			t.Errorf("TestRule_DBGuard: %s مشى", why)
		}
	}
	var n int
	e.DB.QueryRow(`SELECT count(*) FROM audit_log WHERE action IN ('services.manage','services.manage_prices')`).Scan(&n)
	if n < 10 {
		t.Errorf("كل تغيير لازم بالسجل: %d", n)
	}
}
