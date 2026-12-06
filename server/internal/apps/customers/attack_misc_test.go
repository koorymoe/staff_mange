package customers_test

import (
	"testing"

	"alamani/internal/apps/customers"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// مراجعة الهجوم L4/L27 + L28: الاسم ينخزن بلا حروف اتجاه/مخفية، والبحث بـ% حرفي (مو «كل الزبائن»).
func TestFix_L4_L28_CustomerNameAndSearch(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) { customers.Mount(rt, customers.New(e.DB, workflow.New(e.DB))) })
	O := e.Owner
	id := e.Must(O, 201, "POST", "/api/v1/customers", map[string]any{"kind": "person", "name": "علي‮ محمد​ حسن⁦ كريم", "phone": "07701234567"})["id"].(string)
	var name string
	e.DB.QueryRow(`SELECT name FROM customers WHERE id = $1`, id).Scan(&name)
	if name != "علي محمد حسن كريم" {
		t.Errorf("TestFix_L4_L27_Stored: %q", name)
	}
	if l := e.Must(O, 200, "GET", "/api/v1/customers?q=%25%25", nil)["list"].([]any); len(l) != 0 {
		t.Errorf("TestFix_L28_CustomerSearch: %d", len(l))
	}
	if l := e.Must(O, 200, "GET", "/api/v1/customers?q=محمد", nil)["list"].([]any); len(l) != 1 {
		t.Errorf("البحث العادي: %d", len(l))
	}
}
