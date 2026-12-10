package oldui_test

import (
	"testing"

	_ "alamani/internal/apps/bookings" // فعل bookings.view
	_ "alamani/internal/apps/devplans" // جداول «بنودي»
	"alamani/internal/apps/evaluation"
	_ "alamani/internal/apps/legacy" // جدول legacy_map (الدور القديم)
	"alamani/internal/apps/oldui"
	_ "alamani/internal/apps/regulations" // orgdesk يحتاج جدول البنود
	"alamani/internal/apptest"
	"alamani/internal/core"
)

func TestOldUI(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		evaluation.Mount(rt, evaluation.New(e.DB, e.Eng))
		oldui.Mount(rt, oldui.New(e.DB, e.Eng))
	})
	O := e.Owner
	me := e.Must(O, 200, "GET", "/api/v1/old/auth/me", nil)
	if me["role"] != "ADMIN" || me["actualRole"] != "OWNER" || me["v2Owner"] != true {
		t.Errorf("TestRule_OldUI_OwnerIsAdmin (المالك بالواجهة القديمة ADMIN وactualRole OWNER): %v", me)
	}

	sid, stok := e.Staff("olduistaff", "موظف تجربة")
	me = e.Must(stok, 200, "GET", "/api/v1/old/auth/me", nil)
	if me["role"] != "SALES" || me["actualRole"] != "SALES" || me["v2Owner"] != false {
		t.Errorf("TestRule_OldUI_NoRoleIsOffice (بلا دور قديم ولا منصب = دور مكتبي عادي): %v", me)
	}
	// ملفي: بلا خصومات أبداً (ماكو غرامات)، وorg/me بلا كرسي = فاضي
	pr := e.Must(stok, 200, "GET", "/api/v1/old/me/profile", nil)
	if pr["info"].(map[string]any)["username"] != "olduistaff" || len(pr["deductions"].([]any)) != 0 {
		t.Errorf("TestRule_OldUI_ProfileNoFines: %v", pr)
	}
	if l := e.Must(stok, 200, "GET", "/api/v1/old/org/me", nil)["list"].([]any); len(l) != 0 {
		t.Errorf("org/me: %v", l)
	}
	if l := e.Must(stok, 200, "GET", "/api/v1/old/org/my-items", nil)["list"].([]any); len(l) != 0 {
		t.Errorf("my-items: %v", l)
	}
	// تقرير الإنجاز: الإنجاز القديم = تقرير اليوم بـv2 (واحد باليوم)
	if g := e.Must(stok, 200, "GET", "/api/v1/old/me/work-gate", nil); g["todayDone"] != false || g["missingDay"] != nil {
		t.Errorf("TestRule_OldUI_GateNoLock: %v", g)
	}
	e.Must(stok, 201, "POST", "/api/v1/old/achievements", map[string]any{"bookingId": "BK-1", "reportText": "رتبت مخزن الكاميرات (تجربة)"})
	if g := e.Must(stok, 200, "GET", "/api/v1/old/me/work-gate", nil); g["todayDone"] != true {
		t.Errorf("TestRule_OldUI_ReportFromV2: %v", g)
	}
	if d := e.Must(stok, 200, "GET", "/api/v1/old/me/daily-reports", nil)["list"].([]any); len(d) != 1 || d[0].(map[string]any)["body"] != "[BK-1] رتبت مخزن الكاميرات (تجربة)" {
		t.Errorf("daily-reports: %v", d)
	}
	c, _ := e.Call(stok, "POST", "/api/v1/old/achievements", map[string]any{"reportText": "شغلة ثانية (تجربة)"})
	if c < 400 || c >= 500 {
		t.Errorf("TestRule_OldUI_OneReportPerDay (تقرير ثاني بنفس اليوم يرجع رفض واضح، مو 500): %d", c)
	}
	if rd := e.Must(stok, 200, "GET", "/api/v1/old/me/rating-duty", nil); len(rd["items"].([]any)) != 0 {
		t.Errorf("rating-duty: %v", rd)
	}
	// دليل الموظفين: الاسم للكل، والهاتف لا (موظف عادي)
	ppl := e.Must(stok, 200, "GET", "/api/v1/old/employees", nil)["list"].([]any)
	if len(ppl) == 0 {
		t.Fatalf("employees: %v", ppl)
	}
	for _, p := range ppl {
		if m := p.(map[string]any); m["id"] != sid && (m["phone"] != nil || m["salary"] != nil || m["username"] != nil) {
			t.Errorf("TestRule_OldUI_PeopleNoPrivate (الموظف العادي ما يشوف هاتف/راتب غيره): %v", m)
		}
	}
	// صلاحيات غيره = 404
	e.Expect(stok, 404, "GET", "/api/v1/old/permissions/employee/"+e.OwnerActor().ID, nil, "TestRule_OldUI_PermsSelfOnly")

	role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "oldui_bk", "nameAr": "دور عرض الحجوزات", "actions": []string{"bookings.view"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": sid, "roleId": role, "scope": "global", "startDate": apptest.Day(0), "reason": "اختبار الترجمة"})
	got, _ := e.Must(stok, 200, "GET", "/api/v1/old/permissions/employee/"+sid, nil)["list"].([]any)
	names := map[string]bool{}
	for _, p := range got {
		names[p.(map[string]any)["name"].(string)] = true
	}
	if !names["view_bookings"] || names["staff_management"] || names["unit_finance"] || names["expenses"] {
		t.Errorf("TestRule_OldUI_PermsFromV2 (bookings.view ← view_bookings بس، ولا شي ثاني): %v", names)
	}
}

func TestRoleFor(t *testing.T) {
	if r := oldui.RoleFor("ADMIN", map[string]bool{}, false); r != "SALES" {
		t.Errorf("TestRule_OldUI_AdminNeedsV2 (مدير النظام بالقديم بلا authz.manage بـv2 ما ياخذ ADMIN): %s", r)
	}
	if r := oldui.RoleFor("ADMIN", map[string]bool{"authz.manage": true}, false); r != "ADMIN" {
		t.Errorf("ADMIN ويا authz.manage: %s", r)
	}
	if r := oldui.RoleFor("TECHNICIAN", map[string]bool{}, false); r != "TECHNICIAN" {
		t.Errorf("TestRule_OldUI_RoleKept (الفني يبقى فني — نفس قائمته): %s", r)
	}
}
