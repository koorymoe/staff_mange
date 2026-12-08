package itassets_test

import (
	"strings"
	"testing"
	"time"

	"alamani/internal/apps/itassets"
	"alamani/internal/apps/notifications"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// rules/IT-ASSETS.md — جرد أجهزة تقنية المعلومات.
func TestITAssets(t *testing.T) {
	now := time.Now()
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		notifications.Mount(rt, notifications.NewService(e.DB))
		svc := itassets.New(e.DB)
		svc.Now = func() time.Time { return now }
		itassets.Mount(rt, svc)
	})
	O := e.Owner
	ali, aliTok := e.Staff("ali1", "علي")
	sara, saraTok := e.Staff("sara1", "سارة")
	it, itTok := e.Staff("it1", "تقنية المعلومات")
	role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "it", "nameAr": "IT", "actions": []string{"itassets.manage"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": it, "roleId": role, "scope": "global", "startDate": clock.Format(clock.Day(now)), "reason": "اختبار"})
	logs := func(id string) []any { return e.Must(itTok, 200, "GET", "/api/v1/it/assets/"+id, nil)["logs"].([]any) }

	// ── ١ الجرد ──
	e.Expect(aliTok, 404, "GET", "/api/v1/it/assets", nil, "الموظف ما يشوف الجرد")
	e.Expect(itTok, 400, "POST", "/api/v1/it/assets", map[string]any{"name": "حاسبة", "kind": "toaster"}, "TestRule_1_1_Kind")
	e.Expect(itTok, 400, "POST", "/api/v1/it/assets", map[string]any{"name": "حاسبة", "kind": "computer", "ip": "999.1"}, "TestRule_1_1_IP")
	e.Expect(itTok, 400, "POST", "/api/v1/it/assets", map[string]any{"name": "حاسبة", "kind": "computer", "ip": "300.999.1.1"}, "TestFix_Accept_IPRange (كل جزء 0–255)")
	e.Expect(itTok, 400, "POST", "/api/v1/it/assets", map[string]any{"name": "حاسبة", "kind": "computer", "purchaseDate": "2026-05-01", "warrantyUntil": "2026-01-01"}, "TestRule_1_1_WarrantyAfterPurchase")
	e.Expect(itTok, 400, "POST", "/api/v1/it/assets", map[string]any{"name": "حاسبة", "kind": "computer", "serial": "X"}, "TestRule_1_1_SerialLen")
	pc := e.Must(itTok, 201, "POST", "/api/v1/it/assets", map[string]any{"name": "حاسبة الاستقبال", "kind": "computer", "serial": "SN-1", "holderId": ali, "warrantyUntil": clock.Format(clock.Day(now).AddDate(0, 0, 10))})["id"].(string)
	e.Expect(itTok, 400, "POST", "/api/v1/it/assets", map[string]any{"name": "حاسبة ثانية", "kind": "computer", "serial": "SN-1"}, "TestRule_1_1_SerialUnique")
	pr := e.Must(itTok, 201, "POST", "/api/v1/it/assets", map[string]any{"name": "طابعة المحاسبة", "kind": "printer"})["id"].(string)
	got := e.Must(itTok, 200, "GET", "/api/v1/it/assets/"+pc, nil)
	if !strings.HasPrefix(got["code"].(string), "IT-") || len(got["alerts"].([]any)) != 1 { // الضمان يخلص خلال شهر
		t.Errorf("TestRule_3_WarrantyAlert: %v %v", got["code"], got["alerts"])
	}
	if a := e.Must(itTok, 200, "GET", "/api/v1/it/assets/"+pr, nil)["alerts"].([]any); len(a) != 1 {
		t.Errorf("TestRule_3_NoHolderAlert: %v", a)
	}

	// ── ١.٢ النقل والحالة تنكتب بالسجل لحالها ──
	e.Must(itTok, 200, "PUT", "/api/v1/it/assets/"+pc, map[string]any{"name": "حاسبة الاستقبال", "kind": "computer", "serial": "SN-1", "holderId": sara, "status": "repair"})
	if l := logs(pc); len(l) != 2 {
		t.Errorf("TestRule_1_2_MoveAndStatusLogged: %v", l)
	}

	// ── ٢.٢ الموظف: أجهزته بس، ويبلّغ عن عطل ──
	if l := e.Must(saraTok, 200, "GET", "/api/v1/me/devices", nil)["list"].([]any); len(l) != 1 {
		t.Errorf("TestRule_2_2_MyDevices: %d", len(l))
	}
	if l := e.Must(aliTok, 200, "GET", "/api/v1/me/devices", nil)["list"].([]any); len(l) != 0 {
		t.Errorf("TestRule_2_2_MovedAway: %d", len(l))
	}
	e.Expect(aliTok, 404, "POST", "/api/v1/me/devices/"+pc+"/fault", map[string]any{"note": "ما يشتغل الصبح"}, "TestRule_2_2_OwnDeviceOnly")
	e.Must(saraTok, 200, "POST", "/api/v1/me/devices/"+pc+"/fault", map[string]any{"note": "ما يشتغل الصبح — شاشة سودة"})
	var n int
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND category = 'it'`, it).Scan(&n)
	if n != 1 {
		t.Errorf("TestRule_2_2_ITNotified: %d", n)
	}
	if a := e.Must(itTok, 200, "GET", "/api/v1/it/assets/"+pc, nil)["openFault"]; a != true {
		t.Error("TestRule_3_OpenFault")
	}

	// ── ٢ السجل والكلفة · ٣.١ التصليح المتكرر ──
	e.Expect(itTok, 400, "POST", "/api/v1/it/assets/"+pc+"/logs", map[string]any{"kind": "note", "note": "ملاحظة", "cost": 5000}, "TestRule_2_1_CostOnRepairs")
	for k := 0; k < 3; k++ {
		e.Must(itTok, 201, "POST", "/api/v1/it/assets/"+pc+"/logs", map[string]any{"kind": "repair", "note": "تبديل باور", "cost": 25000})
	}
	got = e.Must(itTok, 200, "GET", "/api/v1/it/assets/"+pc, nil)
	if got["openFault"] != false || got["repairs90"] != 3.0 || got["cost90"] != 75000.0 {
		t.Errorf("TestRule_3_1_RepeatRepairs: %v %v %v", got["openFault"], got["repairs90"], got["cost90"])
	}
	e.Must(itTok, 201, "POST", "/api/v1/it/assets/"+pc+"/logs", map[string]any{"kind": "note", "note": "ملاحظة داخلية لتقنية المعلومات"})
	mine := e.Must(saraTok, 200, "GET", "/api/v1/me/devices", nil)["list"].([]any)[0].(map[string]any)
	for _, l := range mine["logs"].([]any) {
		if k := l.(map[string]any)["kind"]; k == "note" || k == "move" || k == "status" {
			t.Errorf("TestRule_2_2_MineNoInternalLogs: %v", l)
		}
	}
	if mine["cost90"] != nil {
		t.Error("TestRule_2_2_NoCostToEmployee")
	}
	for _, l := range mine["logs"].([]any) {
		if l.(map[string]any)["cost"] != nil {
			t.Error("TestRule_2_2_NoCostToEmployee: بالسجل")
		}
	}

	// ── ١.٣ التقاعد بسبب ──
	e.Expect(itTok, 400, "POST", "/api/v1/it/assets/"+pc+"/retire", map[string]any{}, "TestRule_1_3_RetireReason")
	e.Must(itTok, 200, "POST", "/api/v1/it/assets/"+pc+"/retire", map[string]any{"reason": "انصلح 3 مرات — ينبدل"})
	e.Expect(itTok, 400, "PUT", "/api/v1/it/assets/"+pc, map[string]any{"name": "رجعت", "kind": "computer", "status": "active"}, "TestRule_1_3_RetiredFinal")
	e.Expect(itTok, 404, "POST", "/api/v1/it/assets/"+pc+"/logs", map[string]any{"kind": "note", "note": "بعد التقاعد"}, "TestRule_1_3_RetiredNoLogs")
	// ماسك ترك الشغل ما يمنع تعديل الجهاز
	e.Must(itTok, 200, "PUT", "/api/v1/it/assets/"+pr, map[string]any{"name": "طابعة المحاسبة", "kind": "printer", "holderId": ali, "status": "active"})
	e.DB.Exec(`UPDATE accounts SET active = false, deactivated_at = now(), deactivated_by = $1, deactivation_reason = 'ترك الشغل' WHERE id = $2`, it, ali)
	e.Must(itTok, 200, "PUT", "/api/v1/it/assets/"+pr, map[string]any{"name": "طابعة المحاسبة الملونة", "kind": "printer", "holderId": ali, "status": "active"})
	if l := e.Must(saraTok, 200, "GET", "/api/v1/me/devices", nil)["list"].([]any); len(l) != 0 {
		t.Error("TestRule_1_3_RetiredLeavesCustody")
	}
	if _, err := e.DB.Exec(`DELETE FROM it_assets`); err == nil {
		t.Error("ماكو حذف")
	}
}
