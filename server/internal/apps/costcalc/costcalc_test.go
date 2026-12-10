package costcalc_test

import (
	"testing"

	"alamani/internal/apps/costcalc"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

func TestCostCalc(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		costcalc.Mount(rt, costcalc.New(e.DB))
	})
	O := e.Owner
	_, staffTok := e.Staff("ccstaff", "موظف")
	e.Expect(staffTok, 404, "GET", "/api/v1/costcalc/network/items", nil, "TestRule_CostCalc_NeedsGrant")
	e.Expect(staffTok, 404, "POST", "/api/v1/costcalc/network/prices", map[string]any{"label": "نقطة", "mode": "flat", "basePrice": 5000}, "TestRule_CostCalc_PricesOwner")

	// الأنماط وشروطها
	e.Expect(O, 400, "POST", "/api/v1/costcalc/network/prices", map[string]any{"label": "نقطة", "mode": "flat", "basePrice": 0}, "TestRule_CostCalc_FlatPositive")
	e.Expect(O, 400, "POST", "/api/v1/costcalc/network/prices", map[string]any{"label": "كيبل", "mode": "tiered", "basePrice": 12000}, "TestRule_CostCalc_TieredIncluded")
	e.Expect(O, 400, "POST", "/api/v1/costcalc/network/prices", map[string]any{"label": "سويج", "mode": "bracket", "brackets": []any{map[string]any{"upTo": 0, "unitPrice": 5000}, map[string]any{"upTo": 10, "unitPrice": 4000}}}, "TestRule_CostCalc_OpenBracketLast")
	e.Expect(O, 400, "POST", "/api/v1/costcalc/network/prices", map[string]any{"label": "نقطة", "mode": "flat", "basePrice": 5000, "x": 1}, "TestRule_CostCalc_StrictJSON")
	flat := e.Must(O, 201, "POST", "/api/v1/costcalc/network/prices", map[string]any{"label": "نقطة شبكة", "mode": "flat", "basePrice": 5000})["id"].(string)
	e.Expect(O, 400, "POST", "/api/v1/costcalc/network/prices", map[string]any{"label": "نقطة شبكة", "mode": "flat", "basePrice": 6000}, "TestRule_CostCalc_UniqueLabel")
	tier := e.Must(O, 201, "POST", "/api/v1/costcalc/network/prices", map[string]any{"label": "مد كيبل", "unit": "متر", "mode": "tiered", "basePrice": 12000, "includedQty": 20, "extraPerUnit": 500})["id"].(string)
	br := e.Must(O, 201, "POST", "/api/v1/costcalc/network/prices", map[string]any{"label": "تركيب AP", "mode": "bracket", "brackets": []any{map[string]any{"upTo": 5, "unitPrice": 20000}, map[string]any{"upTo": 0, "unitPrice": 15000}}})["id"].(string)

	// الحساب: 3 نقاط × 5000 + كيبل 30م (12000 + 10×500) + 8 AP × 15000 − خصم أكبر من المجموع
	r := e.Must(O, 200, "POST", "/api/v1/costcalc/network/calc", map[string]any{"lines": []any{
		map[string]any{"itemId": flat, "quantity": 3}, map[string]any{"itemId": tier, "quantity": 30}, map[string]any{"itemId": br, "quantity": 8}}, "discount": 7000})
	if r["subtotal"].(float64) != 15000+17000+120000 || r["final"].(float64) != 152000-7000 {
		t.Errorf("TestRule_CostCalc_NetworkMath: %v", r)
	}
	r = e.Must(O, 200, "POST", "/api/v1/costcalc/network/calc", map[string]any{"lines": []any{map[string]any{"itemId": tier, "quantity": 5}}, "discount": 999999})
	if r["subtotal"].(float64) != 12000 || r["final"].(float64) != 0 {
		t.Errorf("TestRule_CostCalc_TieredMinimum_DiscountCapped: %v", r)
	}
	e.Expect(O, 400, "POST", "/api/v1/costcalc/network/calc", map[string]any{"lines": []any{map[string]any{"itemId": flat, "quantity": -1}}}, "TestRule_CostCalc_NegativeQty")

	// الإيقاف بسبب بلا حذف، والموقوفة ما تنحسب
	e.Expect(O, 400, "POST", "/api/v1/costcalc/network/prices/"+flat+"/active", map[string]any{"active": false}, "TestRule_CostCalc_StopReason")
	e.Must(O, 200, "POST", "/api/v1/costcalc/network/prices/"+flat+"/active", map[string]any{"active": false, "reason": "تغيّر السعر"})
	e.Expect(O, 400, "POST", "/api/v1/costcalc/network/calc", map[string]any{"lines": []any{map[string]any{"itemId": flat, "quantity": 1}}}, "TestRule_CostCalc_StoppedNotUsed")
	if _, err := e.DB.Exec(`DELETE FROM cost_network_items`); err == nil {
		t.Error("TestRule_CostCalc_NoDelete")
	}
	e.Must(O, 200, "PUT", "/api/v1/costcalc/network/prices/"+tier, map[string]any{"label": "مد كيبل", "unit": "متر", "mode": "tiered", "basePrice": 13000, "includedQty": 20, "extraPerUnit": 500})
	var n int
	e.DB.QueryRow(`SELECT count(*) FROM audit_log WHERE target_type = 'cost_network_item'`).Scan(&n)
	if n != 5 {
		t.Errorf("TestRule_CostCalc_Audited: %d", n)
	}

	// الكاميرات: شيت «حساب تكلفة التنفيذ»
	e.Expect(O, 400, "POST", "/api/v1/costcalc/camera/calc", map[string]any{"placeType": "قصر", "systemType": "IP", "rows": []any{map[string]any{"normalCableMeters": 5}}}, "TestRule_CostCalc_CamPlace")
	c := e.Must(O, 200, "POST", "/api/v1/costcalc/camera/calc", map[string]any{"placeType": "مدرسة او شركة", "systemType": "IP",
		"rows":   []any{map[string]any{"normalCableMeters": 15, "heightAbove3m": true}, map[string]any{"normalCableMeters": 5, "vipCableMeters": 45}, map[string]any{}},
		"extras": map[string]any{"rack": 1, "normalInternetMeters": 10}, "discount": 1000})
	// صف1: 12000×1.3×1.2×1.1 = 20592 · صف2: (10000 + 1.2×15000)×1.3×1.2 = 43680 · الإضافي 15000+2000
	if c["cameraCount"].(float64) != 2 || c["cameras"].(float64) != 20592+43680 || c["extras"].(float64) != 17000 || c["final"].(float64) != 20592+43680+17000-1000 {
		t.Errorf("TestRule_CostCalc_CameraSheet: %v", c)
	}
}

