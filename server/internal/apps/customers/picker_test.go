package customers_test

import (
	"net/url"
	"strings"
	"testing"

	"alamani/internal/apps/bookings"
	"alamani/internal/apps/customers"
	"alamani/internal/apps/projects"
	"alamani/internal/apps/quotations"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// مراجعة الهجوم C9/C17: فورم الإنشاء (حجز، عرض، مشروع) يختار الزبون بفعله هو — بلا customers.view —
// والبحث ضيق: آخر ٤ من الهاتف، الهاتف بالضبط بس، بلا الموقوف.
func TestFix_C9_C17_CreateFormsPickCustomerWithOwnAction(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		s := customers.New(e.DB, wf)
		customers.Mount(rt, s)
		customers.MountPicker(rt, s, "GET /api/v1/bookings/customers", bookings.ActManage)
		customers.MountPicker(rt, s, "GET /api/v1/quotations/customers", quotations.ActCreate)
		customers.MountPicker(rt, s, "GET /api/v1/projects/customers", projects.ActOwn)
	})
	O := e.Owner
	ahmed := e.Must(O, 201, "POST", "/api/v1/customers", map[string]any{"kind": "person", "name": "أحمد علي حسين كاظم", "phone": "07701234567"})["id"].(string)
	stopped := e.Must(O, 201, "POST", "/api/v1/customers", map[string]any{"kind": "person", "name": "أحمد جاسم محمد علي", "phone": "07809998877"})["id"].(string)
	e.Must(O, 200, "POST", "/api/v1/customers/"+stopped+"/active", map[string]any{"active": false, "reason": "مكرر قديم"})

	only := func(user, action string) string {
		t.Helper()
		id, tok := e.Staff(user, "موظف "+user)
		role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "r_" + user, "nameAr": "دور " + user, "actions": []string{action}})["id"].(string)
		e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": id, "roleId": role, "scope": "global", "startDate": apptest.Day(0), "reason": "اختبار"})
		return tok
	}
	for _, c := range []struct{ user, action, path string }{
		{"sales", "quotations.create", "/api/v1/quotations/customers"},
		{"pmone", "projects.own", "/api/v1/projects/customers"},
		{"coord", "bookings.manage", "/api/v1/bookings/customers"},
	} {
		tok := only(c.user, c.action)
		// القديم: الفورم چان ينادي /customers ويطلع 404 لهذا الحساب
		e.Expect(tok, 404, "GET", "/api/v1/customers?q="+url.QueryEscape("أحمد"), nil, c.action+" بلا customers.view")
		list := e.Must(tok, 200, "GET", c.path+"?q="+url.QueryEscape("أحمد"), nil)["list"].([]any)
		if len(list) != 1 || list[0].(map[string]any)["id"] != ahmed {
			t.Fatalf("TestFix_C9_C17 %s: الفورم يلگى الزبون الفعال بس: %v", c.action, list)
		}
		if ph := list[0].(map[string]any)["phone"].(string); ph != "…4567" || strings.Contains(ph, "0770") {
			t.Errorf("TestFix_C9_C17 %s: آخر ٤ بس: %q", c.action, ph)
		}
		// الهاتف بالضبط (بأي كتابة) يلگاه، وجزء منه لا
		if n := len(e.Must(tok, 200, "GET", c.path+"?q="+url.QueryEscape("+964 770 123 4567"), nil)["list"].([]any)); n != 1 {
			t.Errorf("TestFix_C9_C17 %s: الهاتف الكامل: %d", c.action, n)
		}
		if n := len(e.Must(tok, 200, "GET", c.path+"?q=0770123", nil)["list"].([]any)); n != 0 {
			t.Errorf("TestFix_C9_C17 %s: جزء من الهاتف ما يبني الرقم: %d", c.action, n)
		}
		if n := len(e.Must(tok, 200, "GET", c.path+"?q="+url.QueryEscape("%%"), nil)["list"].([]any)); n != 0 {
			t.Errorf("TestFix_C9_C17 %s: رموز LIKE حرفية: %d", c.action, n)
		}
	}
	// موظف بلا أي فعل من الثلاثة: كلها 404
	_, none := e.Staff("nobody", "بلا صلاحية")
	for _, p := range []string{"/api/v1/bookings/customers", "/api/v1/quotations/customers", "/api/v1/projects/customers"} {
		e.Expect(none, 404, "GET", p+"?q="+url.QueryEscape("أحمد"), nil, "TestFix_C9_C17 بلا فعل الصفحة")
	}
}
