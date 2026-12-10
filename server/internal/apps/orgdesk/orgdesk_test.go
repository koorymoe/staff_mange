package orgdesk_test

import (
	"testing"

	_ "alamani/internal/apps/devplans"
	_ "alamani/internal/apps/evaluation"
	"alamani/internal/apps/orgdesk"
	_ "alamani/internal/apps/quality"
	_ "alamani/internal/apps/regulations"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

func TestOrgDesk(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		orgdesk.Mount(rt, orgdesk.New(e.DB, e.Eng))
	})
	O := e.Owner
	u := e.Unit("ops", "other")
	field := e.Must(O, 201, "POST", "/api/v1/org/units", map[string]any{"parentId": u["ops"], "typeCode": "unit", "code": "field", "nameAr": "وحدة الميدان"})["id"].(string)
	pos := func(unit, kind, code string) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": 10, "allowsMultiple": true})["id"].(string)
	}
	bossPos, techPos, otherPos := pos(u["ops"], "division_manager", "opsboss"), pos(field, "technician", "tech"), pos(u["other"], "unit_manager", "oboss")
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	view := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "odv", "nameAr": "مكتب الإدارة", "actions": []string{"orgdesk.view"}})["id"].(string)
	man := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "odm", "nameAr": "إدارة المكتب", "actions": []string{"orgdesk.view", "orgdesk.manage"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": bossPos, "roleId": man, "scope": "subtree"})
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": techPos, "roleId": view, "scope": "unit"})
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": otherPos, "roleId": view, "scope": "unit"})
	assign := func(acc, p string) {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}
	boss, bossTok := e.Staff("odboss", "مدير العمليات")
	tech, techTok := e.Staff("odtech", "فني الميدان")
	other, otherTok := e.Staff("odother", "مدير الثانية")
	assign(boss, bossPos)
	assign(tech, techPos)
	assign(other, otherPos)
	nobody, _ := e.Staff("odnone", "بلا منصب")
	_ = nobody

	// المكاتب بنطاقه بس
	if l := e.Must(bossTok, 200, "GET", "/api/v1/orgdesk", nil)["list"].([]any); len(l) != 2 {
		t.Errorf("TestRule_OrgDesk_OwnDesks: %v", l)
	}
	e.Expect(otherTok, 404, "GET", "/api/v1/orgdesk/units/"+u["ops"], nil, "TestRule_OrgDesk_OtherDivision404")

	// البلاغ
	e.Expect(techTok, 404, "POST", "/api/v1/orgdesk/issues", map[string]any{"unitId": u["ops"], "title": "تأخير الطلعات", "problem": "الفريق يطلع متأخر كل يوم"}, "TestRule_OrgDesk_ReportOutOfScope")
	e.Expect(techTok, 400, "POST", "/api/v1/orgdesk/issues", map[string]any{"unitId": field, "title": "تأ", "problem": "قصير"}, "TestRule_OrgDesk_IssueLength")
	e.Expect(techTok, 400, "POST", "/api/v1/orgdesk/issues", map[string]any{"unitId": field, "title": "تأخير الطلعات", "problem": "الفريق يطلع متأخر كل يوم", "severity": "x"}, "TestRule_OrgDesk_Severity")
	e.Expect(techTok, 400, "POST", "/api/v1/orgdesk/issues", map[string]any{"unitId": field, "title": "تأخير الطلعات", "problem": "الفريق يطلع متأخر كل يوم", "zzz": 1}, "TestRule_OrgDesk_StrictJSON")
	var clause string
	e.DB.QueryRow(`SELECT id FROM regulation_clauses WHERE active ORDER BY article_no, clause_no LIMIT 1`).Scan(&clause)
	id := e.Must(techTok, 200, "POST", "/api/v1/orgdesk/issues", map[string]any{"unitId": field, "title": "تأخير الطلعات", "problem": "الفريق يطلع متأخر كل يوم", "impact": "زبائن زعلانين", "severity": "high", "clauseId": clause})["id"].(string)

	d := e.Must(bossTok, 200, "GET", "/api/v1/orgdesk/units/"+u["ops"], nil)
	is := d["issues"].([]any)
	if len(is) != 1 || is[0].(map[string]any)["unitName"] != "وحدة الميدان" || is[0].(map[string]any)["clause"] == nil {
		t.Fatalf("TestRule_OrgDesk_DivisionSeesUnits: %v", is)
	}
	if d["canManage"] != true || d["canAuthority"] != false || len(d["team"].([]any)) != 2 || len(d["plans"].([]any)) != 2 {
		t.Errorf("TestRule_OrgDesk_DeskShape: manage=%v auth=%v team=%v plans=%v", d["canManage"], d["canAuthority"], d["team"], d["plans"])
	}

	// التعليق
	e.Expect(otherTok, 404, "POST", "/api/v1/orgdesk/issues/"+id+"/comments", map[string]any{"text": "شنو صار؟"}, "TestRule_OrgDesk_CommentOutOfScope")
	e.Must(bossTok, 200, "POST", "/api/v1/orgdesk/issues/"+id+"/comments", map[string]any{"text": "شنو صار؟"})

	// خطة الحل: الكاتب أو المدير
	e.Must(techTok, 200, "PUT", "/api/v1/orgdesk/issues/"+id+"/solution", map[string]any{"plan": "نطلع الساعة ٨ بالضبط ويا تذكير"})
	var st string
	e.DB.QueryRow(`SELECT status FROM org_issues WHERE id = $1`, id).Scan(&st)
	if st != "in_progress" {
		t.Errorf("TestRule_OrgDesk_SolutionMovesToProgress: %s", st)
	}
	id2 := e.Must(bossTok, 200, "POST", "/api/v1/orgdesk/issues", map[string]any{"unitId": u["ops"], "title": "نقص عُدد", "problem": "العُدد ما تكفي للفرق كلها"})["id"].(string)
	e.Expect(techTok, 404, "PUT", "/api/v1/orgdesk/issues/"+id2+"/solution", map[string]any{"plan": "نشتري عُدد جديدة للفرق"}, "TestRule_OrgDesk_SolutionNotAuthor")

	// الحالة: المدير بس، والحل لازم شرح
	e.Expect(techTok, 404, "POST", "/api/v1/orgdesk/issues/"+id+"/status", map[string]any{"status": "resolved", "resolution": "انحلت"}, "TestRule_OrgDesk_StatusManagerOnly")
	e.Expect(bossTok, 400, "POST", "/api/v1/orgdesk/issues/"+id+"/status", map[string]any{"status": "resolved"}, "TestRule_OrgDesk_ResolvedNeedsWhy")
	e.Must(bossTok, 200, "POST", "/api/v1/orgdesk/issues/"+id+"/status", map[string]any{"status": "resolved", "resolution": "صار تذكير يومي"})

	// جدول الصلاحيات: عام بس، وبلا حذف
	e.Expect(bossTok, 404, "PUT", "/api/v1/orgdesk/units/"+u["ops"]+"/authority", map[string]any{"rows": []any{}}, "TestRule_OrgDesk_AuthorityGlobal")
	e.Expect(O, 400, "PUT", "/api/v1/orgdesk/units/"+u["ops"]+"/authority", map[string]any{"rows": []any{map[string]any{"decision": "شراء", "mode": "decide", "limitIQD": 50}}}, "TestRule_OrgDesk_IQDFull")
	rows := []any{map[string]any{"decision": "شراء قطع", "mode": "decide", "limitIQD": 250000}, map[string]any{"decision": "تعيين موظف", "mode": "escalate"}}
	e.Must(O, 200, "PUT", "/api/v1/orgdesk/units/"+u["ops"]+"/authority", map[string]any{"rows": rows})
	e.Must(O, 200, "PUT", "/api/v1/orgdesk/units/"+u["ops"]+"/authority", map[string]any{"rows": rows[:1]})
	var act, all int
	e.DB.QueryRow(`SELECT count(*) FILTER (WHERE active), count(*) FROM org_authority`).Scan(&act, &all)
	if act != 1 || all != 3 {
		t.Errorf("TestRule_OrgDesk_AuthorityNoDelete: %d/%d", act, all)
	}
	if _, err := e.DB.Exec(`DELETE FROM org_issues`); err == nil {
		t.Error("TestRule_OrgDesk_NoDelete")
	}
	var n int
	e.DB.QueryRow(`SELECT count(*) FROM audit_log WHERE target_type IN ('org_issue','org_unit') AND action LIKE 'orgdesk.%'`).Scan(&n)
	if n != 7 {
		t.Errorf("TestRule_OrgDesk_Audited: %d", n)
	}

	// ── التوجيهات (12-10) ──
	e.Expect(techTok, 404, "POST", "/api/v1/orgdesk/directives", map[string]any{"unitId": field, "title": "الطلعة ٨", "body": "الكل يطلع الساعة ٨"}, "TestRule_Directive_ManagerOnly")
	e.Expect(bossTok, 404, "POST", "/api/v1/orgdesk/directives", map[string]any{"title": "للكل", "body": "توجيه للشركة كلها"}, "TestRule_Directive_CompanyNeedsGlobal")
	e.Expect(bossTok, 404, "POST", "/api/v1/orgdesk/directives", map[string]any{"unitId": u["other"], "title": "مو إلك", "body": "إدارة ثانية"}, "TestRule_Directive_OtherDivision404")
	e.Expect(bossTok, 400, "POST", "/api/v1/orgdesk/directives", map[string]any{"unitId": field, "title": "قص", "body": "قصير"}, "TestRule_Directive_Length")
	dID := e.Must(bossTok, 201, "POST", "/api/v1/orgdesk/directives", map[string]any{"unitId": u["ops"], "title": "الطلعة الساعة ٨", "body": "كل فرق العمليات تطلع الساعة ٨ بالضبط", "clauseId": clause})["id"].(string)
	cID := e.Must(O, 201, "POST", "/api/v1/orgdesk/directives", map[string]any{"title": "الهوية", "body": "الكل يلبس باج الشركة"})["id"].(string)
	mine := e.Must(techTok, 200, "GET", "/api/v1/me/directives", nil)["list"].([]any)
	if len(mine) != 2 {
		t.Fatalf("TestRule_Directive_ReachesSubtree (الفني بوحدة تحت العمليات يشوف توجيه الإدارة والشركة): %v", mine)
	}
	if l := e.Must(otherTok, 200, "GET", "/api/v1/me/directives", nil)["list"].([]any); len(l) != 1 {
		t.Errorf("TestRule_Directive_NotOtherDivision: %v", l)
	}
	e.Expect(otherTok, 404, "POST", "/api/v1/me/directives/"+dID+"/ack", nil, "TestRule_Directive_AckOnlyAudience")
	e.Must(techTok, 200, "POST", "/api/v1/me/directives/"+dID+"/ack", nil)
	e.Must(techTok, 200, "POST", "/api/v1/me/directives/"+dID+"/ack", nil)
	man1 := e.Must(bossTok, 200, "GET", "/api/v1/orgdesk/directives", nil)
	if l := man1["list"].([]any); len(l) != 1 || l[0].(map[string]any)["acks"].(float64) != 1 || l[0].(map[string]any)["audience"].(float64) != 2 || man1["company"] != false {
		t.Errorf("TestRule_Directive_Managed (إدارته بس، ويا الإقرار والمعنيين): %v", man1)
	}
	e.Expect(bossTok, 404, "POST", "/api/v1/orgdesk/directives/"+cID+"/archive", map[string]any{"reason": "خلص وقته"}, "TestRule_Directive_ArchiveScope")
	e.Expect(bossTok, 400, "POST", "/api/v1/orgdesk/directives/"+dID+"/archive", map[string]any{"reason": ""}, "TestRule_Directive_ArchiveReason")
	e.Must(bossTok, 200, "POST", "/api/v1/orgdesk/directives/"+dID+"/archive", map[string]any{"reason": "صار بالتعليمات"})
	if l := e.Must(techTok, 200, "GET", "/api/v1/me/directives", nil)["list"].([]any); len(l) != 1 {
		t.Errorf("TestRule_Directive_ArchivedHidden: %v", l)
	}
	if _, err := e.DB.Exec(`DELETE FROM org_directive_acks`); err == nil {
		t.Error("TestRule_Directive_AckFixed")
	}
	if _, err := e.DB.Exec(`DELETE FROM org_directives`); err == nil {
		t.Error("TestRule_Directive_NoDelete")
	}

	// ── المخرجات (12-10): للمدير بنطاقه بس ──
	e.Expect(techTok, 404, "GET", "/api/v1/orgdesk/units/"+field+"/outputs", nil, "TestRule_Outputs_ManagerOnly")
	e.Expect(bossTok, 404, "GET", "/api/v1/orgdesk/units/"+u["other"]+"/outputs", nil, "TestRule_Outputs_OtherDivision404")
	e.Expect(bossTok, 400, "GET", "/api/v1/orgdesk/units/"+u["ops"]+"/outputs?month=x", nil, "TestRule_Outputs_Month")
	// مهمة للفني بوقتها وحدة متأخرة وحدة فاتت (بنفس الشهر)
	if _, err := e.DB.Exec(`INSERT INTO eval_tasks (assignee_id, assigned_by, title, due_on, status, claimed_at, done_by, done_at) VALUES
		($1, $2, 'مهمة بوقتها', date_trunc('month', now())::date, 'done', date_trunc('month', now()), $2, date_trunc('month', now())),
		($1, $2, 'مهمة متأخرة', date_trunc('month', now())::date, 'done', date_trunc('month', now()) + interval '3 days', $2, date_trunc('month', now()) + interval '3 days')`, tech, boss); err != nil {
		t.Fatal(err)
	}
	out := e.Must(bossTok, 200, "GET", "/api/v1/orgdesk/units/"+u["ops"]+"/outputs", nil)
	rs := out["rows"].([]any)
	if len(rs) != 2 {
		t.Fatalf("TestRule_Outputs_Subtree (المدير والفني تحته): %v", rs)
	}
	for _, x := range rs {
		r := x.(map[string]any)
		if r["accountId"] == tech && (r["tasksOnTime"].(float64) != 1 || r["tasksLate"].(float64) != 1) {
			t.Errorf("TestRule_Outputs_Tasks: %v", r)
		}
	}
}
