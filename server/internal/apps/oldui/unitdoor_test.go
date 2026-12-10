package oldui_test

import (
	"testing"

	"alamani/internal/apps/oldui"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// باب قائمة الوحدة (مثل القديم): عضو «إدارة المشاريع» يشوف قائمة وحدته بس، ومو قائمة غيره.
func TestOldUIUnitDoor(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) { oldui.Mount(rt, oldui.New(e.DB, e.Eng)) })
	O := e.Owner
	pm, tok := e.Staff("pmuser", "مهندس مشاريع")
	_, otherTok := e.Staff("nounit", "بلا وحدة")
	u := e.Unit("eng_projects")
	pos := e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": u["eng_projects"], "kindCode": "employee", "code": "pm", "nameAr": "مهندس", "authorityRank": 10, "allowsMultiple": true})["id"].(string)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": pm, "positionId": pos, "startDate": apptest.Day(0)})

	names := func(tok, id string) map[string]bool {
		out := map[string]bool{}
		for _, p := range e.Must(tok, 200, "GET", "/api/v1/old/permissions/employee/"+id, nil)["list"].([]any) {
			out[p.(map[string]any)["name"].(string)] = true
		}
		return out
	}
	if n := names(tok, pm); !n["unit_projects"] || n["unit_finance"] {
		t.Errorf("TestRule_OldUI_UnitDoorFromPosition: %v", n)
	}
	me := e.Must(otherTok, 200, "GET", "/api/v1/old/auth/me", nil)["id"].(string)
	if n := names(otherTok, me); n["unit_projects"] {
		t.Errorf("TestRule_OldUI_UnitDoorOnlyMembers: %v", n)
	}
}
