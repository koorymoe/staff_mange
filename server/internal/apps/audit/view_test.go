package audit_test

import (
	"net/url"
	"strings"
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

// TestFix_Prof_AuditReadable (قبول professional — مثل audit-labels بالجامعة): السجل يُقرا بالعربي —
// السبب (no_grant، owner_only، bad_password…)، نوع السجل، والتعديلات حقل حقل؛ وفلتر «الفعل» يقبل كلمة عربية من اسم الفعل.
func TestFix_Prof_AuditReadable(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) { audit.Mount(rt, e.DB) })
	O := e.Owner
	acc, _ := e.Staff("readable", "موظف السجل")
	for _, r := range []struct{ action, ttype, outcome, reason, changes string }{
		{"customers.view", "customer", "denied", "no_grant", `{}`},
		{"customers.manage", "customer", "denied", "owner_only", `{}`},
		{"accounts.login", "account", "denied", "bad_password", `{}`},
		{"customers.manage", "account", "ok", "تجربة", `{"displayName":{"old":"أ","new":"ب"},"active":false,"unitId":"78af82c8-2dca-4dfe-9c19-65bd0442a721","zz_new_key":["x","y"],"totals":{"error":2,"warning":1,"rejectedArchived":1}}`},
	} {
		if _, err := e.DB.Exec(`INSERT INTO audit_log (actor_kind, actor_id, action, target_type, target_id, outcome, reason, changes) VALUES ('staff', $1, $2, $3, 'd8dff418-01e3-4ed7-a3b0-15fb25db535e', $4, $5, $6)`, acc, r.action, r.ttype, r.outcome, r.reason, r.changes); err != nil {
			t.Fatal(err)
		}
	}
	rows := map[string]map[string]any{}
	for _, x := range e.Must(O, 200, "GET", "/api/v1/audit?who="+url.QueryEscape("موظف السجل"), nil)["list"].([]any) {
		m := x.(map[string]any)
		key := ""
		if m["reason"] != nil {
			key = m["reason"].(string)
		}
		rows[key] = m
	}
	for code, want := range map[string]string{"no_grant": "ما عنده صلاحية", "owner_only": "للمالك بس", "bad_password": "كلمة سر غلط", "تجربة": "تجربة"} {
		r := rows[code]
		if r == nil || !strings.Contains(r["reasonAr"].(string), want) {
			t.Errorf("السبب %s ← %v (ينتظر «%s»)", code, r["reasonAr"], want)
		}
	}
	ok := rows["تجربة"]
	if ok == nil || ok["targetAr"] != "حساب" || ok["targetShort"] != "#d8dff418" {
		t.Errorf("نوع السجل بالعربي ورقم قصير: %v / %v", ok["targetAr"], ok["targetShort"])
	}
	got := map[string]string{}
	for _, c := range ok["changesAr"].([]any) {
		c := c.(map[string]any)
		got[c["field"].(string)] = c["value"].(string)
	}
	if got["الاسم الظاهر"] != "من «أ» إلى «ب»" || got["فعّال"] != "لا" || got["الوحدة"] != "#78af82c8" || got["حقل آخر (zz new key)"] != "من «x» إلى «y»" ||
		got["المجاميع"] != "أخطاء: 2، مرفوض ومحفوظ بالأرشيف: 1، تنبيهات: 1" {
		t.Errorf("التعديلات حقل حقل بالعربي: %v", got)
	}
	d, known := core.Lookup("accounts.login")
	if !known {
		t.Fatal("accounts.login مو بالكتالوج")
	}
	word := strings.Fields(d.LabelAr)[0]
	found := false
	for _, x := range e.Must(O, 200, "GET", "/api/v1/audit?action="+url.QueryEscape(word), nil)["list"].([]any) {
		if x.(map[string]any)["action"] == "accounts.login" {
			found = true
		}
	}
	if !found {
		t.Errorf("فلتر الفعل بكلمة عربية «%s» ما لگى accounts.login", word)
	}
}
