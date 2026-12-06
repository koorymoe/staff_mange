package media_test

import (
	"testing"
	"time"

	"alamani/internal/apps/media"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/projects"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// rules/MEDIA.md — المشروع يتحوّل للإعلام للتصوير.
func TestMediaBriefs(t *testing.T) {
	var ms *media.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		notifications.Mount(rt, notifications.NewService(e.DB))
		ms = media.New(e.DB)
		ps := projects.New(e.DB, nil, e.Eng, nil)
		ps.Media = ms
		projects.Mount(rt, ps)
		media.Mount(rt, ms)
	})
	O := e.Owner
	day := clock.Format(clock.Day(time.Now()))
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	grant := func(acc, r string) {
		e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": acc, "roleId": r, "scope": "global", "startDate": day, "reason": "اختبار"})
	}
	eng, engTok := e.Staff("eng1", "مهندس")
	eng2, eng2Tok := e.Staff("eng2", "مهندس ثاني")
	cam, camTok := e.Staff("cam1", "مصوّر")
	own := role("p_own", "projects.own")
	grant(eng, own)
	grant(eng2, own)
	grant(cam, role("m_team", "media.manage"))
	notes := func(acc string) int {
		var n int
		e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND category = 'media'`, acc).Scan(&n)
		return n
	}
	tx, _ := e.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	var cust, p1, p2 string
	if err := tx.QueryRow(`INSERT INTO customers (kind, name, phone) VALUES ('person', 'علي حسن كاظم جواد', '07701234567') RETURNING id`).Scan(&cust); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(`INSERT INTO projects (code, name_ar, customer_id, owner_id, created_by) VALUES ('PRJ-2026-0001', 'بيت الكرادة', $1, $2, $2) RETURNING id`, cust, eng).Scan(&p1); err != nil {
		t.Fatal(err)
	}
	tx.QueryRow(`INSERT INTO projects (code, name_ar, customer_id, owner_id, created_by, status, stage, reason) VALUES ('PRJ-2026-0002', 'مشروع مرفوض', $1, $2, $2, 'rejected', 2, 'الزبون انسحب') RETURNING id`, cust, eng).Scan(&p2)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	// ── ١ التحويل من صفحة المشروع: صاحبه بس، والمشروع شغّال ──
	e.Expect(eng2Tok, 404, "POST", "/api/v1/projects/"+p1+"/media", map[string]any{"notes": "صوّروا"}, "TestRule_1_1_OwnerOnly")
	e.Expect(engTok, 400, "POST", "/api/v1/projects/"+p2+"/media", map[string]any{}, "TestRule_1_1_LiveOnly")
	e.Must(engTok, 200, "POST", "/api/v1/projects/"+p1+"/media", map[string]any{"notes": "التركيب يخلص الخميس — الصبح أحسن ضوء"})
	if notes(cam) != 1 {
		t.Errorf("TestRule_1_3_MediaNotified: %d", notes(cam))
	}
	e.Must(engTok, 200, "POST", "/api/v1/projects/"+p1+"/media", map[string]any{"notes": "تأجل للسبت"})
	l := e.Must(camTok, 200, "GET", "/api/v1/media/briefs", nil)["list"].([]any)
	if len(l) != 1 || l[0].(map[string]any)["notes"] != "تأجل للسبت" || notes(cam) != 1 {
		t.Fatalf("TestRule_1_2_OneOpenPerProject: %v", l)
	}
	b := l[0].(map[string]any)["id"].(string)
	if d := e.Must(engTok, 200, "GET", "/api/v1/me/projects/"+p1, nil); d["media"] == nil || d["stage"] != 1.0 {
		t.Errorf("TestRule_1_4_BranchNotStage: %v %v", d["media"], d["stage"])
	}

	// ── ٢ الإعلام: موعد ← صوّرنا ← نشرنا ──
	step := func(tok string, body map[string]any) (int, map[string]any) {
		return e.Call(tok, "POST", "/api/v1/media/briefs/"+b+"/step", body)
	}
	e.Expect(engTok, 404, "POST", "/api/v1/media/briefs/"+b+"/step", map[string]any{"step": "shot"}, "المهندس ما يحرّك الإعلام")
	if c, _ := step(camTok, map[string]any{"step": "publish", "url": "https://instagram.com/p/x"}); c != 400 {
		t.Error("TestRule_2_Order: نشر قبل التصوير")
	}
	if c, _ := step(camTok, map[string]any{"step": "shot"}); c != 400 {
		t.Error("TestRule_2_Order: صوّرنا بلا موعد")
	}
	e0 := notes(eng)
	at := time.Now().In(clock.Baghdad).AddDate(0, 0, 2).Format("2006-01-02T15:04")
	if c, m := step(camTok, map[string]any{"step": "schedule", "shootAt": at}); c != 200 {
		t.Fatalf("schedule: %d %v", c, m)
	}
	if notes(eng) != e0+1 {
		t.Error("TestRule_2_1_EngineerNotified")
	}
	step(camTok, map[string]any{"step": "shot"})
	if c, _ := step(camTok, map[string]any{"step": "publish", "url": "http://x.com"}); c != 400 {
		t.Error("TestRule_2_2_HttpsOnly")
	}
	if c, _ := step(camTok, map[string]any{"step": "publish", "url": "https://instagram.com/p/abc"}); c != 200 {
		t.Error("publish")
	}
	// مراجعة الهجوم L52: «✅ انشر» تنقرا أمر للمهندس — صارت «نشرنا»
	var pub int
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE title LIKE '✅ نشرنا تصوير مشروع%'`).Scan(&pub)
	if pub == 0 || media.StatusAr["published"] != "✅ نشرناه" {
		t.Errorf("TestFix_L52_PublishedWording: %d %q", pub, media.StatusAr["published"])
	}
	if c, _ := step(camTok, map[string]any{"step": "cancel", "note": "غلط"}); c != 400 {
		t.Error("TestRule_2_Final: المنشور انلغى")
	}
	// بعد النشر يكدر يتحوّل مرة ثانية (تحويل جديد)
	e.Must(engTok, 200, "POST", "/api/v1/projects/"+p1+"/media", map[string]any{"notes": "مرحلة ثانية"})
	if n := len(e.Must(camTok, 200, "GET", "/api/v1/media/briefs", nil)["list"].([]any)); n != 2 {
		t.Errorf("TestRule_1_2_NewAfterPublish: %d", n)
	}
	// مراجعة 12-04: صفحة المشروع تشوف الأحدث — الملغى قبل موعده ما يغطي على منشور أحدث
	openID := func() string {
		for _, x := range e.Must(camTok, 200, "GET", "/api/v1/media/briefs", nil)["list"].([]any) {
			if m := x.(map[string]any); m["status"] == "new" {
				return m["id"].(string)
			}
		}
		return ""
	}
	b = openID()
	if c, m := step(camTok, map[string]any{"step": "cancel", "note": "التركيب تأجل لشهر"}); c != 200 {
		t.Fatalf("cancel: %d %v", c, m)
	}
	e.Must(engTok, 200, "POST", "/api/v1/projects/"+p1+"/media", map[string]any{"notes": "مرحلة ثالثة"})
	b = openID()
	step(camTok, map[string]any{"step": "schedule", "shootAt": at})
	step(camTok, map[string]any{"step": "shot"})
	step(camTok, map[string]any{"step": "publish", "url": "https://instagram.com/p/third"})
	if d := e.Must(engTok, 200, "GET", "/api/v1/me/projects/"+p1, nil)["media"].(map[string]any); d["id"] != b {
		t.Errorf("TestRule_1_4_LatestBrief: %v", d)
	}
	if _, err := e.DB.Exec(`DELETE FROM media_briefs`); err == nil {
		t.Error("ماكو حذف")
	}
}
