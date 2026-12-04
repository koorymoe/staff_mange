package letters_test

import (
	"testing"
	"time"

	"alamani/internal/apps/letters"
	"alamani/internal/apps/notifications"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// rules/LETTERS.md — الكتب الرسمية.
func TestEmployeeLetters(t *testing.T) {
	now := time.Now()
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		notifications.Mount(rt, notifications.NewService(e.DB))
		svc := letters.New(e.DB)
		svc.Now = func() time.Time { return now }
		letters.Mount(rt, svc)
	})
	O := e.Owner
	u := e.Unit("field")
	p := e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": u["field"], "kindCode": "technician", "code": "tech", "nameAr": "فني كاميرات", "authorityRank": 10, "allowsMultiple": true})["id"].(string)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	ali, aliTok := e.Staff("ali1", "علي")
	_, saraTok := e.Staff("sara1", "سارة")
	hr, hrTok := e.Staff("hr1", "الموارد البشرية")
	e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": ali, "positionId": p, "startDate": apptest.Day(0)})
	role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "letters", "nameAr": "الكتب", "actions": []string{"letters.decide"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": hr, "roleId": role, "scope": "global", "startDate": clock.Format(clock.Day(now)), "reason": "اختبار"})
	uh, _ := e.Staff("letunit", "منحة بنطاق وحدة")
	e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": uh, "roleId": role, "scope": "unit", "unitId": u["field"], "startDate": clock.Format(clock.Day(now)), "reason": "اختبار"})
	var owner string
	e.DB.QueryRow(`SELECT id FROM accounts WHERE is_owner`).Scan(&owner)
	notes := func(acc string) int {
		var n int
		e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND category = 'letter'`, acc).Scan(&n)
		return n
	}

	// ── ١ التقديم ──
	e.Expect(aliTok, 400, "POST", "/api/v1/me/letters", map[string]any{"subject": "إجازة", "body": "قصير"}, "TestRule_1_1_BodyMin")
	e.Expect(aliTok, 400, "POST", "/api/v1/me/letters", map[string]any{"subject": "إجازة", "body": "أطلب إجازة لمدة أسبوع", "addressedTo": "صديقي"}, "TestRule_1_1_AddresseeList")
	l1 := e.Must(aliTok, 201, "POST", "/api/v1/me/letters", map[string]any{"subject": "طلب تأييد استمرار بالخدمة", "body": "أرجو تزويدي بكتاب تأييد استمرار بالخدمة لغرض تقديمه للمصرف.", "addressedTo": "السيد مدير الموارد البشرية المحترم"})["id"].(string)
	if notes(uh) != 0 {
		t.Error("TestRule_1_2_GlobalDecidersOnly")
	}
	if notes(hr) != 1 || notes(owner) != 1 {
		t.Errorf("TestRule_1_2_DecidersNotified: %d %d", notes(hr), notes(owner))
	}
	mine := e.Must(aliTok, 200, "GET", "/api/v1/me/letters", nil)["list"].([]any)
	if m := mine[0].(map[string]any); m["jobTitle"] != "فني كاميرات" || m["code"] != "KT-00001" {
		t.Errorf("TestRule_1_3_HeaderJobTitle: %v", m)
	}
	l2 := e.Must(saraTok, 201, "POST", "/api/v1/me/letters", map[string]any{"subject": "طلب سلفة", "body": "أرجو الموافقة على سلفة لظرف عائلي طارئ."})["id"].(string)

	// ── ٢ الحسم ──
	e.Expect(aliTok, 404, "GET", "/api/v1/letters", nil, "الموظف ما يشوف الصندوق")
	e.Expect(hrTok, 400, "POST", "/api/v1/letters/"+l2+"/decide", map[string]any{"approve": false, "note": "لا"}, "TestRule_2_1_RejectNeedsReason")
	a0 := notes(ali)
	e.Must(hrTok, 200, "POST", "/api/v1/letters/"+l1+"/decide", map[string]any{"approve": true})
	if notes(ali) != a0+1 {
		t.Error("TestRule_2_1_EmployeeNotified")
	}
	e.Expect(hrTok, 400, "POST", "/api/v1/letters/"+l1+"/decide", map[string]any{"approve": false, "note": "غيرت رأيي"}, "TestRule_2_2_Final")
	e.Expect(saraTok, 404, "POST", "/api/v1/me/letters/"+l1+"/withdraw", nil, "يسحب كتاب غيره")
	e.Must(saraTok, 200, "POST", "/api/v1/me/letters/"+l2+"/withdraw", nil)
	if l := e.Must(hrTok, 200, "GET", "/api/v1/letters", nil)["list"].([]any); len(l) != 1 {
		t.Errorf("TestRule_2_InboxNoWithdrawn: %d", len(l))
	}
	// ما يحسم كتابه
	own := e.Must(hrTok, 201, "POST", "/api/v1/me/letters", map[string]any{"subject": "طلب نقل", "body": "أرجو نقلي إلى وحدة الحسابات لقربها من سكني."})["id"].(string)
	e.Expect(hrTok, 404, "POST", "/api/v1/letters/"+own+"/decide", map[string]any{"approve": true}, "TestRule_2_NotOwn")
	if _, err := e.DB.Exec(`UPDATE employee_letters SET body = 'غيّرته بعد الموافقة' WHERE id = $1`, l1); err == nil {
		t.Error("TestRule_2_2_Final: الموافق عليه تعدّل")
	}
}
