package announcements_test

import (
	"testing"
	"time"

	"alamani/internal/apps/announcements"
	"alamani/internal/apps/notifications"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// rules/ANNOUNCEMENTS.md — الإعلانات.
func TestAnnouncements(t *testing.T) {
	now := time.Now()
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		notifications.Mount(rt, notifications.NewService(e.DB))
		svc := announcements.New(e.DB)
		svc.Now = func() time.Time { return now }
		announcements.Mount(rt, svc)
	})
	O := e.Owner
	u := e.Unit("field", "office")
	pos := func(unit, code string) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": "employee", "code": code, "nameAr": "منصب " + code, "authorityRank": 10, "allowsMultiple": true})["id"].(string)
	}
	fp, op := pos(u["field"], "fieldp"), pos(u["office"], "officep")
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	ali, aliTok := e.Staff("ali1", "علي")
	sara, saraTok := e.Staff("sara1", "سارة")
	hr, hrTok := e.Staff("hr1", "الإدارة")
	for acc, p := range map[string]string{ali: fp, sara: op} {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}
	role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "ann", "nameAr": "الإعلانات", "actions": []string{"announcements.manage"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": hr, "roleId": role, "scope": "global", "startDate": clock.Format(clock.Day(now)), "reason": "اختبار"})
	mine := func(tok string) []any {
		return e.Must(tok, 200, "GET", "/api/v1/me/announcements", nil)["list"].([]any)
	}
	notes := func(acc string) int {
		var n int
		e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND category = 'announcement'`, acc).Scan(&n)
		return n
	}

	// ── ١ النشر ──
	e.Expect(aliTok, 404, "POST", "/api/v1/announcements", map[string]any{"body": "إعلان"}, "الموظف ما ينشر")
	e.Expect(hrTok, 400, "POST", "/api/v1/announcements", map[string]any{"body": "عطلة", "days": 200}, "TestRule_1_4_MaxDays")
	all := e.Must(hrTok, 201, "POST", "/api/v1/announcements", map[string]any{"body": "الدوام يبدي 8 الصبح من الأحد", "days": 3})["id"].(string)
	imp := e.Must(hrTok, 201, "POST", "/api/v1/announcements", map[string]any{"body": "اجتماع فريق الميدان الخميس 10 الصبح — حضور إلزامي", "unitId": u["field"], "important": true})["id"].(string)
	if notes(ali) != 1 || notes(sara) != 0 {
		t.Errorf("TestRule_1_3_ImportantNotifiesAudience: علي %d سارة %d", notes(ali), notes(sara))
	}

	// ── ١.٢ الجمهور: الكل أو الوحدة ──
	if l := mine(aliTok); len(l) != 2 || l[0].(map[string]any)["id"] != imp {
		t.Errorf("TestRule_2_ImportantUnreadFirst: %v", l)
	}
	if l := mine(saraTok); len(l) != 1 {
		t.Errorf("TestRule_1_2_UnitOnly: %d", len(l))
	}
	e.Expect(saraTok, 404, "POST", "/api/v1/me/announcements/"+imp+"/read", nil, "TestRule_1_2_ReadOnlyOwnAudience")

	// ── ١.٣ «قريت» والإدارة تشوف منو قرا ──
	e.Must(aliTok, 200, "POST", "/api/v1/me/announcements/"+imp+"/read", nil)
	e.Must(aliTok, 200, "POST", "/api/v1/me/announcements/"+imp+"/read", nil) // مرتين = مرة
	for _, x := range e.Must(hrTok, 200, "GET", "/api/v1/announcements", nil)["list"].([]any) {
		if m := x.(map[string]any); m["id"] == imp && (m["reads"] != 1.0 || m["audience"] != 1.0) {
			t.Errorf("TestRule_3_ReadCount: %v", m)
		}
	}
	if r := e.Must(hrTok, 200, "GET", "/api/v1/announcements/"+imp+"/readers", nil)["list"].([]any); len(r) != 1 || r[0].(map[string]any)["readAt"] == nil {
		t.Errorf("TestRule_3_Readers: %v", r)
	}

	// ── ١.٤ الانتهاء · ١.٥ الإخفاء بسبب ──
	now = now.AddDate(0, 0, 4)
	if l := mine(saraTok); len(l) != 0 {
		t.Errorf("TestRule_1_4_Expired: %d", len(l))
	}
	e.Expect(hrTok, 400, "POST", "/api/v1/announcements/"+imp+"/active", map[string]any{"active": false}, "TestRule_1_5_HideReason")
	e.Must(hrTok, 200, "POST", "/api/v1/announcements/"+imp+"/active", map[string]any{"active": false, "note": "انلغى الاجتماع"})
	if l := mine(aliTok); len(l) != 0 {
		t.Errorf("TestRule_1_5_Hidden: %d", len(l))
	}
	if _, err := e.DB.Exec(`UPDATE announcements SET body = 'تعديل' WHERE id = $1`, all); err == nil {
		t.Error("الإعلان ما يتعدل")
	}
	if _, err := e.DB.Exec(`DELETE FROM announcement_reads`); err == nil {
		t.Error("القراءة ما تنشال")
	}
}

// مراجعة الهجوم L53: وحدتين بنفس الاسم تنعرضن بمسار الأب — الناشر يعرف لمنو.
func TestFix_L53_UnitPathLabels(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) { announcements.Mount(rt, announcements.New(e.DB)) })
	O := e.Owner
	u := e.Unit("it")
	sub := e.Must(O, 201, "POST", "/api/v1/org/units", map[string]any{"parentId": u["it"], "typeCode": "unit", "code": "it2", "nameAr": "وحدة it"})["id"].(string)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	labels := map[string]string{}
	for _, x := range e.Must(O, 200, "GET", "/api/v1/announcements/units", nil)["list"].([]any) {
		labels[x.(map[string]any)["id"].(string)] = x.(map[string]any)["label"].(string)
	}
	if labels[u["it"]] != "وحدة it" || labels[sub] != "وحدة it › وحدة it" {
		t.Errorf("TestFix_L53: %v", labels)
	}
}
