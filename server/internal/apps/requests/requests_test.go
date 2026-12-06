package requests_test

import (
	"context"
	"testing"
	"time"

	"alamani/internal/apps/notifications"
	"alamani/internal/apps/requests"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// rules/REQUESTS.md — «رفع طلب للمدير».
func TestManagerRequests(t *testing.T) {
	now := time.Now()
	var svc *requests.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		notifications.Mount(rt, notifications.NewService(e.DB))
		svc = requests.New(e.DB)
		svc.Now = func() time.Time { return now }
		requests.Mount(rt, svc)
	})
	O, ctx := e.Owner, context.Background()
	day := clock.Format(clock.Day(now))
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	grant := func(acc, roleID string) {
		e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": acc, "roleId": roleID, "scope": "global", "startDate": day, "reason": "اختبار"})
	}
	ali, aliTok := e.Staff("ali", "علي")
	_, saraTok := e.Staff("sara", "سارة")
	mgr, mgrTok := e.Staff("mgr", "المدير")
	// requests.send لكل موظف (SelfOnly) — ما ينمنح بدور
	inboxRole := role("rq_inbox", "requests.inbox")
	grant(mgr, inboxRole)
	uu := e.Unit("ru1")
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+uu["_version"]+"/activate", nil)
	uh, _ := e.Staff("rqunit", "منحة بنطاق وحدة")
	e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": uh, "roleId": inboxRole, "scope": "unit", "unitId": uu["ru1"], "startDate": day, "reason": "اختبار"})
	notes := func(acc string) int {
		var n int
		e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND category = 'manager_request'`, acc).Scan(&n)
		return n
	}
	var owner string
	e.DB.QueryRow(`SELECT id FROM accounts WHERE is_owner`).Scan(&owner)

	// ── ١ أي موظف يرفع، والمدير والمالك يتبلّغون ──
	e.Expect(aliTok, 400, "POST", "/api/v1/me/requests", map[string]any{"title": "ط"}, "بلا عنوان")
	e.Expect(aliTok, 400, "POST", "/api/v1/me/requests", map[string]any{"title": "نقص بالجرد", "priority": "now"}, "أولوية مو معروفة")
	r1 := e.Must(aliTok, 201, "POST", "/api/v1/me/requests", map[string]any{"title": "نقص بالجرد", "details": "3 كرمبات ناقصة من أسبوع", "priority": "urgent"})["id"].(string)
	if notes(uh) != 0 {
		t.Error("TestRule_1_2_GlobalInboxOnly")
	}
	if notes(mgr) != 1 || notes(owner) != 1 {
		t.Errorf("TestRule_1_2_InboxNotified: مدير %d مالك %d", notes(mgr), notes(owner))
	}
	r2 := e.Must(saraTok, 201, "POST", "/api/v1/me/requests", map[string]any{"title": "سيارة الصيانة فات موعدها"})["id"].(string)

	// ── ٢.٤ كل واحد طلباته ──
	if l := e.Must(aliTok, 200, "GET", "/api/v1/me/requests", nil)["list"].([]any); len(l) != 1 {
		t.Errorf("TestRule_2_4_OwnOnly: %d", len(l))
	}
	e.Expect(aliTok, 404, "GET", "/api/v1/requests", nil, "الموظف يشوف الصندوق")
	inbox := e.Must(mgrTok, 200, "GET", "/api/v1/requests", nil)["list"].([]any)
	if len(inbox) != 2 || inbox[0].(map[string]any)["priority"] != "urgent" {
		t.Errorf("TestRule_2_2_UrgentFirst: %v", inbox)
	}

	// ── ٢.٢ الحسم: المرفوض بسبب، والموظف يتبلّغ، والمحسوم ما يتغير ──
	e.Expect(mgrTok, 400, "POST", "/api/v1/requests/"+r1+"/handle", map[string]any{"status": "rejected"}, "رفض بلا سبب")
	a0 := notes(ali)
	e.Must(mgrTok, 200, "POST", "/api/v1/requests/"+r1+"/handle", map[string]any{"status": "done", "reply": "انطلبت من المخزن"})
	if notes(ali) != a0+1 {
		t.Error("TestRule_2_2_RequesterNotified")
	}
	e.Expect(mgrTok, 404, "POST", "/api/v1/requests/"+r1+"/handle", map[string]any{"status": "rejected", "reply": "غلط"}, "TestRule_2_2_Final")
	e.Expect(aliTok, 404, "POST", "/api/v1/me/requests/"+r2+"/withdraw", nil, "يسحب طلب غيره")

	// ── ٢.٣ بلا رد 48 ساعة ← تذكير، مرة كل 48 ساعة ──
	if n, _ := svc.Sweep(ctx); n != 0 {
		t.Error("قبل 48 ساعة ماكو تذكير")
	}
	now = now.Add(49 * time.Hour)
	m0 := notes(mgr)
	if n, _ := svc.Sweep(ctx); n != 1 || notes(mgr) != m0+1 {
		t.Errorf("TestRule_2_3_Remind48h: %d", n)
	}
	if n, _ := svc.Sweep(ctx); n != 0 {
		t.Error("TestRule_2_3_RemindEvery48h: تذكير مرتين ورا بعض")
	}
	now = now.Add(49 * time.Hour)
	if n, _ := svc.Sweep(ctx); n != 1 {
		t.Errorf("TestRule_2_3_RemindAgain: %d", n)
	}
	e.Must(saraTok, 200, "POST", "/api/v1/me/requests/"+r2+"/withdraw", nil)
	if _, err := e.DB.Exec(`DELETE FROM manager_requests WHERE id = $1`, r2); err == nil {
		t.Error("ماكو حذف")
	}
}

// مراجعة الهجوم C53: حامل الصندوق ما يحسم طلبه هو ولا يطلع بصندوقه — باقي الصندوق والمالك يحسمونه.
func TestFix_C53_NoSelfHandle(t *testing.T) {
	now := time.Now()
	svc := (*requests.Service)(nil)
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		notifications.Mount(rt, notifications.NewService(e.DB))
		svc = requests.New(e.DB)
		svc.Now = func() time.Time { return now }
		requests.Mount(rt, svc)
	})
	O := e.Owner
	role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "rq_in", "nameAr": "الصندوق", "actions": []string{"requests.inbox"}})["id"].(string)
	acc, accTok := e.Staff("acc", "المحاسب")
	e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": acc, "roleId": role, "scope": "global", "startDate": clock.Format(clock.Day(now)), "reason": "اختبار"})
	id := e.Must(accTok, 201, "POST", "/api/v1/me/requests", map[string]any{"title": "أريد سلفة عاجلة", "priority": "urgent"})["id"].(string)
	e.Expect(accTok, 404, "POST", "/api/v1/requests/"+id+"/handle", map[string]any{"status": "done", "reply": "وافقت لنفسي"}, "TestFix_C53_Handle")
	if l := e.Must(accTok, 200, "GET", "/api/v1/requests", nil)["list"].([]any); len(l) != 0 {
		t.Errorf("TestFix_C53_Inbox: طلبه بصندوقه %v", l)
	}
	now = now.Add(49 * time.Hour)
	svc.Sweep(context.Background())
	var n int
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND title LIKE '⏰%'`, acc).Scan(&n)
	if n != 0 {
		t.Errorf("TestFix_C53_NoSelfReminder: %d", n)
	}
	e.Must(O, 200, "POST", "/api/v1/requests/"+id+"/handle", map[string]any{"status": "rejected", "reply": "مو من هنا"})
}
