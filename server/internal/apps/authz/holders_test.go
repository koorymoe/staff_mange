package authz_test

import (
	"context"
	"testing"
	"time"

	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// مراجعة الهجوم C23/C39 (الجولة الثانية): استعلامات «منو ماسك الفعل» بالتطبيقات (المستلمين، المكلّفين)
// تقرا authz_live_grants مباشرة. لازم تطابق المحرك: «شغله هو» على فعل للشركة كلها، «الشركة كلها بس»
// بمنحة وحدة، و«بمنحة مباشرة بس» بدور منصب — ما تنحسب ماسك (چان ياخذ تبليغ برابط صفحة ما تنفتحله).
func TestFix_C23_HolderQueriesFollowEngine(t *testing.T) {
	e := apptest.Setup(t, nil)
	O := e.Owner
	ctx := context.Background()
	unit, pos, acc, _ := techSeat(e)
	// نفس شكل استعلام المستلمين بالتطبيقات (finance.holders، design.holders، projects.holdersOf…)
	holders := func(act string) map[string]bool {
		rows, err := e.DB.Query(`SELECT a.id FROM accounts a WHERE a.active
			AND EXISTS (SELECT 1 FROM authz_live_grants(a.id, $1) g WHERE g.action = $2)`, clock.Day(time.Now()), act)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		out := map[string]bool{}
		for rows.Next() {
			var id string
			rows.Scan(&id)
			out[id] = true
		}
		return out
	}
	check := func(act, why string, want bool) {
		t.Helper()
		got := holders(act)[acc]
		eng := e.Eng.Authorize(ctx, core.Actor{Kind: core.Staff, ID: acc}, core.Action(act), nil).Allow
		if got != want || eng != want {
			t.Errorf("%s (%s): الاستعلام=%v المحرك=%v المطلوب=%v", act, why, got, eng, want)
		}
	}
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": code, "actions": acts})["id"].(string)
	}
	grant := func(r, scope string) {
		body := map[string]any{"accountId": acc, "roleId": r, "scope": scope, "startDate": apptest.Day(0), "reason": "تجربة"}
		if scope == "unit" {
			body["unitId"] = unit
		}
		e.Must(O, 201, "POST", "/api/v1/authz/grants", body)
	}

	// فعل للشركة كلها بـ«شغله هو» (منحة مباشرة ودور منصب): مو ماسك
	wide := role("qa_wide", "org.view")
	grant(wide, "self")
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": pos, "roleId": wide, "scope": "self"})
	check("org.view", "شغله هو", false)
	grant(wide, "unit")
	check("org.view", "بنطاق الوحدة = الشركة كلها", true)

	// «الشركة كلها بس» بمنحة وحدة: مو ماسك، وبالعامة ماسك
	gl := role("qa_global", "accounts.list")
	grant(gl, "unit")
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": pos, "roleId": gl, "scope": "unit"})
	check("accounts.list", "منحة وحدة", false)
	grant(gl, "global")
	check("accounts.list", "منحة عامة", true)

	// «بمنحة مباشرة بس» بدور المنصب: مو ماسك، وبالمباشرة ماسك
	dr := role("qa_direct", "authztest.direct_only")
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": pos, "roleId": dr, "scope": "unit"})
	check("authztest.direct_only", "دور منصب", false)
	grant(dr, "global")
	check("authztest.direct_only", "منحة مباشرة", true)

	// فعل عادي مربوط بوحدة بـ«شغله هو» يبقى يشتغل (ما نكسر الصحيح)
	own := role("qa_own", "org.assign_position")
	grant(own, "self")
	check("org.assign_position", "فعل وحدة بشغله هو", e.Eng.Authorize(ctx, core.Actor{Kind: core.Staff, ID: acc}, "org.assign_position", nil).Allow)
}
