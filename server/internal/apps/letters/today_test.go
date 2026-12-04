package letters_test

import (
	"testing"
	"time"

	"alamani/internal/apps/ideas"
	"alamani/internal/apps/letters"
	"alamani/internal/apps/profile"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// PLAN ٣.٥ «شغلي اليوم»: البطاقة بس للي يحمل فعلها، بنطاقه، وبعدّاد > 0.
func TestToday(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		p := profile.New(e.DB, e.Eng)
		profile.Mount(rt, p)
		profile.MountToday(rt, p)
		letters.Mount(rt, letters.New(e.DB))
		ideas.Mount(rt, ideas.New(e.DB, e.Eng))
	})
	O := e.Owner
	u := e.Unit("field", "office")
	pos := func(unit, kind, code string) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": 10, "allowsMultiple": true})["id"].(string)
	}
	techPos, bossPos, clerkPos := pos(u["field"], "technician", "tech"), pos(u["field"], "unit_manager", "boss"), pos(u["office"], "employee", "clerk")
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "ideas", "nameAr": "الأفكار", "actions": []string{"ideas.review"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": bossPos, "roleId": role, "scope": "unit"})
	tech, techTok := e.Staff("tech1", "فني")
	boss, bossTok := e.Staff("fieldboss", "مسؤول الميدان")
	clerk, clerkTok := e.Staff("clerk1", "موظف")
	hr, hrTok := e.Staff("hr1", "الإدارة")
	for acc, p := range map[string]string{tech: techPos, boss: bossPos, clerk: clerkPos} {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}
	lr := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "letters", "nameAr": "الكتب", "actions": []string{"letters.decide"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": hr, "roleId": lr, "scope": "global", "startDate": clock.Format(clock.Day(time.Now())), "reason": "اختبار"})
	cards := func(tok string) map[string]float64 {
		out := map[string]float64{}
		for _, c := range e.Must(tok, 200, "GET", "/api/v1/me/today", nil)["list"].([]any) {
			m := c.(map[string]any)
			out[m["key"].(string)] = m["count"].(float64)
		}
		return out
	}

	if c := cards(hrTok); len(c) != 0 {
		t.Errorf("TestToday_EmptyWhenNothing: %v", c)
	}
	e.Must(techTok, 201, "POST", "/api/v1/me/letters", map[string]any{"subject": "طلب تأييد", "body": "أرجو تزويدي بكتاب تأييد استمرار بالخدمة."})
	e.Must(techTok, 201, "POST", "/api/v1/me/ideas", map[string]any{"text": "نجهّز العدّة من الليلة اللي قبلها"})
	e.Must(clerkTok, 201, "POST", "/api/v1/me/ideas", map[string]any{"text": "نطبع الوصل بالموبايل بدل الورق"})
	e.Must(bossTok, 201, "POST", "/api/v1/me/ideas", map[string]any{"text": "فكرة المسؤول نفسه ما تنحسب عليه"})

	if c := cards(hrTok); c["letters"] != 1 || c["ideas"] != 0 {
		t.Errorf("TestToday_HolderOnly: %v", c)
	}
	if c := cards(bossTok); c["ideas"] != 1 || c["letters"] != 0 { // فكرة الفني بس — موظف المكتب مو بوحدته
		t.Errorf("TestToday_ScopedCount: %v", c)
	}
	if c := cards(techTok); len(c) != 0 {
		t.Errorf("TestToday_NotOwnItems: %v", c)
	}
	if c := cards(O); c["ideas"] != 3 || c["letters"] != 1 {
		t.Errorf("TestToday_OwnerAll: %v", c)
	}
}
