package authz_test

import (
	"net/http"
	"testing"

	"alamani/internal/apptest"
	"alamani/internal/core"
)

// فعل «بمنحة مباشرة بس» (مثل ساعات البيت — دازاي 11-01): دور المنصب ما يفتحه، والمنحة المباشرة تفتحه.
var actDirect = core.Define(core.ActionDef{Code: "authztest.direct_only", LabelAr: "فعل تجربة بمنحة مباشرة بس",
	Unscoped: "تجربة", DirectOnly: "تجربة: ما ينعطى بالمنصب"})

func TestDirectOnlyIgnoresPositionRoles(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		rt.Handle("GET /api/v1/authztest/direct", actDirect, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	})
	O := e.Owner
	u := e.Unit("cam")
	p := e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": u["cam"], "kindCode": "technician", "code": "tech", "nameAr": "فني", "authorityRank": 10})["id"].(string)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "home", "nameAr": "من البيت", "actions": []string{"authztest.direct_only"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": p, "roleId": role, "scope": "self"})
	omar, tok := e.Staff("omar", "عمر")
	e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": omar, "positionId": p, "startDate": apptest.Day(0)})
	e.Expect(tok, 404, "GET", "/api/v1/authztest/direct", nil, "من دور المنصب — لازم ما يفتح")
	e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": omar, "roleId": role, "scope": "self", "startDate": apptest.Day(0), "reason": "يشتغل من البيت"})
	e.Expect(tok, 200, "GET", "/api/v1/authztest/direct", nil, "بمنحة مباشرة — يفتح")
}
