package oldui_test

import (
	"encoding/base64"
	"testing"

	"alamani/internal/apps/files"
	"alamani/internal/apps/finance"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/oldui"
	"alamani/internal/apps/settings"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// مصاريفي من الشاشة القديمة: الإيصال والنوع إجباريين، والمصروف ينكتب بـv2، والمحاسب يرجّعه بسبب.
func TestOldUIExpenses(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		notifications.Mount(rt, notifications.NewService(e.DB))
		settings.Mount(rt, &settings.Service{DB: e.DB})
		finance.Mount(rt, finance.New(e.DB, wf, files.New(e.DB, t.TempDir())))
		oldui.Mount(rt, oldui.New(e.DB, e.Eng))
	})
	O := e.Owner
	fuel := e.Must(O, 201, "POST", "/api/v1/settings/manage/expense_types", map[string]any{"code": "fuel", "nameAr": "وقود"})["id"].(string)
	acc, accTok := e.Staff("acct", "محاسب")
	tech, techTok := e.Staff("tech", "فني")
	r := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "acct", "nameAr": "محاسب", "actions": []string{"finance.audit"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": acc, "roleId": r, "scope": "global", "startDate": apptest.Day(0), "reason": "اختبار"})

	if l := e.Must(techTok, 200, "GET", "/api/v1/old/expense-types", nil)["list"].([]any); len(l) != 1 {
		t.Fatalf("types: %v", l)
	}
	e.Expect(techTok, 400, "POST", "/api/v1/old/expenses", map[string]any{"amount": 5000, "description": "بنزين", "typeId": fuel}, "TestRule_OldUI_ExpenseNeedsReceipt")
	img := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, make([]byte, 100)...))
	e.Must(techTok, 201, "POST", "/api/v1/old/expenses", map[string]any{"employeeId": "x", "amount": 5000, "description": "بنزين", "typeId": fuel, "receiptImage": img})
	if l := e.Must(techTok, 200, "GET", "/api/v1/old/expenses?employeeId="+tech, nil)["list"].([]any); len(l) != 1 {
		t.Fatalf("mine: %v", l)
	}
	e.Expect(techTok, 404, "GET", "/api/v1/old/expenses?employeeId="+acc, nil, "TestRule_OldUI_ExpenseOthersHidden")
	l := e.Must(accTok, 200, "GET", "/api/v1/old/expenses", nil)["list"].([]any)
	if len(l) != 1 || l[0].(map[string]any)["status"] != "PENDING" || l[0].(map[string]any)["amount"].(float64) != 5000 {
		t.Fatalf("TestRule_OldUI_ExpenseInV2: %v", l)
	}
	e.Expect(techTok, 404, "PUT", "/api/v1/old/expenses/"+l[0].(map[string]any)["id"].(string)+"/status", map[string]any{"status": "APPROVED"}, "TestRule_OldUI_ExpenseCheckNeedsAudit")
	e.Must(accTok, 200, "PUT", "/api/v1/old/expenses/"+l[0].(map[string]any)["id"].(string)+"/status", map[string]any{"status": "REJECTED"})
	m := e.Must(techTok, 200, "GET", "/api/v1/old/expenses", nil)["list"].([]any)
	if len(m) != 1 || m[0].(map[string]any)["v2Status"] != "returned" || m[0].(map[string]any)["reason"] == nil {
		t.Errorf("TestRule_OldUI_ExpenseReturnedWithReason: %v", m)
	}
}
