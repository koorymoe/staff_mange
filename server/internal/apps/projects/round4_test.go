package projects_test

import (
	"context"
	"testing"

	"alamani/internal/apps/files"
	"alamani/internal/apps/projects"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// TestFix_C3_R4_InboxNoticeOnlyToMembers (جولة ٤) تبليغ «انحوّل للمشاريع» رابطه صفحة المشاريع (projects.own) —
// فيوصل لعضو المشاريع بس، وماسك projects.all بلا projects.own ما يوصله رابط ميت.
func TestFix_C3_R4_InboxNoticeOnlyToMembers(t *testing.T) {
	var ps *projects.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		ps = projects.New(e.DB, workflow.New(e.DB), e.Eng, files.New(e.DB, t.TempDir()))
		projects.Mount(rt, ps)
	})
	O := e.Owner
	u := e.Unit("eng_projects", "ops")
	pos := func(unit, code string) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": "employee", "code": code, "nameAr": "منصب " + code, "authorityRank": 10, "allowsMultiple": true})["id"].(string)
	}
	memPos, opsPos := pos(u["eng_projects"], "prj_member"), pos(u["ops"], "ops_all")
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	for p, r := range map[string]string{memPos: role("own", "projects.own"), opsPos: role("all_only", "projects.all")} {
		e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": p, "roleId": r, "scope": "unit"})
	}
	mem, memTok := e.Staff("mem", "عضو مشاريع")
	ops, opsTok := e.Staff("ops", "عمليات")
	for acc, p := range map[string]string{mem: memPos, ops: opsPos} {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}
	// صفحة الرابط: صندوق المشاريع يفتح للعضو بس
	e.Must(memTok, 200, "GET", "/api/v1/projects/inbox", nil)
	e.Expect(opsTok, 404, "GET", "/api/v1/projects/inbox", nil, "ماسك projects.all بلا own ما يفتح الصندوق")

	ctx := context.Background()
	tx, err := e.DB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := ps.Inbound(ctx, tx, "00000000-0000-0000-0000-000000000001", "BK-000099", "منظومة كاميرات"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	got := func(acc string) int {
		var n int
		e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND title LIKE 'انحوّل للمشاريع%'`, acc).Scan(&n)
		return n
	}
	if got(mem) != 1 {
		t.Errorf("TestRule_3_1_MemberNotified: %d", got(mem))
	}
	if got(ops) != 0 {
		t.Errorf("TestFix_C3_R4_InboxNoticeOnlyToMembers: ماسك projects.all بلا own وصله رابط الصندوق (%d)", got(ops))
	}
}
