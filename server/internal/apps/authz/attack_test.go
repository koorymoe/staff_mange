package authz_test

import (
	"testing"

	"alamani/internal/apptest"
)

// capsOf صلاحيات حساب: الفعل ← نطاقاته.
func capsOf(e *apptest.Env, tok string) map[string]string {
	out := map[string]string{}
	for _, c := range e.Must(tok, 200, "GET", "/api/v1/me/capabilities", nil)["list"].([]any) {
		cm := c.(map[string]any)
		s := ""
		for _, x := range cm["scopes"].([]any) {
			s += x.(string) + " "
		}
		out[cm["action"].(string)] = s
	}
	return out
}

// منصب فني بوحدة cam بهيكل فعال، وموظف ماسكه.
func techSeat(e *apptest.Env) (unit, pos, acc, tok string) {
	O := e.Owner
	u := e.Unit("cam")
	pos = e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": u["cam"], "kindCode": "technician", "code": "tech", "nameAr": "فني", "authorityRank": 10, "allowsMultiple": true})["id"].(string)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	acc, tok = e.Staff("omar", "عمر")
	e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": pos, "startDate": apptest.Day(0)})
	return u["cam"], pos, acc, tok
}

// C39: فعل «الشركة كلها بس» بدور منصب أو منحة وحدة ما يطلع بالقدرات ولا بالمعاينة — الواجهة ما تبين صفحة كلها 404.
func TestFix_C39_GlobalOnlyNotListedUnlessGlobalGrant(t *testing.T) {
	e := apptest.Setup(t, nil)
	O := e.Owner
	unit, pos, acc, tok := techSeat(e)
	r := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "qa_globalonly", "nameAr": "قائمة الحسابات", "actions": []string{"accounts.list"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": pos, "roleId": r, "scope": "unit"})
	e.Expect(tok, 404, "GET", "/api/v1/accounts", nil, "المسار نفسه مرفوض")
	if c := capsOf(e, tok); c["accounts.list"] != "" {
		t.Errorf("قائمة الحسابات بالقدرات وهي مرفوضة (بدور منصب): %v", c)
	}
	prev := e.Must(O, 200, "GET", "/api/v1/authz/accounts/"+acc+"/capabilities", nil)["list"].([]any)
	for _, c := range prev {
		if c.(map[string]any)["action"] == "accounts.list" {
			t.Errorf("المعاينة تگول عنده قائمة الحسابات: %v", c)
		}
	}
	// منحة مباشرة بنطاق وحدة: نفس الشي
	audit := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "qa_audit", "nameAr": "السجل", "actions": []string{"audit.view"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": acc, "roleId": audit, "scope": "unit", "unitId": unit, "startDate": apptest.Day(0), "reason": "تجربة"})
	if c := capsOf(e, tok); c["audit.view"] != "" {
		t.Errorf("السجل بالقدرات بمنحة وحدة: %v", c)
	}
	// المنحة العامة تعطيه — ويطلع
	e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": acc, "roleId": r, "scope": "global", "startDate": apptest.Day(0), "reason": "تجربة"})
	e.Expect(tok, 200, "GET", "/api/v1/accounts", nil, "بالمنحة العامة")
	if c := capsOf(e, tok); c["accounts.list"] != "global " {
		t.Errorf("بالمنحة العامة لازم يطلع «global» بس: %v", c)
	}
	// الدور يبين شنو بيه «الشركة كلها بس» (الشاشة تنبه قبل الحفظ)
	for _, x := range e.Must(O, 200, "GET", "/api/v1/authz/roles", nil)["list"].([]any) {
		if rm := x.(map[string]any); rm["id"] == r && len(rm["globalOnly"].([]any)) != 1 {
			t.Errorf("الدور ما يبين globalOnly: %v", rm)
		}
	}
}

// C23: منحة «شغله هو» لفعل يفتح الشركة كلها چانت تعطي الشركة كلها بصمت. هسه ما تعطي شي،
// ومنحة الوحدة له تنعرض «الشركة كلها» (هذا اللي يصير فعلاً) — والكتالوج يعلّم الفعل.
func TestFix_C23_SelfScopeNeverGivesCompanyWide(t *testing.T) {
	e := apptest.Setup(t, nil)
	O := e.Owner
	_, pos, _, tok := techSeat(e)
	r := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "qa_map", "nameAr": "خريطة", "actions": []string{"org.view"}})["id"].(string)
	pr := e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": pos, "roleId": r, "scope": "self"})["id"].(string)
	e.Expect(tok, 404, "GET", "/api/v1/org/tree", nil, "«شغله هو» على فعل للشركة كلها")
	if c := capsOf(e, tok); c["org.view"] != "" {
		t.Errorf("القدرات تبين org.view بنطاق شغله هو: %v", c)
	}
	e.Must(O, 200, "POST", "/api/v1/authz/position-roles/"+pr+"/withdraw", map[string]string{"reason": "تجربة"})
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": pos, "roleId": r, "scope": "unit"})
	e.Expect(tok, 200, "GET", "/api/v1/org/tree", nil, "بنطاق الوحدة")
	if c := capsOf(e, tok); c["org.view"] != "global " {
		t.Errorf("فعل بلا وحدة لازم ينعرض «الشركة كلها» مو النطاق المكتوب: %v", c)
	}
	found := false
	for _, a := range e.Must(O, 200, "GET", "/api/v1/authz/actions", nil)["list"].([]any) {
		if am := a.(map[string]any); am["code"] == "org.view" {
			found = am["companyWide"] == true && am["unscoped"] != ""
		}
	}
	if !found {
		t.Error("الكتالوج ما يعلّم org.view إنه يفتح الشركة كلها")
	}
}

// L33: سحب رمز مو موجود بالكتالوج ينرفض (چان ينكتب سطر خربان بالجدول).
func TestFix_L33_UnknownActionRefusedOnRevoke(t *testing.T) {
	e := apptest.Setup(t, nil)
	O := e.Owner
	r := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "qa_r", "nameAr": "دور", "actions": []string{"org.view"}})["id"].(string)
	e.Expect(O, 400, "POST", "/api/v1/authz/roles/"+r+"/permissions", map[string]any{"action": "zzz.unknown", "granted": false}, "سحب رمز مو موجود")
	var n int
	e.DB.QueryRow(`SELECT count(*) FROM authz_role_permissions WHERE action = 'zzz.unknown'`).Scan(&n)
	if n != 0 {
		t.Errorf("انكتب سطر للرمز الخربان: %d", n)
	}
	e.Expect(O, 200, "POST", "/api/v1/authz/roles/"+r+"/permissions", map[string]any{"action": "org.view", "granted": false}, "سحب رمز صحيح")
}
