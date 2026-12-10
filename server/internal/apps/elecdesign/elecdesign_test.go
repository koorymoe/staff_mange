package elecdesign_test

import (
	"context"
	"testing"

	"alamani/internal/apps/elecdesign"
	"alamani/internal/apps/notifications"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// rules/ELEC-DESIGN.md — تصميم الكهرباء والمساعد والحاسبة.
func TestElecDesign(t *testing.T) {
	var svc *elecdesign.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		notifications.Mount(rt, notifications.NewService(e.DB))
		svc = elecdesign.New(e.DB)
		elecdesign.Mount(rt, svc)
	})
	O := e.Owner
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	grant := func(acc, roleID string) {
		e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": acc, "roleId": roleID, "scope": "global", "startDate": apptest.Day(0), "reason": "اختبار"})
	}
	ali, aliTok := e.Staff("ali", "علي المصمم")
	_, saraTok := e.Staff("sara", "سارة")
	head, headTok := e.Staff("head", "رئيس التصميم")
	sales, salesTok := e.Staff("sales", "المبيعات")
	work := role("e_work", "elecdesign.work")
	grant(ali, work)
	_ = saraTok
	grant(head, role("e_head", "elecdesign.review", "elecdesign.work"))
	grant(sales, role("e_calc", "elecdesign.calc"))

	// ── ١ الفتح والحفظ ──
	e.Expect(salesTok, 404, "POST", "/api/v1/elec/designs", map[string]any{"title": "بيت"}, "الحاسبة ما تفتح تصميم")
	id := e.Must(aliTok, 201, "POST", "/api/v1/elec/designs", map[string]any{"title": "منظومة بيت أبو علي"})["id"].(string)
	e.Expect(headTok, 404, "GET", "/api/v1/elec/designs/"+id, nil, "مسار المصمم = تصميمه بس")
	d := e.Must(headTok, 200, "GET", "/api/v1/elec/review/"+id, nil)
	if d["designer"] != "علي المصمم" || d["code"] != "ED-0001" || len(d["result"].(map[string]any)["sections"].([]any)) != 8 {
		t.Fatalf("TestRule_1_Sections: %v", d["code"])
	}
	inputs := map[string]any{"loads": map[string]any{"items": []map[string]any{
		{"name": "سبلت", "watts": 1400, "qty": 2, "dayHours": 6, "nightHours": 4, "surge": 3},
		{"name": "ثلاجة", "watts": 200, "qty": 1, "dayHours": 12, "nightHours": 12, "surge": 3},
	}}}
	e.Expect(aliTok, 400, "PUT", "/api/v1/elec/designs/"+id, map[string]any{"inputs": map[string]any{"loads": map[string]any{"items": []map[string]any{{"name": "x", "watts": 100, "dayHours": 20, "nightHours": 10}}}}}, "TestRule_2_1_HoursMax24")
	e.Expect(aliTok, 400, "PUT", "/api/v1/elec/designs/"+id, map[string]any{"inputs": inputs, "overrides": map[string]any{"hack.x": 1}}, "TestRule_2_1_KnownKeys")
	res := e.Must(aliTok, 200, "PUT", "/api/v1/elec/designs/"+id, map[string]any{"inputs": inputs, "overrides": map[string]any{"pv.series": 14}})
	if len(res["sections"].([]any)) != 8 {
		t.Fatal("الحفظ يرجّع النتيجة")
	}
	e.Must(aliTok, 200, "POST", "/api/v1/elec/preview", map[string]any{"inputs": inputs})

	// ── ٤ المساعد ──
	list := e.Must(aliTok, 200, "POST", "/api/v1/elec/designs/"+id+"/copilot", nil)["list"].([]any)
	var sug string
	for _, x := range list {
		m := x.(map[string]any)
		if m["code"] == "series_over" {
			sug = m["id"].(string)
		}
	}
	if sug == "" {
		t.Fatalf("TestRule_4_1_SeriesOver: %v", list)
	}
	// الوكيل ما يقرر — حتى لو نادى الخدمة مباشرة
	if err := svc.Decide(context.Background(), core.Actor{Kind: core.Agent, ID: ali}, sug, "accepted"); err == nil {
		t.Error("TestRule_4_2_HumanOnly: الوكيل قبل اقتراح")
	}
	e.Expect(headTok, 404, "POST", "/api/v1/elec/suggestions/"+sug, map[string]any{"decision": "accepted"}, "اقتراح تصميم غيره = 404")
	e.Must(aliTok, 200, "POST", "/api/v1/elec/suggestions/"+sug, map[string]any{"decision": "accepted"})
	e.Expect(aliTok, 400, "POST", "/api/v1/elec/suggestions/"+sug, map[string]any{"decision": "ignored"}, "TestRule_4_2_DecidedFinal")
	d = e.Must(aliTok, 200, "GET", "/api/v1/elec/designs/"+id, nil)
	if ov := d["overrides"].(map[string]any); ov["pv.series"].(float64) >= 14 {
		t.Errorf("TestRule_4_2_AcceptWritesManual: %v", ov)
	}

	// ── ٣ الإرسال والاعتماد ──
	e.Must(aliTok, 200, "POST", "/api/v1/elec/designs/"+id+"/submit", nil)
	e.Expect(aliTok, 400, "PUT", "/api/v1/elec/designs/"+id, map[string]any{"inputs": inputs}, "TestRule_3_1_LockedAfterSubmit")
	if _, err := e.DB.Exec(`UPDATE elec_designs SET inputs = '{}' WHERE id = $1`, id); err == nil {
		t.Error("TestRule_3_1_DBLock")
	}
	var n int
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND category = 'elec'`, head).Scan(&n)
	if n != 1 {
		t.Errorf("TestRule_3_1_ReviewerNotified: %d", n)
	}
	e.Expect(headTok, 400, "POST", "/api/v1/elec/review/"+id, map[string]any{"decision": "return", "note": "لا"}, "TestRule_3_2_ReturnNote")
	e.Must(headTok, 200, "POST", "/api/v1/elec/review/"+id, map[string]any{"decision": "return", "note": "زيد قضيب تأريض"})
	e.Must(aliTok, 200, "PUT", "/api/v1/elec/designs/"+id, map[string]any{"inputs": inputs})
	e.Must(aliTok, 200, "POST", "/api/v1/elec/designs/"+id+"/submit", nil)
	e.Must(headTok, 200, "POST", "/api/v1/elec/review/"+id, map[string]any{"decision": "approve", "note": "تمام بعد التعديل"})

	// رئيس التصميم ما يعتمد شغله
	own := e.Must(headTok, 201, "POST", "/api/v1/elec/designs", map[string]any{"title": "تصميمي"})["id"].(string)
	e.Must(headTok, 200, "PUT", "/api/v1/elec/designs/"+own, map[string]any{"inputs": inputs})
	e.Must(headTok, 200, "POST", "/api/v1/elec/designs/"+own+"/submit", nil)
	e.Expect(headTok, 400, "POST", "/api/v1/elec/review/"+own, map[string]any{"decision": "approve", "note": "تمام تمام"}, "TestRule_3_2_NotOwn")
	if _, err := e.DB.Exec(`DELETE FROM elec_designs`); err == nil {
		t.Error("TestRule_6_NoDelete")
	}

	// ── ٥ الحاسبة ──
	e.Expect(aliTok, 404, "POST", "/api/v1/elec/solar-calc", map[string]any{"monthlyKWh": 500}, "الحاسبة بصلاحيتها")
	c := e.Must(salesTok, 200, "POST", "/api/v1/elec/solar-calc", map[string]any{"monthlyKWh": 500})
	if c["kw"].(float64) != 4 || c["panels"].(float64) != 8 || c["batteryAh"].(float64) != 105 {
		t.Errorf("TestRule_5_OldFormula: %v", c)
	}
	e.Expect(salesTok, 404, "PUT", "/api/v1/elec/solar-settings", map[string]any{"sunHours": 5}, "الإعدادات للعام بس")
	e.Expect(O, 400, "PUT", "/api/v1/elec/solar-settings", map[string]any{"sunHours": 50, "panelW": 550, "batteryV": 48, "dod": 0.8, "daysInMonth": 30}, "TestRule_5_Sane")
	e.Must(O, 200, "PUT", "/api/v1/elec/solar-settings", map[string]any{"sunHours": 5, "panelW": 600, "batteryV": 48, "dod": 0.8, "daysInMonth": 30, "ironPerKW": 70000, "programPerKW": 45000, "installPerKW": 60000, "ironPerAmp": 70000, "programPerAmp": 60000, "installPerAmp": 50000})
	c = e.Must(salesTok, 200, "POST", "/api/v1/elec/solar-calc", map[string]any{"monthlyKWh": 500})
	if c["kw"].(float64) != 4 || c["panels"].(float64) != 7 {
		t.Errorf("TestRule_5_DefaultsFromSettings: %v", c)
	}
	c = e.Must(salesTok, 200, "POST", "/api/v1/elec/solar-calc", map[string]any{"monthlyKWh": 500, "params": map[string]any{"sunHours": 4}, "panels": 10})
	if c["kw"].(float64) != 5 || c["panels"].(float64) != 10 {
		t.Errorf("TestRule_5_ManualWins: %v", c)
	}
}
