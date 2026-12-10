package oldui_test

import (
	"testing"

	"alamani/internal/apps/oldui"
	"alamani/internal/apps/orgdesk"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// شاشة الهيكل القديمة: الإدارات والوحدات ومنو ماسك شنو — من الهيكل الفعال بـv2، والبلا org.view = 404.
func TestOldUIOrgChart(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		orgdesk.Mount(rt, orgdesk.New(e.DB, e.Eng))
		oldui.Mount(rt, oldui.New(e.DB, e.Eng))
	})
	O := e.Owner
	tech, tok := e.Staff("orgtech", "فني")
	u := e.Unit("field")
	pos := e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": u["field"], "kindCode": "technician", "code": "tech", "nameAr": "فني", "authorityRank": 10, "allowsMultiple": true})["id"].(string)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": tech, "positionId": pos, "startDate": apptest.Day(0)})

	e.Expect(tok, 404, "GET", "/api/v1/old/org/chart", nil, "TestRule_OldUI_OrgChartNeedsView")
	ch := e.Must(O, 200, "GET", "/api/v1/old/org/chart", nil)["list"].([]any)
	found := false
	for _, d := range ch {
		dm := d.(map[string]any)
		people := dm["people"].([]any)
		for _, un := range dm["units"].([]any) {
			people = append(people, un.(map[string]any)["people"].([]any)...)
		}
		for _, p := range people {
			pm := p.(map[string]any)
			if pm["employeeId"] == tech {
				found = pm["position"] == "MEMBER" && pm["allowanceIQD"] == nil
			}
		}
	}
	if !found {
		t.Errorf("TestRule_OldUI_OrgChartFromV2: %v", ch)
	}

	// مكتب الإدارة: نفس معرّف القديم (رمز الوحدة)، والمشكلة تنكتب بـv2
	e.Expect(tok, 404, "GET", "/api/v1/old/org/desk/field", nil, "TestRule_OldUI_OrgDeskNeedsV2")
	e.Must(O, 200, "POST", "/api/v1/old/org/issues", map[string]any{"divisionId": "field", "title": "تأخير المواد (تجربة)", "problem": "المواد توصل متأخرة يومين", "impact": "الحجوزات تتأجل",
		"scope": "SPECIFIC", "severity": "HIGH", "principle": nil, "solutionPlan": ""})
	d := e.Must(O, 200, "GET", "/api/v1/old/org/desk/field?period="+apptest.Day(0)[:7], nil)
	if d["division"].(map[string]any)["id"] != "field" || len(d["issues"].([]any)) != 1 || d["issues"].([]any)[0].(map[string]any)["severity"] != "HIGH" {
		t.Errorf("TestRule_OldUI_OrgDeskFromV2: %v", d)
	}
}
