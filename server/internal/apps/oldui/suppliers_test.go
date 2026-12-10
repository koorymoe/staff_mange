package oldui_test

import (
	"testing"

	"alamani/internal/apps/notifications"
	"alamani/internal/apps/oldui"
	"alamani/internal/apps/purchasing"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// الموردين من الشاشة القديمة: كل نوع بصلاحيته بـv2، والحذف إيقاف بسبب، والبلا صلاحية 404.
func TestOldUISuppliers(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		notifications.Mount(rt, notifications.NewService(e.DB))
		purchasing.Mount(rt, purchasing.New(e.DB, wf))
		oldui.Mount(rt, oldui.New(e.DB, e.Eng))
	})
	O := e.Owner
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	grant := func(acc, r string) {
		e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": acc, "roleId": r, "scope": "global", "startDate": apptest.Day(0), "reason": "اختبار"})
	}
	mgr, mgrTok := e.Staff("supmgr", "مدير موردين")
	_, nobodyTok := e.Staff("nobody", "بلا صلاحية")
	grant(mgr, role("sup_co", "purchasing.suppliers_company"))
	u := e.Unit("supply")
	pos := e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": u["supply"], "kindCode": "technician", "code": "buyer", "nameAr": "مشتريات", "authorityRank": 10, "allowsMultiple": true})["id"].(string)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": mgr, "positionId": pos, "startDate": apptest.Day(0)})

	for _, p := range []string{"/api/v1/old/suppliers", "/api/v1/old/suppliers/specialties", "/api/v1/old/suppliers/scores", "/api/v1/old/supplier-relations", "/api/v1/old/tech-suppliers"} {
		e.Expect(nobodyTok, 404, "GET", p, nil, "TestRule_OldUI_SuppliersNeedV2")
	}
	e.Expect(nobodyTok, 404, "POST", "/api/v1/old/suppliers/x/rate", map[string]any{"value": 5}, "TestRule_OldUI_SuppliersNeedV2")
	if c := e.Must(nobodyTok, 200, "GET", "/api/v1/old/tech-suppliers/can", nil); c["can"] != false {
		t.Fatalf("can: %v", c)
	}

	id := e.Must(mgrTok, 201, "POST", "/api/v1/old/suppliers", map[string]any{"companyName": "مخزن الرافدين (تجربة)", "ownerName": "أبو علي", "phone": "07700000000",
		"isCompetitor": false, "traderTypes": []string{"تاجر"}, "specialtyIds": []string{}, "locationUrl": "https://maps.example/x"})["id"].(string)
	l := e.Must(mgrTok, 200, "GET", "/api/v1/old/suppliers", nil)["list"].([]any)
	if len(l) != 1 || l[0].(map[string]any)["companyName"] != "مخزن الرافدين (تجربة)" || l[0].(map[string]any)["ownerName"] != "أبو علي" {
		t.Fatalf("suppliers: %v", l)
	}
	rel := e.Must(mgrTok, 200, "GET", "/api/v1/old/supplier-relations", nil)["rows"].([]any)
	if len(rel) != 1 || rel[0].(map[string]any)["kind"] != "PROC" {
		t.Fatalf("relations: %v", rel)
	}
	e.Must(mgrTok, 200, "POST", "/api/v1/old/supplier-relations/PROC/"+id+"/contact", map[string]any{"type": "CALL", "note": "سألنا عن الأسعار"})
	if tl := e.Must(mgrTok, 200, "GET", "/api/v1/old/supplier-relations/PROC/"+id+"/timeline", nil)["list"].([]any); len(tl) != 1 || tl[0].(map[string]any)["text"] != "اتصال: سألنا عن الأسعار" {
		t.Fatalf("timeline: %v", tl)
	}
	e.DB.Exec(`UPDATE suppliers SET status = 'active' WHERE id = $1`, id) // كأن الموافقة مشت (مسار الموافقة متفحص بتطبيقه)
	e.Must(mgrTok, 200, "DELETE", "/api/v1/old/suppliers/"+id, nil)
	var st, reason string
	e.DB.QueryRow(`SELECT status, reason FROM suppliers WHERE id = $1`, id).Scan(&st, &reason)
	if st != "stopped" || reason == "" {
		t.Errorf("TestRule_OldUI_SupplierDeleteIsStop: %s %q", st, reason)
	}
	// موردين التقنيين يحتاجون صلاحيتهم
	e.Expect(mgrTok, 404, "GET", "/api/v1/old/tech-suppliers", nil, "TestRule_OldUI_SuppliersNeedV2")
}
