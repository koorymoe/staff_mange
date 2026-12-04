package audit_test

import (
	"testing"
	"time"

	"alamani/internal/apps/audit"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// PLAN ٩أ شاشة التدقيق — وسطور الرواتب وأفعال المالك للمالك بس.
func TestAuditView(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) { audit.Mount(rt, e.DB) })
	O := e.Owner
	aud, audTok := e.Staff("auditor", "المدقق")
	_, xTok := e.Staff("plainx", "موظف")
	role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "aud", "nameAr": "التدقيق", "actions": []string{"audit.view"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": aud, "roleId": role, "scope": "global", "startDate": clock.Format(clock.Day(time.Now())), "reason": "اختبار"})
	ownerOnly := ""
	for _, d := range core.Catalog() {
		if d.OwnerOnly {
			ownerOnly = string(d.Code)
			break
		}
	}
	if ownerOnly == "" {
		t.Fatal("ماكو فعل للمالك بس بالكتالوج")
	}
	for _, r := range []struct{ action, ttype, outcome string }{
		{"payroll.manage", "payroll_salary", "ok"},
		{"payroll.advances", "account", "ok"}, // الفعل لحاله يكفي يخفيه
		{"remotehours.config", "remote_config", "ok"},
		{ownerOnly, "x", "ok"},
		{"customers.manage", "customer", "ok"},
		{"customers.view", "customer", "denied"},
	} {
		if _, err := e.DB.Exec(`INSERT INTO audit_log (actor_kind, actor_id, action, target_type, target_id, outcome, changes) VALUES ('staff', $1, $2, $3, 'T-1', $4, '{"name":{"old":"أ","new":"ب"}}')`, aud, r.action, r.ttype, r.outcome); err != nil {
			t.Fatal(err)
		}
	}
	has := func(tok, qs, action string) bool {
		for _, x := range e.Must(tok, 200, "GET", "/api/v1/audit"+qs, nil)["list"].([]any) {
			if x.(map[string]any)["action"] == action {
				return true
			}
		}
		return false
	}
	e.Expect(xTok, 404, "GET", "/api/v1/audit", nil, "TestAudit_NoAction404")
	if has(audTok, "", "payroll.manage") || has(audTok, "", "payroll.advances") || has(audTok, "", "remotehours.config") || has(audTok, "", ownerOnly) || !has(audTok, "", "customers.manage") {
		t.Error("TestAudit_PayrollAndOwnerOnlyHidden: المدقق يشوف الرواتب أو أفعال المالك")
	}
	if !has(O, "", "payroll.manage") || !has(O, "", ownerOnly) {
		t.Error("TestAudit_OwnerSeesAll")
	}
	if has(audTok, "?outcome=denied", "customers.manage") || !has(audTok, "?outcome=denied", "customers.view") {
		t.Error("TestAudit_FilterOutcome")
	}
	if !has(audTok, "?who=المدقق&action=customers.", "customers.manage") || has(audTok, "?who=أحد%20غيره", "customers.manage") {
		t.Error("TestAudit_FilterWhoAction")
	}
	if has(audTok, "?from="+apptest.Day(1), "customers.manage") || !has(audTok, "?from="+apptest.Day(0)+"&to="+apptest.Day(0)+"&target=T-1", "customers.manage") {
		t.Error("TestAudit_FilterDateTarget (بغداد)")
	}
	e.Expect(audTok, 400, "GET", "/api/v1/audit?outcome=maybe", nil, "نتيجة مو معروفة")
}
