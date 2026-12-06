package ideas_test

import (
	"context"
	"testing"
	"time"

	"alamani/internal/apps/ideas"
	"alamani/internal/apps/notifications"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// rules/IDEAS.md — «عندي فكرة».
func TestEmployeeIdeas(t *testing.T) {
	now := time.Now()
	var svc *ideas.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		notifications.Mount(rt, notifications.NewService(e.DB))
		svc = ideas.New(e.DB, e.Eng)
		svc.Now = func() time.Time { return now }
		ideas.Mount(rt, svc)
	})
	O, ctx := e.Owner, context.Background()
	u := e.Unit("field", "office")
	pos := func(unit, kind, code string) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": 10, "allowsMultiple": true})["id"].(string)
	}
	techPos, bossPos, clerkPos, chiefPos := pos(u["field"], "technician", "tech"), pos(u["field"], "unit_manager", "boss"), pos(u["office"], "employee", "clerk"), pos(u["office"], "unit_manager", "chief")
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "ideas", "nameAr": "الرد على الأفكار", "actions": []string{"ideas.review"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": bossPos, "roleId": role, "scope": "unit"})
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": chiefPos, "roleId": role, "scope": "unit"})
	assign := func(acc, p string) {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}
	tech, techTok := e.Staff("tech1", "فني")
	boss, bossTok := e.Staff("fieldboss", "مسؤول الميدان")
	clerk, clerkTok := e.Staff("clerk1", "موظف المكتب")
	chief, chiefTok := e.Staff("officeboss", "مسؤول المكتب")
	assign(tech, techPos)
	assign(boss, bossPos)
	assign(clerk, clerkPos)
	assign(chief, chiefPos)
	var owner string
	e.DB.QueryRow(`SELECT id FROM accounts WHERE is_owner`).Scan(&owner)
	notes := func(acc string) int {
		var n int
		e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND category = 'idea'`, acc).Scan(&n)
		return n
	}

	// ── ١ الموظف يقترح ← مسؤول وحدته بس يتبلّغ ──
	e.Expect(techTok, 400, "POST", "/api/v1/me/ideas", map[string]any{"text": "فكرة"}, "TestRule_1_MinText")
	e.Expect(O, 400, "POST", "/api/v1/me/ideas", map[string]any{"text": "المالك يقترح على نفسه شي"}, "TestRule_3_OwnerNotScored")
	b0, c0 := notes(boss), notes(chief)
	i1 := e.Must(techTok, 201, "POST", "/api/v1/me/ideas", map[string]any{"text": "نجهّز عدّة كل حجز من الليلة اللي قبله حتى نطلع أسرع", "category": "time"})["id"].(string)
	if notes(boss) != b0+1 || notes(chief) != c0 {
		t.Errorf("TestRule_2_1_UnitManagerNotified: مسؤوله %d، غيره %d", notes(boss)-b0, notes(chief)-c0)
	}
	i2 := e.Must(clerkTok, 201, "POST", "/api/v1/me/ideas", map[string]any{"text": "نطبع وصل الزبون بالموبايل بدل الورق", "category": "money"})["id"].(string)

	// ── ٢.١ الرد: مسؤول وحدته بس ──
	if l := e.Must(bossTok, 200, "GET", "/api/v1/ideas", nil)["list"].([]any); len(l) != 1 || l[0].(map[string]any)["id"] != i1 {
		t.Errorf("TestRule_2_1_OwnUnitsOnly: %v", l)
	}
	e.Expect(bossTok, 404, "POST", "/api/v1/ideas/"+i2+"/decide", map[string]any{"status": "accepted"}, "TestRule_2_1_OtherUnit404")
	e.Expect(techTok, 404, "GET", "/api/v1/ideas", nil, "الموظف ما يشوف الصندوق")
	e.Expect(bossTok, 400, "POST", "/api/v1/ideas/"+i1+"/decide", map[string]any{"status": "rejected"}, "TestRule_2_1_RejectNeedsWhy")
	e.Must(bossTok, 200, "POST", "/api/v1/ideas/"+i1+"/decide", map[string]any{"status": "trying", "reply": "نجربها أسبوع"})
	t0 := notes(tech)
	e.Must(bossTok, 200, "POST", "/api/v1/ideas/"+i1+"/decide", map[string]any{"status": "accepted", "reply": "نجحت — تنطبق"})
	if notes(tech) != t0+1 {
		t.Error("TestRule_2_1_EmployeeNotified")
	}
	e.Expect(bossTok, 400, "POST", "/api/v1/ideas/"+i1+"/decide", map[string]any{"status": "rejected", "reply": "غيرت رأيي"}, "TestRule_2_Final")

	// ── ٣ «نطبقها» = شغل إضافي +2، ولحد سقف الشهر ──
	var pts int
	e.DB.QueryRow(`SELECT COALESCE(sum(points), 0) FROM eval_extra_work WHERE account_id = $1`, tech).Scan(&pts)
	if pts != 2 {
		t.Errorf("TestRule_3_ExtraWork: %d", pts)
	}
	for k := 0; k < 3; k++ {
		id := e.Must(techTok, 201, "POST", "/api/v1/me/ideas", map[string]any{"text": "فكرة ثانية للتجربة رقم " + string(rune('أ'+k))})["id"].(string)
		e.Must(bossTok, 200, "POST", "/api/v1/ideas/"+id+"/decide", map[string]any{"status": "accepted"})
	}
	e.DB.QueryRow(`SELECT COALESCE(sum(points), 0) FROM eval_extra_work WHERE account_id = $1`, tech).Scan(&pts)
	if pts != 5 {
		t.Errorf("TestRule_3_MonthCap: %d (لازم 5)", pts)
	}

	// ── ما يرد على فكرته ──
	own := e.Must(chiefTok, 201, "POST", "/api/v1/me/ideas", map[string]any{"text": "نرتب الأرشيف بالتواريخ بدل الأسماء"})["id"].(string)
	e.Expect(chiefTok, 404, "POST", "/api/v1/ideas/"+own+"/decide", map[string]any{"status": "accepted"}, "TestRule_2_NotOwnIdea")

	// ── ٢.٢ بلا رد 48 ساعة ← المالك، مرة ──
	if n, _ := svc.Escalate(ctx); n != 0 {
		t.Error("قبل 48 ساعة ماكو تصعيد")
	}
	now = now.Add(49 * time.Hour)
	o0 := notes(owner)
	if n, _ := svc.Escalate(ctx); n != 2 || notes(owner) != o0+2 { // i2 وفكرة مسؤول المكتب
		t.Errorf("TestRule_2_2_Escalate: %d", n)
	}
	if n, _ := svc.Escalate(ctx); n != 0 {
		t.Error("TestRule_2_2_Once")
	}
	e.Must(O, 200, "POST", "/api/v1/ideas/"+own+"/decide", map[string]any{"status": "rejected", "reply": "الأسماء أسهل للبحث"})
	if l := e.Must(clerkTok, 200, "GET", "/api/v1/me/ideas", nil)["list"].([]any); len(l) != 1 {
		t.Errorf("TestRule_1_MineOnly: %d", len(l))
	}
	if _, err := e.DB.Exec(`DELETE FROM employee_ideas`); err == nil {
		t.Error("ماكو حذف")
	}
}

// مراجعة الهجوم C20: منحة ideas.review عامة لغير المالك چانت توگف كل الاقتراحات (500).
func TestFix_C20_GlobalReviewer(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		notifications.Mount(rt, notifications.NewService(e.DB))
		ideas.Mount(rt, ideas.New(e.DB, e.Eng))
	})
	O := e.Owner
	role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "ideas_all", "nameAr": "كل الأفكار", "actions": []string{"ideas.review"}})["id"].(string)
	rev, _ := e.Staff("reviewer", "مراجع عام")
	e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": rev, "roleId": role, "scope": "global", "startDate": apptest.Day(0), "reason": "اختبار"})
	_, techTok := e.Staff("tech9", "فني")
	e.Must(techTok, 201, "POST", "/api/v1/me/ideas", map[string]any{"text": "فكرة بوجود مراجع عام للشركة كلها"})
	var n int
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND category = 'idea'`, rev).Scan(&n)
	if n != 1 {
		t.Errorf("المراجع العام يتبلّغ: %d", n)
	}
}
