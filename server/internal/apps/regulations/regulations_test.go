package regulations_test

import (
	"strings"
	"testing"
	"time"

	"alamani/internal/apps/regulations"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// rules/REGULATIONS.md — لائحة العمل.
func TestRegulations(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) { regulations.Mount(rt, regulations.New(e.DB)) })
	O := e.Owner
	_, aliTok := e.Staff("ali1", "علي")
	_, saraTok := e.Staff("sara1", "سارة")
	hr, hrTok := e.Staff("hr1", "الإدارة")
	role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "regs", "nameAr": "اللائحة", "actions": []string{"regulations.manage"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": hr, "roleId": role, "scope": "global", "startDate": clock.Format(clock.Day(time.Now())), "reason": "اختبار"})
	mine := func(tok string) map[string]any { return e.Must(tok, 200, "GET", "/api/v1/me/regulations", nil) }

	// ── ١ النص الرسمي: خمس مواد بعشرين فقرة، والسادسة مطفية ──
	v := mine(aliTok)
	arts := v["articles"].([]any)
	n := 0
	for _, a := range arts {
		n += len(a.(map[string]any)["clauses"].([]any))
	}
	if len(arts) != 5 || n != 20 || v["accepted"] != false {
		t.Fatalf("TestRule_1_1_OfficialText: %d مواد، %d فقرة", len(arts), n)
	}
	first := arts[0].(map[string]any)["clauses"].([]any)[0].(map[string]any)
	if !strings.HasPrefix(first["content"].(string), "م1/ف1 — التراتب الإداري") {
		t.Errorf("TestRule_1_1_DazaiWording: %v", first["content"])
	}

	// ── ١.٣ الموافقة على النص اللي قراه بالضبط ──
	e.Expect(aliTok, 400, "POST", "/api/v1/me/regulations/accept", map[string]any{"hash": strings.Repeat("0", 64)}, "TestRule_1_3_ExactText")
	e.Must(aliTok, 200, "POST", "/api/v1/me/regulations/accept", map[string]any{"hash": v["hash"]})
	if mine(aliTok)["accepted"] != true || mine(saraTok)["accepted"] != false {
		t.Error("TestRule_1_3_PerEmployee")
	}

	// ── ٢ تعديل الإدارة بسبب ← الكل يوافق من جديد ──
	e.Expect(aliTok, 404, "GET", "/api/v1/regulations", nil, "الموظف ما يعدّل")
	cid := first["id"].(string)
	e.Expect(hrTok, 400, "PUT", "/api/v1/regulations/clauses/"+cid, map[string]any{"title": "التراتب", "content": "نص جديد للفقرة الأولى"}, "TestRule_2_1_Reason")
	e.Must(hrTok, 200, "PUT", "/api/v1/regulations/clauses/"+cid, map[string]any{"title": "التراتب الإداري", "content": "م1/ف1 — نص معدّل للتجربة", "reason": "تصحيح لغوي"})
	if mine(aliTok)["accepted"] != false {
		t.Error("TestRule_2_1_EditNeedsNewAcceptance")
	}
	e.Expect(aliTok, 400, "POST", "/api/v1/me/regulations/accept", map[string]any{"hash": v["hash"]}, "TestRule_1_3_OldHashRejected")

	// ── ٢.٢ تفعيل المادة السادسة (المالك/الإدارة) ← تطلع للكل ──
	e.Expect(hrTok, 400, "POST", "/api/v1/regulations/article/6/active", map[string]any{"active": true, "reason": "قرار المالك"}, "TestRule_NoFines_Article")
	var fine string
	e.DB.QueryRow(`SELECT id FROM regulation_clauses WHERE article_no = 6 AND clause_no = 2`).Scan(&fine)
	e.Must(hrTok, 200, "POST", "/api/v1/regulations/clause/"+fine+"/active", map[string]any{"active": false, "reason": "ماكو غرامات"})
	e.Must(hrTok, 200, "POST", "/api/v1/regulations/article/6/active", map[string]any{"active": true, "reason": "قرار المالك"})
	e.Expect(hrTok, 400, "PUT", "/api/v1/regulations/clauses/"+cid, map[string]any{"title": "الغرامات", "content": "تُفرض غرامة على المتأخر", "reason": "تجربة"}, "TestRule_NoFines_Edit")
	if a := mine(saraTok)["articles"].([]any); len(a) != 6 {
		t.Errorf("TestRule_2_2_Article6: %d", len(a))
	}
	s := e.Must(hrTok, 200, "GET", "/api/v1/regulations/signers", nil)["list"].([]any)
	for _, x := range s {
		if x.(map[string]any)["acceptedAt"] != nil {
			t.Errorf("TestRule_2_3_SignersCurrentText: %v", x)
		}
	}
	if _, err := e.DB.Exec(`DELETE FROM regulation_acceptances`); err == nil {
		t.Error("الموافقة ما تنشال")
	}
}
