package repairs_test

import (
	"testing"
	"time"

	"alamani/internal/apps/repairs"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// rules/REPAIRS.md — صيانة الأجهزة.
func TestRepairs(t *testing.T) {
	now := time.Now()
	var svc *repairs.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		svc = repairs.New(e.DB)
		svc.Now = func() time.Time { return now }
		repairs.Mount(rt, svc)
	})
	O := e.Owner
	ws, wsTok := e.Staff("rpws", "فني الورشة")
	_, xTok := e.Staff("rpx", "موظف ثاني")
	role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "rp", "nameAr": "الورشة", "actions": []string{"repairs.manage"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": ws, "roleId": role, "scope": "global", "startDate": clock.Format(clock.Day(now)), "reason": "اختبار"})
	var cust, gone string
	e.DB.QueryRow(`INSERT INTO customers (kind, name, phone) VALUES ('person', 'علي حسن كاظم جواد', '07701234567') RETURNING id`).Scan(&cust)
	e.DB.QueryRow(`INSERT INTO customers (kind, name, phone, active, deactivated_at, reason) VALUES ('person', 'زبون موقوف من زمان هواية', '07701234568', false, now(), 'تجربة الإيقاف') RETURNING id`).Scan(&gone)

	// ── ٤ الصلاحية ──
	e.Expect(xTok, 404, "GET", "/api/v1/repairs", nil, "TestRule_4_NoAction404")
	e.Expect(xTok, 404, "GET", "/api/v1/repairs/customers?q=علي", nil, "TestRule_4_LookupGuarded")
	if l := e.Must(wsTok, 200, "GET", "/api/v1/repairs/customers?q=0770123", nil)["list"].([]any); len(l) != 0 {
		t.Errorf("TestRule_1_1_NoPartialPhone: %v", l)
	}
	if l := e.Must(wsTok, 200, "GET", "/api/v1/repairs/customers?q=%2B964%20770%20123%204567", nil)["list"].([]any); len(l) != 1 || l[0].(map[string]any)["id"] != cust || l[0].(map[string]any)["phone"] != "…4567" {
		t.Errorf("TestRule_1_1_ExactPhoneMasked: %v", l)
	}
	if l := e.Must(wsTok, 200, "GET", "/api/v1/repairs/customers?q=زبون", nil)["list"].([]any); len(l) != 0 {
		t.Errorf("TestRule_1_ActiveCustomersOnly: %v", l)
	}

	if l := e.Must(wsTok, 200, "GET", "/api/v1/repairs/customers?q=0", nil)["list"].([]any); len(l) != 0 {
		t.Error("TestRule_1_LookupMinLen")
	}
	// ── ١ التسجيل ──
	body := func(m map[string]any) map[string]any {
		b := map[string]any{"customerId": cust, "device": "كاميرا هيك فيجن", "problem": "ما تطلع صورة بالليل"}
		for k, v := range m {
			b[k] = v
		}
		return b
	}
	e.Expect(wsTok, 400, "POST", "/api/v1/repairs", body(map[string]any{"customerId": gone}), "TestRule_1_ActiveCustomer")
	e.Expect(wsTok, 400, "POST", "/api/v1/repairs", body(map[string]any{"problem": ""}), "TestRule_1_ProblemRequired")
	e.Expect(wsTok, 400, "POST", "/api/v1/repairs", body(map[string]any{"appointment": apptest.Day(-1)}), "TestRule_1_AppointmentPast")
	r1 := e.Must(wsTok, 201, "POST", "/api/v1/repairs", body(map[string]any{"appointment": apptest.Day(0), "serial": "SN-77"}))
	if c := r1["code"].(string); len(c) != 8 || c[:3] != "RP-" {
		t.Errorf("TestRule_1_Code: %v", c)
	}
	id := r1["id"].(string)
	id2 := e.Must(wsTok, 201, "POST", "/api/v1/repairs", body(map[string]any{"device": "جهاز بصمة زكتو"}))["id"].(string)

	// ── ٢ الخطوات بالترتيب ──
	step := func(tid string, code int, s, note, label string) {
		e.Expect(wsTok, code, "POST", "/api/v1/repairs/"+tid+"/step", map[string]any{"step": s, "note": note}, label)
	}
	step(id, 400, "deliver", "بدلنا الكارت", "TestRule_2_DeliverNeedsReceive")
	step(id, 200, "receive", "", "")
	step(id, 400, "receive", "", "TestRule_2_ReceiveOnce")
	step(id, 400, "deliver", "", "TestRule_2_2_WorkDoneRequired")
	step(id2, 400, "cancel", "لا", "TestRule_2_4_CancelReason")
	id3 := e.Must(wsTok, 201, "POST", "/api/v1/repairs", body(map[string]any{"device": "إنذار سرقة"}))["id"].(string)
	step(id3, 200, "receive", "", "")
	step(id3, 400, "cancel", "الزبون ما يريده", "TestRule_2_4_ReceivedCantCancel")
	step(id3, 200, "deliver", "رجع بلا تصليح — القطعة ما متوفرة", "")
	step(id2, 200, "cancel", "الزبون ما جاب الجهاز", "")
	step(id2, 400, "receive", "", "TestRule_2_4_CancelledFinal")

	// ── ٢.٣ المتأخر: بالورشة أكثر من أسبوع ──
	id4 := e.Must(wsTok, 201, "POST", "/api/v1/repairs", body(map[string]any{"device": "مسجّل كاميرات", "appointment": apptest.Day(2)}))["id"].(string)
	svc.Now = func() time.Time { return now.AddDate(0, 0, 8) }
	var late bool
	for _, x := range e.Must(wsTok, 200, "GET", "/api/v1/repairs", nil)["list"].([]any) {
		if m := x.(map[string]any); m["id"] == id {
			late = m["late"].(bool)
		}
	}
	if !late {
		t.Error("TestRule_2_3_Late")
	}
	for _, x := range e.Must(wsTok, 200, "GET", "/api/v1/repairs", nil)["list"].([]any) {
		if m := x.(map[string]any); m["id"] == id4 && m["missed"] != true {
			t.Error("TestRule_2_3_MissedAppointment")
		}
	}
	step(id, 200, "deliver", "بدّلنا كارت الأشعة تحت الحمراء", "")
	step(id, 400, "cancel", "غيرنا رأينا بعدين", "TestRule_2_Final")
	if l := e.Must(wsTok, 200, "GET", "/api/v1/repairs?q=SN-77", nil)["list"].([]any); len(l) != 1 || l[0].(map[string]any)["workDone"] == nil {
		t.Errorf("TestRule_2_Search: %v", l)
	}

	code1 := r1["code"].(string)
	svc.Now = func() time.Time { return now.AddDate(0, 0, 90) }
	if l := e.Must(wsTok, 200, "GET", "/api/v1/repairs?q="+code1, nil)["list"].([]any); len(l) != 1 {
		t.Errorf("TestRule_2_OldByCode: %v", l)
	}

	// ── السجل ──
	if _, err := e.DB.Exec(`DELETE FROM repair_tickets WHERE id = $1`, id); err == nil {
		t.Error("TestRule_NoDelete")
	}
	if _, err := e.DB.Exec(`UPDATE repair_tickets SET work_done = 'تعديل' WHERE id = $1`, id); err == nil {
		t.Error("TestRule_ClosedFrozen")
	}
}