func TestPricingFormulas(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		costcalc.Mount(rt, costcalc.New(e.DB))
	})
	O := e.Owner
	_, staffTok := e.Staff("pfstaff", "موظف")
	e.Expect(staffTok, 404, "GET", "/api/v1/costcalc/formulas", nil, "TestRule_CostCalc_FormulasOwner")
	e.Expect(staffTok, 404, "POST", "/api/v1/costcalc/formulas/try", map[string]any{"expr": "cost", "costs": []int{1}}, "TestRule_CostCalc_FormulasOwner")

	// ماكو معادلة = ماكو سعر زبون
	r := e.Must(O, 200, "POST", "/api/v1/costcalc/price", map[string]any{"cost": 9000})
	if r["customer"] != nil {
		t.Errorf("no formula: %v", r)
	}
	// التجربة ما تحفظ
	r = e.Must(O, 200, "POST", "/api/v1/costcalc/formulas/try", map[string]any{"expr": "IF(الكلفة<=9000; 14000; IF(الكلفة<=19000; 24000; الكلفة*1.25))", "costs": []int{9000, 19000, 40000}})
	rows := r["rows"].([]any)
	if rows[0].(map[string]any)["price"].(float64) != 14000 || rows[1].(map[string]any)["price"].(float64) != 24000 || rows[2].(map[string]any)["price"].(float64) != 50000 {
		t.Errorf("TestRule_CostCalc_FormulaTry: %v", rows)
	}
	e.Expect(O, 400, "POST", "/api/v1/costcalc/formulas/try", map[string]any{"expr": "SYSTEM(cost)", "costs": []int{1}}, "TestRule_CostCalc_FormulaUnknownFunc")
	// الحفظ يرفض معادلة تطلع خطأ على العينات (قسمة على صفر بكلفة 0)
	e.Expect(O, 400, "POST", "/api/v1/costcalc/formulas", map[string]any{"target": "general", "name": "غلط", "expr": "100000/cost"}, "TestRule_CostCalc_FormulaSamples")
	e.Expect(O, 400, "POST", "/api/v1/costcalc/formulas", map[string]any{"target": "x", "name": "غلط", "expr": "cost"}, "TestRule_CostCalc_FormulaTarget")
	g := e.Must(O, 201, "POST", "/api/v1/costcalc/formulas", map[string]any{"target": "general", "name": "شرائح المالك", "expr": "IF(الكلفة<=9000; 14000; IF(الكلفة<=19000; 24000; الكلفة*1.25))"})["id"].(string)
	r = e.Must(O, 200, "POST", "/api/v1/costcalc/price", map[string]any{"cost": 19000})
	if c := r["customer"].(map[string]any); c["price"].(float64) != 24000 || c["formula"] != "شرائح المالك" {
		t.Errorf("TestRule_CostCalc_FormulaApplied: %v", r)
	}
	// الحاسبة الخاصة تغلب العامة، والنسخة الجديدة تطفي القديمة
	e.Must(O, 201, "POST", "/api/v1/costcalc/formulas", map[string]any{"target": "network", "name": "شبكات", "expr": "cost*2"})
	e.Must(O, 201, "POST", "/api/v1/costcalc/formulas", map[string]any{"target": "network", "name": "شبكات ٢", "expr": "cost*1.5"})
	item := e.Must(O, 201, "POST", "/api/v1/costcalc/network/prices", map[string]any{"label": "نقطة", "mode": "flat", "basePrice": 10000})["id"].(string)
	r = e.Must(O, 200, "POST", "/api/v1/costcalc/network/calc", map[string]any{"lines": []any{map[string]any{"itemId": item, "quantity": 2}}})
	if c := r["customer"].(map[string]any); c["price"].(float64) != 30000 || c["target"] != "network" {
		t.Errorf("TestRule_CostCalc_FormulaTargetWins: %v", r)
	}
	l := e.Must(O, 200, "GET", "/api/v1/costcalc/formulas", nil)["list"].([]any)
	active := 0
	for _, x := range l {
		if x.(map[string]any)["active"].(bool) {
			active++
		}
	}
	if len(l) != 3 || active != 2 {
		t.Errorf("TestRule_CostCalc_FormulaVersions: %d/%d", len(l), active)
	}
	// الكاميرات ما عدها خاصة ← العامة
	e.Expect(O, 400, "POST", "/api/v1/costcalc/formulas/"+g+"/off", map[string]any{"reason": ""}, "TestRule_CostCalc_FormulaOffReason")
	e.Must(O, 200, "POST", "/api/v1/costcalc/formulas/"+g+"/off", map[string]any{"reason": "تجربة"})
	e.Expect(O, 404, "POST", "/api/v1/costcalc/formulas/"+g+"/off", map[string]any{"reason": "تجربة"}, "TestRule_CostCalc_FormulaOffOnce")
	r = e.Must(O, 200, "POST", "/api/v1/costcalc/price", map[string]any{"cost": 19000})
	if r["customer"] != nil {
		t.Errorf("off formula still applied: %v", r)
	}
	if _, err := e.DB.Exec(`UPDATE cost_pricing_formulas SET expr = 'cost' WHERE id = $1`, g); err == nil {
		t.Error("TestRule_CostCalc_FormulaFixed")
	}
	if _, err := e.DB.Exec(`DELETE FROM cost_pricing_formulas WHERE id = $1`, g); err == nil {
		t.Error("TestRule_CostCalc_FormulaNoDelete")
	}
}
