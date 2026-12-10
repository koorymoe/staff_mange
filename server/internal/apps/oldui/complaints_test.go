package oldui_test

import (
	"testing"

	"alamani/internal/apps/customers"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/oldui"
	"alamani/internal/apps/quality"
	"alamani/internal/apps/settings"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// الشكاوى من الشاشة القديمة: التسجيل لأي موظف، والمعالجة بخطوات v2 (المكلّف بس).
func TestOldUIComplaints(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		notifications.Mount(rt, notifications.NewService(e.DB))
		settings.Mount(rt, &settings.Service{DB: e.DB})
		qs := quality.New(e.DB)
		cs := customers.New(e.DB, wf)
		cs.Open = qs
		customers.Mount(rt, cs)
		quality.Mount(rt, qs)
		oldui.Mount(rt, oldui.New(e.DB, e.Eng))
	})
	O := e.Owner
	u := e.Unit("quality")
	qPos := e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": u["quality"], "kindCode": "employee", "code": "q_member", "nameAr": "عضو الجودة", "authorityRank": 10, "allowsMultiple": true})["id"].(string)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "q_team", "nameAr": "فريق الجودة", "actions": []string{"quality.view", "quality.handle"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": qPos, "roleId": role, "scope": "unit"})
	sara, saraTok := e.Staff("sara", "سارة")
	e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": sara, "positionId": qPos, "startDate": apptest.Day(0)})
	_, omarTok := e.Staff("omar", "عمر")
	e.Must(O, 200, "PUT", "/api/v1/quality/settings", map[string]any{"unitId": u["quality"], "contactHours": 2, "resolveDays": 3, "vipHours": 24, "followupHours": 24})
	cust := e.Must(O, 201, "POST", "/api/v1/customers", map[string]any{"kind": "person", "name": "أحمد علي حسين كاظم", "phone": "07701111111"})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/settings/manage/complaint_types", map[string]any{"code": "late", "nameAr": "تأخير بالتنفيذ"})

	// أي موظف يسجّل — والنوع القديم يروح لنوع v2 بنفس الاسم
	c := e.Must(omarTok, 201, "POST", "/api/v1/old/complaints", map[string]any{"customerId": cust, "type": "DELAY", "description": "الكادر تأخر ساعتين (تجربة)", "createdByEmployeeId": "x"})
	mine := e.Must(omarTok, 200, "GET", "/api/v1/old/complaints", nil)["list"].([]any)
	if len(mine) != 1 || mine[0].(map[string]any)["type"] != "DELAY" || mine[0].(map[string]any)["status"] != "NEW" {
		t.Fatalf("TestRule_OldUI_ComplaintReported: %v", mine)
	}
	e.Expect(omarTok, 404, "PUT", "/api/v1/old/complaints/"+c["id"].(string)+"/resolve", map[string]any{"resolution": "x"}, "TestRule_OldUI_HandleNeedsQuality")
	all := e.Must(saraTok, 200, "GET", "/api/v1/old/complaints?open=1", nil)["list"].([]any)
	if len(all) != 1 || all[0].(map[string]any)["assignedToEmployeeId"] != sara {
		t.Fatalf("الجودة تشوف الكل والمكلّفة سارة: %v", all)
	}
	id := c["id"].(string)
	if r := e.Must(saraTok, 200, "PUT", "/api/v1/old/complaints/"+id+"/contact", map[string]any{"contacted": true, "rating": 4}); r["status"] != "IN_PROGRESS" || r["contactedAt"] == nil {
		t.Errorf("TestRule_OldUI_ContactStep: %v", r)
	}
	if r := e.Must(saraTok, 200, "PUT", "/api/v1/old/complaints/"+id+"/resolve", map[string]any{"resolution": "رجعنا ركبنا الكاميرا (تجربة)"}); r["status"] != "RESOLVED" {
		t.Errorf("resolve: %v", r)
	}
	if r := e.Must(saraTok, 200, "PUT", "/api/v1/old/complaints/"+id, map[string]any{"status": "CLOSED"}); r["status"] != "CLOSED" {
		t.Errorf("close: %v", r)
	}
	if ev := e.Must(saraTok, 200, "GET", "/api/v1/old/complaints/"+id+"/events", nil)["list"].([]any); len(ev) < 3 {
		t.Errorf("events: %v", ev)
	}
}