// مراجعة الهجوم C21: تذكرة جديدة بلا موعد (اختياري ١.١) چانت توگع القائمة كلها 500.
func TestFix_C21_NoAppointmentList(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) { repairs.Mount(rt, repairs.New(e.DB)) })
	O := e.Owner
	var cust string
	e.DB.QueryRow(`INSERT INTO customers (kind, name, phone) VALUES ('person', 'علي حسن كاظم جواد', '07701234567') RETURNING id`).Scan(&cust)
	e.Must(O, 201, "POST", "/api/v1/repairs", map[string]any{"customerId": cust, "device": "كاميرا هيك فيجن", "problem": "ما تطلع صورة بالليل"})
	if l := e.Must(O, 200, "GET", "/api/v1/repairs", nil)["list"].([]any); len(l) != 1 || l[0].(map[string]any)["missed"] != false {
		t.Errorf("بلا موعد تنعرض ومو فايتة: %v", l)
	}
	// مراجعة الهجوم L28: % و _ بالبحث حرفية
	if l := e.Must(O, 200, "GET", "/api/v1/repairs?q=%25", nil)["list"].([]any); len(l) != 0 {
		t.Errorf("TestFix_L28_RepairsSearch: %d", len(l))
	}
	if l := e.Must(O, 200, "GET", "/api/v1/repairs/customers?q=%25%25%25", nil)["list"].([]any); len(l) != 0 {
		t.Errorf("TestFix_L28_RepairsLookup: %d", len(l))
	}
}
