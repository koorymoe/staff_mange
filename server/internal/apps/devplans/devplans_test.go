package devplans_test

import (
	"testing"
	"time"

	"alamani/internal/apps/devplans"
	"alamani/internal/apps/notifications"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// rules/DEVPLANS.md — تطوير الوحدة.
func TestDevPlans(t *testing.T) {
	now := time.Now()
	month := now.Format("2006-01")
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		notifications.Mount(rt, notifications.NewService(e.DB))
		svc := devplans.New(e.DB, e.Eng)
		svc.Now = func() time.Time { return now }
		devplans.Mount(rt, svc)
	})
	O := e.Owner
	u := e.Unit("dept", "other")
	field := e.Must(O, 201, "POST", "/api/v1/org/units", map[string]any{"parentId": u["dept"], "typeCode": "unit", "code": "field", "nameAr": "وحدة الميدان"})["id"].(string)
	pos := func(unit, kind, code string) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": 10, "allowsMultiple": true})["id"].(string)
	}
	bossPos, deptPos, otherPos := pos(field, "unit_manager", "fboss"), pos(u["dept"], "unit_manager", "dboss"), pos(u["other"], "unit_manager", "oboss")
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	wr := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "dpw", "nameAr": "خطة الوحدة", "actions": []string{"devplans.write"}})["id"].(string)
	rv := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "dpr", "nameAr": "اعتماد الخطط", "actions": []string{"devplans.review"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": bossPos, "roleId": wr, "scope": "unit"})
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": deptPos, "roleId": rv, "scope": "subtree"})
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": otherPos, "roleId": rv, "scope": "subtree"})
	assign := func(acc, p string) {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}
	boss, bossTok := e.Staff("dpfboss", "مدير الميدان")
	dept, deptTok := e.Staff("dpdboss", "مدير الإدارة")
	other, otherTok := e.Staff("dpoboss", "مدير الثانية")
	assign(boss, bossPos)
	assign(dept, deptPos)
	assign(other, otherPos)
	notes := func(acc string) int {
		var n int
		e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND category = 'devplan'`, acc).Scan(&n)
		return n
	}

	// ── ١ وحدات نطاقه بس ──
	if l := e.Must(bossTok, 200, "GET", "/api/v1/devplans/units?month="+month, nil)["list"].([]any); len(l) != 1 || l[0].(map[string]any)["unitId"] != field {
		t.Errorf("TestRule_1_OwnUnits: %v", l)
	}
	e.Expect(bossTok, 404, "POST", "/api/v1/devplans", map[string]any{"unitId": u["other"], "month": month}, "TestRule_1_OtherUnit404")
	id := e.Must(bossTok, 200, "POST", "/api/v1/devplans", map[string]any{"unitId": field, "month": month})["id"].(string)
	if again := e.Must(bossTok, 200, "POST", "/api/v1/devplans", map[string]any{"unitId": field, "month": month})["id"].(string); again != id {
		t.Error("TestRule_1_OnePerMonth")
	}
	e.Expect(otherTok, 404, "GET", "/api/v1/devplans/"+id, nil, "مو كاتب")
	e.Expect(bossTok, 400, "POST", "/api/v1/devplans", map[string]any{"unitId": field, "month": "2020-01"}, "TestRule_1_1_MonthRange")
	if l := e.Must(bossTok, 200, "GET", "/api/v1/devplans/staff", nil)["list"].([]any); len(l) != 1 || l[0].(map[string]any)["id"] != boss {
		t.Errorf("TestRule_1_3_OwnersInScope: %v", l)
	}
	e.Expect(bossTok, 400, "POST", "/api/v1/devplans/"+id+"/items", map[string]any{"kind": "development", "title": "شي من وحدة ثانية", "due": apptest.Day(10), "ownerId": other}, "TestRule_1_3_OwnerOutOfScope")

	// ── ١.٣ البنود ──
	e.Expect(bossTok, 400, "POST", "/api/v1/devplans/"+id+"/submit", nil, "TestRule_2_1_NeedsItem")
	e.Expect(bossTok, 400, "POST", "/api/v1/devplans/"+id+"/items", map[string]any{"kind": "problem", "title": "تأخير الطلعات", "due": apptest.Day(10), "ownerId": boss}, "TestRule_1_3_ProblemNeedsSolution")
	e.Expect(bossTok, 400, "POST", "/api/v1/devplans/"+id+"/items", map[string]any{"kind": "development", "title": "تدريب الفنيين", "due": apptest.Day(10)}, "TestRule_1_3_NeedsOwner")
	// مراجعة الهجوم L55: موعد قبل شهر الخطة (أو بعده بسنة) ينرفض
	e.Expect(bossTok, 400, "POST", "/api/v1/devplans/"+id+"/items", map[string]any{"kind": "development", "title": "تدريب قديم", "due": "2020-01-01", "ownerId": boss}, "TestFix_L55_DueBeforePlanMonth")
	e.Expect(bossTok, 400, "POST", "/api/v1/devplans/"+id+"/items", map[string]any{"kind": "development", "title": "تدريب بعيد", "due": apptest.Day(800), "ownerId": boss}, "TestFix_L55_DueTooFar")
	e.Must(bossTok, 201, "POST", "/api/v1/devplans/"+id+"/items", map[string]any{"kind": "problem", "title": "تأخير الطلعات", "solution": "نجهّز العدة من الليلة اللي قبلها", "due": apptest.Day(0), "ownerId": boss})
	e.DB.Exec(`UPDATE dev_plan_items SET due_date = due_date - 1 WHERE title = 'تأخير الطلعات'`) // فات موعده (حتى أول الشهر)
	e.Must(bossTok, 201, "POST", "/api/v1/devplans/"+id+"/items", map[string]any{"kind": "development", "title": "تدريب الفنيين على الجهاز الجديد", "due": apptest.Day(20), "ownerId": boss})
	e.Must(bossTok, 200, "PUT", "/api/v1/devplans/"+id+"/diagnosis", map[string]any{"text": "الوحدة تتأخر الصبح"})

	// ── ٢.١ الرفع: مدير الإدارة اللي يغطي الوحدة بس يتبلّغ ──
	d0, o0 := notes(dept), notes(other)
	e.Must(bossTok, 200, "POST", "/api/v1/devplans/"+id+"/submit", nil)
	if notes(dept) != d0+1 || notes(other) != o0 {
		t.Errorf("TestRule_2_1_DeptNotified: %d / %d", notes(dept)-d0, notes(other)-o0)
	}
	e.Expect(bossTok, 400, "PUT", "/api/v1/devplans/"+id+"/diagnosis", map[string]any{"text": "تعديل بعد الرفع"}, "TestRule_2_1_FrozenAfterSubmit")

	// ── ٢.٢ المراجعة ──
	if l := e.Must(otherTok, 200, "GET", "/api/v1/devplans-review", nil)["list"].([]any); len(l) != 0 {
		t.Errorf("TestRule_2_2_OtherDeptBlind: %v", l)
	}
	e.Expect(otherTok, 404, "POST", "/api/v1/devplans-review/"+id, map[string]any{"approve": true}, "TestRule_2_2_OtherDept404")
	e.Expect(deptTok, 400, "POST", "/api/v1/devplans-review/"+id, map[string]any{"approve": false, "note": "لا"}, "TestRule_2_2_ReturnNeedsNote")
	e.Expect(bossTok, 404, "POST", "/api/v1/devplans-review/"+id, map[string]any{"approve": true}, "الكاتب ما يحمل الاعتماد")
	b0 := notes(boss)
	e.Must(deptTok, 200, "POST", "/api/v1/devplans-review/"+id, map[string]any{"approve": false, "note": "ضيف موعد أقرب للتدريب"})
	if notes(boss) != b0+1 {
		t.Error("TestRule_2_2_AuthorNotified")
	}
	e.Must(bossTok, 200, "POST", "/api/v1/devplans/"+id+"/submit", nil)
	if p := e.Must(bossTok, 200, "GET", "/api/v1/devplans/"+id, nil); p["reviewNote"] != nil || p["reviewer"] != nil {
		t.Errorf("TestRule_2_1_ResubmitClearsReview: %v", p)
	}
	e.Must(deptTok, 200, "POST", "/api/v1/devplans-review/"+id, map[string]any{"approve": true})
	e.Expect(deptTok, 400, "POST", "/api/v1/devplans-review/"+id, map[string]any{"approve": false, "note": "غيرت رأيي"}, "TestRule_2_2_Final")

	// ── ٣ المتابعة ──
	p := e.Must(bossTok, 200, "GET", "/api/v1/devplans/"+id, nil)
	items := p["items"].([]any)
	var late, dev string
	for _, x := range items {
		m := x.(map[string]any)
		if m["kind"] == "problem" {
			late = m["id"].(string)
			if m["late"] != true {
				t.Error("TestRule_3_Late")
			}
		} else {
			dev = m["id"].(string)
		}
	}
	e.Expect(bossTok, 400, "POST", "/api/v1/devplans/items/"+dev+"/progress", map[string]any{"progress": 101}, "TestRule_3_Range")
	e.Must(bossTok, 200, "POST", "/api/v1/devplans/items/"+late+"/progress", map[string]any{"progress": 100})
	e.Must(bossTok, 200, "POST", "/api/v1/devplans/items/"+dev+"/progress", map[string]any{"progress": 40})
	p = e.Must(bossTok, 200, "GET", "/api/v1/devplans/"+id, nil)
	if p["progress"].(float64) != 70 {
		t.Errorf("TestRule_3_Average: %v", p["progress"])
	}
	for _, x := range p["items"].([]any) {
		if m := x.(map[string]any); m["id"] == late && (m["late"] == true || m["doneAt"] == nil) {
			t.Error("TestRule_3_DoneNotLate")
		}
	}
	e.Expect(bossTok, 400, "POST", "/api/v1/devplans/items/"+dev+"/remove", nil, "TestRule_3_ApprovedFrozen")

	// ── ٢.٢ اللي كتب الخطة ما يعتمدها (حتى لو غيره رفعها) ──
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": deptPos, "roleId": wr, "scope": "subtree"})
	next := now.AddDate(0, 1, 0).Format("2006-01")
	id2 := e.Must(deptTok, 200, "POST", "/api/v1/devplans", map[string]any{"unitId": field, "month": next})["id"].(string)
	e.Must(deptTok, 201, "POST", "/api/v1/devplans/"+id2+"/items", map[string]any{"kind": "development", "title": "ترتيب المخزن الصغير", "due": apptest.Day(30), "ownerId": boss})
	w0 := 0
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = (SELECT id FROM accounts WHERE is_owner) AND category = 'devplan'`).Scan(&w0)
	e.Must(bossTok, 200, "POST", "/api/v1/devplans/"+id2+"/submit", nil)
	e.Expect(deptTok, 404, "POST", "/api/v1/devplans-review/"+id2, map[string]any{"approve": true}, "TestRule_2_2_CreatorCantApprove")
	for _, x := range e.Must(deptTok, 200, "GET", "/api/v1/devplans-review", nil)["list"].([]any) {
		if x.(map[string]any)["id"] == id2 {
			t.Error("TestRule_2_2_CreatorNotListed")
		}
	}
	w1 := 0
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = (SELECT id FROM accounts WHERE is_owner) AND category = 'devplan'`).Scan(&w1)
	if w1 != w0+1 {
		t.Error("TestRule_2_1_FallbackOwner")
	}
	e.Must(O, 200, "POST", "/api/v1/devplans-review/"+id2, map[string]any{"approve": true})

	// ── السجل ──
	if _, err := e.DB.Exec(`DELETE FROM dev_plans WHERE id = $1`, id); err == nil {
		t.Error("TestRule_NoDelete")
	}
	if _, err := e.DB.Exec(`UPDATE dev_plans SET reviewed_by = submitted_by WHERE id = $1`, id); err == nil {
		t.Error("TestRule_2_2_NoSelfReviewDB")
	}
}
