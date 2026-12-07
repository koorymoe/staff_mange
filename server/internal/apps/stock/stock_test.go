package stock_test

import (
	"strings"
	"testing"

	"alamani/internal/apps/files"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/settings"
	"alamani/internal/apps/stock"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

func TestStock(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		notifications.Mount(rt, notifications.NewService(e.DB))
		settings.Mount(rt, &settings.Service{DB: e.DB})
		stock.Mount(rt, stock.New(e.DB, files.New(e.DB, t.TempDir())))
	})
	O := e.Owner

	// ── الهيكل: المخزن (supply_procurement) والعُدد (ops_fleet) — كل وحدة إلها موقع ──
	u := e.Unit("supply_procurement", "ops_fleet")
	pos := func(unit, code string) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": "employee", "code": code, "nameAr": "منصب " + code, "authorityRank": 10, "allowsMultiple": true})["id"].(string)
	}
	storePos, fleetPos := pos(u["supply_procurement"], "store_member"), pos(u["ops_fleet"], "fleet_member")
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	mover := role("mover", "stock.move", "stock.view")
	for _, p := range []string{storePos, fleetPos} {
		e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": p, "roleId": mover, "scope": "unit"})
	}
	assign := func(acc, p string) {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}
	s1, s1Tok := e.Staff("store1", "مخزن ١")
	f1, f1Tok := e.Staff("fleet1", "عُدد ١")
	_, nobodyTok := e.Staff("nobody", "بلا دور")
	moveOnly := role("moveonly", "stock.move")
	mPos := pos(u["supply_procurement"], "store_mover")
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": mPos, "roleId": moveOnly, "scope": "unit"})
	m1, m1Tok := e.Staff("mover1", "يحرّك بس")
	assign(s1, storePos)
	assign(f1, fleetPos)
	assign(m1, mPos)

	// ── ٢.٣ المواقع ──
	e.Expect(O, 400, "POST", "/api/v1/stock/locations", map[string]any{"code": "x_loc", "nameAr": "موقع", "unitCode": "no_such_unit"}, "وحدة مو بالهيكل")
	supply := e.Must(O, 201, "POST", "/api/v1/stock/locations", map[string]any{"code": "supply", "nameAr": "مخزن المشتريات", "unitCode": "supply_procurement"})["id"].(string)
	fleet := e.Must(O, 201, "POST", "/api/v1/stock/locations", map[string]any{"code": "fleet", "nameAr": "مخزن العُدد", "unitCode": "ops_fleet"})["id"].(string)
	var main string
	e.DB.QueryRow(`SELECT id FROM stock_locations WHERE code = 'main'`).Scan(&main)

	// ── ٢.١ المنتجات ──
	cat := e.Must(O, 201, "POST", "/api/v1/settings/manage/product_categories", map[string]any{"code": "gps", "nameAr": "أجهزة تتبع"})["id"].(string)
	e.Expect(O, 400, "POST", "/api/v1/stock/products", map[string]any{"code": "has space", "nameAr": "جهاز"}, "رمز غلط")
	e.Expect(O, 400, "POST", "/api/v1/stock/products", map[string]any{"code": "neg", "nameAr": "جهاز", "minQty": -1}, "حد سالب")
	dev := e.Must(O, 201, "POST", "/api/v1/stock/products", map[string]any{"code": "GT06", "nameAr": "جهاز تتبع GT06", "model": "GT06N", "categoryId": cat, "defaultPrice": 45000, "minQty": 5})["id"].(string)
	cable := e.Must(O, 201, "POST", "/api/v1/stock/products", map[string]any{"code": "cable-2m", "nameAr": "كيبل ٢ متر", "unitLabel": "متر"})["id"].(string)
	e.Expect(O, 400, "POST", "/api/v1/stock/products", map[string]any{"code": "GT06", "nameAr": "مكرر"}, "رمز مكرر")
	e.Expect(s1Tok, 404, "POST", "/api/v1/stock/products", map[string]any{"code": "zz", "nameAr": "جهاز"}, "المخزن ما يدير الكتالوج بلا صلاحية")
	// مراجعة الهجوم L1: الكتالوج بلا رصيد — الحد والمجموع null مو صفر وهمي
	if c := e.Must(nobodyTok, 200, "GET", "/api/v1/stock/catalog", nil)["list"].([]any); len(c) != 2 {
		t.Errorf("الكتالوج لكل موظف: %v", c)
	} else {
		for _, x := range c {
			p := x.(map[string]any)
			if p["total"] != nil || p["minQty"] != nil || p["belowMin"] != nil {
				t.Errorf("TestFix_L1_CatalogNull: %v", p)
			}
		}
	}
	// مراجعة الهجوم L28: % و _ بالبحث حرفية
	for q, want := range map[string]int{"%25": 0, "GT_6": 0, "gt06": 1, "_": 0} {
		if c := e.Must(nobodyTok, 200, "GET", "/api/v1/stock/catalog?q="+q, nil)["list"].([]any); len(c) != want {
			t.Errorf("TestFix_L28_StockSearch %q: %d", q, len(c))
		}
	}
	e.Expect(nobodyTok, 404, "GET", "/api/v1/stock/products", nil, "الرصيد بصلاحية")

	// ── ٢.٢ الحركات والرصيد ──
	move := func(tok string, want int, m map[string]any) map[string]any {
		return e.Must(tok, want, "POST", "/api/v1/stock/moves", m)
	}
	move(s1Tok, 201, map[string]any{"kind": "receive", "productId": dev, "locationId": supply, "qty": 10, "unitCost": 30000, "ref": "فاتورة 12"})
	code, out := e.Call(s1Tok, "POST", "/api/v1/stock/moves", map[string]any{"kind": "issue", "productId": dev, "locationId": supply, "qty": 11, "target": "employee", "accountId": f1})
	if code != 400 || !strings.Contains(out["error"].(string), "ما يكفي") {
		t.Errorf("TestRule_2_2_NoNegativeBalance: %d %v", code, out)
	}
	e.Expect(s1Tok, 400, "POST", "/api/v1/stock/moves", map[string]any{"kind": "issue", "productId": dev, "locationId": supply, "qty": 1}, "TestRule_2_2_IssueNeedsTarget")
	e.Expect(s1Tok, 400, "POST", "/api/v1/stock/moves", map[string]any{"kind": "issue", "productId": dev, "locationId": supply, "qty": 1, "target": "project"}, "المشروع بلا اسم")
	e.Expect(s1Tok, 400, "POST", "/api/v1/stock/moves", map[string]any{"kind": "issue", "productId": dev, "locationId": supply, "qty": 1, "target": "booking", "bookingId": "00000000-0000-0000-0000-000000000000"}, "حجز مو موجود")
	e.Expect(s1Tok, 400, "POST", "/api/v1/stock/moves", map[string]any{"kind": "receive", "productId": dev, "locationId": supply, "qty": -3}, "استلام بالسالب")
	e.Expect(s1Tok, 400, "POST", "/api/v1/stock/moves", map[string]any{"kind": "adjust", "productId": dev, "locationId": supply, "qty": -1}, "TestRule_2_2_AdjustNeedsReason")
	move(s1Tok, 201, map[string]any{"kind": "issue", "productId": dev, "locationId": supply, "qty": 2, "target": "employee", "accountId": f1})
	move(s1Tok, 201, map[string]any{"kind": "adjust", "productId": dev, "locationId": supply, "qty": -1, "reason": "جرد — واحد عاطل"})

	// ── ٢.٣ النطاق: كل واحد بمواقع وحدته؛ الموقع بلا وحدة للشركة كلها ──
	e.Expect(f1Tok, 404, "POST", "/api/v1/stock/moves", map[string]any{"kind": "receive", "productId": cable, "locationId": supply, "qty": 5}, "TestRule_2_3_OtherUnitLocation")
	e.Expect(s1Tok, 404, "POST", "/api/v1/stock/moves", map[string]any{"kind": "receive", "productId": cable, "locationId": main, "qty": 5}, "TestRule_2_3_NoUnitNeedsAll")
	move(O, 201, map[string]any{"kind": "receive", "productId": cable, "locationId": main, "qty": 50})
	move(f1Tok, 201, map[string]any{"kind": "receive", "productId": cable, "locationId": fleet, "qty": 5})
	e.Expect(s1Tok, 404, "POST", "/api/v1/stock/moves", map[string]any{"kind": "transfer", "productId": dev, "locationId": supply, "toLocationId": fleet, "qty": 1}, "TestRule_2_3_TransferBothCovered")

	// النقل: سطرين بنفس الرقم، والمجموع ما يتغير
	e.Expect(O, 400, "POST", "/api/v1/stock/moves", map[string]any{"kind": "transfer", "productId": dev, "locationId": supply, "toLocationId": supply, "qty": 1}, "نقل لنفس الموقع")
	move(O, 201, map[string]any{"kind": "transfer", "productId": dev, "locationId": supply, "toLocationId": fleet, "qty": 3})
	var pairs, legs int
	e.DB.QueryRow(`SELECT count(DISTINCT transfer_id), count(*) FROM stock_moves WHERE transfer_id IS NOT NULL`).Scan(&pairs, &legs)
	if pairs != 1 || legs != 2 {
		t.Errorf("TestRule_2_2_TransferTwoLegs: %d %d", pairs, legs)
	}
	prods := e.Must(s1Tok, 200, "GET", "/api/v1/stock/products", nil)["list"].([]any)
	var d map[string]any
	for _, p := range prods {
		if p.(map[string]any)["id"] == dev {
			d = p.(map[string]any)
		}
	}
	by := d["byLocation"].(map[string]any)
	if d["total"].(float64) != 7 || by[supply].(float64) != 4 || by[fleet].(float64) != 3 {
		t.Errorf("TestRule_2_2_BalanceFromMoves: %v", d)
	}

	// ── ٢.٤ الحد الأدنى: تنبيه مرة وحدة لما ينزل تحته ──
	notes := func(tok string) int {
		n := 0
		for _, x := range e.Must(tok, 200, "GET", "/api/v1/me/notifications", nil)["list"].([]any) {
			if x.(map[string]any)["category"] == "stock" {
				n++
			}
		}
		return n
	}
	if notes(s1Tok) != 0 {
		t.Errorf("لسه فوق الحد (7 ≥ 5)")
	}
	move(s1Tok, 201, map[string]any{"kind": "issue", "productId": dev, "locationId": supply, "qty": 3, "target": "other", "ref": "معرض البصرة"})
	if notes(m1Tok) != 0 {
		t.Error("TestRule_2_4_MinAlertNeedsView: اللي يحرّك بس وما يشوف الرصيد ما يوصله")
	}
	if notes(s1Tok) != 1 || notes(f1Tok) != 1 || notes(nobodyTok) != 0 {
		t.Errorf("TestRule_2_4_MinAlertToMovers: %d %d %d", notes(s1Tok), notes(f1Tok), notes(nobodyTok))
	}
	move(s1Tok, 201, map[string]any{"kind": "return", "productId": dev, "locationId": supply, "qty": 1})
	move(s1Tok, 201, map[string]any{"kind": "issue", "productId": dev, "locationId": supply, "qty": 1, "target": "other", "ref": "عينة"})
	if notes(s1Tok) != 1 {
		t.Errorf("TestRule_2_4_AlertOncePerDay: %d", notes(s1Tok))
	}
	if d := e.Must(s1Tok, 200, "GET", "/api/v1/stock/products?q=GT06", nil)["list"].([]any)[0].(map[string]any); d["belowMin"] != true {
		t.Errorf("belowMin: %v", d)
	}

	// ── الحركات ما تتعدل ولا تنحذف، والمنتج ما ينحذف، والرمز ثابت ──
	if _, err := e.DB.Exec(`UPDATE stock_moves SET qty = 100`); err == nil {
		t.Errorf("TestRule_2_2_MovesImmutable (تعديل)")
	}
	if _, err := e.DB.Exec(`DELETE FROM stock_moves`); err == nil {
		t.Errorf("TestRule_2_2_MovesImmutable (حذف)")
	}
	if _, err := e.DB.Exec(`DELETE FROM stock_products WHERE id = $1`, cable); err == nil {
		t.Errorf("TestRule_2_1_NoDelete")
	}
	if _, err := e.DB.Exec(`UPDATE stock_products SET code = 'X9' WHERE id = $1`, cable); err == nil {
		t.Errorf("TestRule_2_1_CodeFixed")
	}
	e.Expect(O, 400, "POST", "/api/v1/stock/products/"+cable+"/active", map[string]any{"active": false}, "الإيقاف بسبب")
	e.Must(O, 200, "POST", "/api/v1/stock/products/"+cable+"/active", map[string]any{"active": false, "reason": "ما نشتغل بيه"})
	e.Expect(O, 400, "POST", "/api/v1/stock/moves", map[string]any{"kind": "receive", "productId": cable, "locationId": main, "qty": 1}, "استلام لمنتج موقوف")
	move(O, 201, map[string]any{"kind": "issue", "productId": cable, "locationId": main, "qty": 1, "target": "other", "ref": "تصريف الباقي"})
	if c := e.Must(nobodyTok, 200, "GET", "/api/v1/stock/catalog", nil)["list"].([]any); len(c) != 1 {
		t.Errorf("الموقوف يطلع من الكتالوج: %v", c)
	}
	e.Expect(O, 400, "POST", "/api/v1/stock/locations/"+fleet+"/active", map[string]any{"active": false, "reason": "نسكره"}, "TestRule_2_3_LocationWithBalance")
	if m := e.Must(s1Tok, 200, "GET", "/api/v1/stock/moves?product="+dev, nil)["list"].([]any); len(m) != 8 { // استلام، صرف، تسوية، نقل (سطرين)، صرف، إرجاع، صرف
		t.Errorf("سجل الحركات: %d", len(m))
	}
}
