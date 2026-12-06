package org_test

import (
	"testing"
	"time"

	"alamani/internal/apptest"
)

// findPos يدور منصب بالرمز بشجرة.
func findPos(u map[string]any, code string) map[string]any {
	for _, p := range u["positions"].([]any) {
		if pm := p.(map[string]any); pm["code"] == code {
			return pm
		}
	}
	for _, c := range u["children"].([]any) {
		if p := findPos(c.(map[string]any), code); p != nil {
			return p
		}
	}
	return nil
}

// C24: التعيين برّا النطاق أو فوق الرتبة = 404 بنفس رد المنصب/التعيين اللي مو موجود، وينسجل رفض بالتدقيق.
func TestFix_C24_AssignDenialIs404AndAudited(t *testing.T) {
	e := apptest.Setup(t, nil)
	O := e.Owner
	u := e.Unit("ops", "acc")
	pos := func(unit, code string, rank int) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": u[unit], "kindCode": "unit_manager", "code": code, "nameAr": "منصب " + code, "authorityRank": rank})["id"].(string)
	}
	opsMgr, opsTech, accHead := pos("ops", "ops_mgr", 60), pos("ops", "ops_tech", 10), pos("acc", "acc_head", 50)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "assigner", "nameAr": "يعيّن", "actions": []string{"org.assign_position"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": opsMgr, "roleId": role, "scope": "unit"})
	mgr, mgrTok := e.Staff("ops", "مدير العمليات")
	tech, _ := e.Staff("tech", "فني")
	e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": mgr, "positionId": opsMgr, "startDate": apptest.Day(0)})
	accA := e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": tech, "positionId": accHead, "startDate": apptest.Day(0)})["id"].(string)

	body := func(p string) map[string]any {
		return map[string]any{"accountId": tech, "positionId": p, "type": "regular", "startDate": apptest.Day(0)}
	}
	cOut, out := e.Call(mgrTok, "POST", "/api/v1/org/assignments", body(accHead))
	cNone, none := e.Call(mgrTok, "POST", "/api/v1/org/assignments", body("00000000-0000-0000-0000-000000000000"))
	if cOut != 404 || cNone != 404 || out["error"] != none["error"] {
		t.Errorf("برّا النطاق %d %v — مو موجود %d %v (لازم نفس الرد)", cOut, out, cNone, none)
	}
	cOut, out = e.Call(mgrTok, "POST", "/api/v1/org/assignments/"+accA+"/end", map[string]string{"endDate": apptest.Day(0)})
	cNone, none = e.Call(mgrTok, "POST", "/api/v1/org/assignments/00000000-0000-0000-0000-000000000000/end", map[string]string{"endDate": apptest.Day(0)})
	if cOut != 404 || cNone != 404 || out["error"] != none["error"] {
		t.Errorf("إنهاء برّا النطاق %d %v — مو موجود %d %v", cOut, out, cNone, none)
	}
	e.Expect(mgrTok, 404, "POST", "/api/v1/org/assignments/"+accA+"/cancel", map[string]string{"reason": "تجربة الرفض"}, "إلغاء برّا النطاق")
	var n int
	e.DB.QueryRow(`SELECT count(*) FROM audit_log WHERE actor_id = $1 AND action = 'org.assign_position' AND outcome = 'denied'`, mgr).Scan(&n)
	if n != 3 {
		t.Errorf("الرفض لازم ينسجل بالتدقيق: %d (المتوقع 3)", n)
	}
	// بنطاقه يمشي
	e.Expect(mgrTok, 201, "POST", "/api/v1/org/assignments", body(opsTech), "بوحدته وبرتبة أقل")
}

// C40: حساب الماسك انوقف — الكرسي ما يطلع شاغر، الماسك يطلع «موقوف» بتعيينه، وينتهي فيتعيّن غيره.
func TestFix_C40_DeactivatedHolderStillShownAndEndable(t *testing.T) {
	e := apptest.Setup(t, nil)
	O := e.Owner
	u := e.Unit("qa")
	p := e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": u["qa"], "kindCode": "employee", "code": "qa_seat", "nameAr": "فاحص", "authorityRank": 10})["id"].(string)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	a, _ := e.Staff("newbie", "زيد")
	b, _ := e.Staff("second", "عمر")
	e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": a, "positionId": p, "startDate": apptest.Day(0)})
	e.Must(O, 200, "POST", "/api/v1/accounts/"+a+"/active", map[string]any{"active": false, "reason": "ترك الشغل"})

	seat := findPos(e.Must(O, 200, "GET", "/api/v1/org/tree", nil)["root"].(map[string]any), "qa_seat")
	hs := seat["holders"].([]any)
	if len(hs) != 1 || hs[0].(map[string]any)["inactive"] != true || hs[0].(map[string]any)["accountId"] != a {
		t.Fatalf("الماسك الموقوف لازم يطلع بعلامة: %v", hs)
	}
	// الموقوف ما يملك شي — التعيين الفعلي فاضي
	if gs, _ := e.Eng.Grants(t.Context(), a, ""); len(gs) != 0 {
		t.Errorf("الموقوف عنده منح: %v", gs)
	}
	asg := hs[0].(map[string]any)["assignmentId"].(string)
	e.Must(O, 200, "POST", "/api/v1/org/assignments/"+asg+"/end", map[string]string{"endDate": apptest.Day(0)})
	e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": b, "positionId": p, "startDate": apptest.Day(1)})
}

// C41: وحدة ومنصب انضافوا للهيكل الفعال بعد نسخ المسودة — وقت التفعيل ينضافون للمسودة وتعيينهم ينتقل (چان يختفون وينتهي).
func TestFix_C41_ActiveEditsAfterCloneCarriedIntoDraft(t *testing.T) {
	e := apptest.Setup(t, nil)
	O := e.Owner
	u := e.Unit("ops")
	e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": u["ops"], "kindCode": "employee", "code": "ops_emp", "nameAr": "موظف", "authorityRank": 10})
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	draft := e.Must(O, 201, "POST", "/api/v1/org/versions", map[string]string{"name": "هيكل 2", "cloneFrom": u["_version"]})["id"].(string)

	// بعد النسخ: وحدة ومنصب جداد بالفعال، وموظف بيه ودور منصب
	live := e.Must(O, 201, "POST", "/api/v1/org/units", map[string]any{"parentId": u["ops"], "typeCode": "team", "code": "qa_live_unit", "nameAr": "فريق جديد"})["id"].(string)
	sub := e.Must(O, 201, "POST", "/api/v1/org/units", map[string]any{"parentId": live, "typeCode": "team", "code": "qa_live_sub", "nameAr": "تحت الجديد"})["id"].(string)
	lp := e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": sub, "kindCode": "employee", "code": "qa_live_pos", "nameAr": "منصب جديد", "authorityRank": 10})["id"].(string)
	// نفس الرمز انضاف بالاثنين = ينربط مو يتكرر
	twinLive := e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": u["ops"], "kindCode": "employee", "code": "twin", "nameAr": "توأم", "authorityRank": 10})["id"].(string)
	dTree := e.Must(O, 200, "GET", "/api/v1/org/tree?version="+draft, nil)["root"].(map[string]any)
	dOps := dTree["children"].([]any)[0].(map[string]any)["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": dOps, "kindCode": "employee", "code": "twin", "nameAr": "توأم", "authorityRank": 10})
	a, aTok := e.Staff("newbie", "زيد")
	b, _ := e.Staff("twin", "عمر")
	e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": a, "positionId": lp, "startDate": apptest.Day(0)})
	e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": b, "positionId": twinLive, "startDate": apptest.Day(0)})
	role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "viewer", "nameAr": "يشوف", "actions": []string{"org.view"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": lp, "roleId": role, "scope": "unit"})

	tomorrow := func() time.Time { return time.Now().AddDate(0, 0, 1) }
	e.Org.Now, e.Eng.Now = tomorrow, tomorrow
	res := e.Must(O, 200, "POST", "/api/v1/org/versions/"+draft+"/activate", nil)
	if res["ended"].(float64) != 0 || res["removed"].(float64) != 0 || res["moved"].(float64) != 2 || res["synced"].(float64) != 3 {
		t.Errorf("التفعيل: %v (المتوقع: انتقل 2، انضاف 3، ما انتهى شي)", res)
	}
	root := e.Must(O, 200, "GET", "/api/v1/org/tree", nil)["root"].(map[string]any)
	np := findPos(root, "qa_live_pos")
	if np == nil || len(np["holders"].([]any)) != 1 || np["holders"].([]any)[0].(map[string]any)["accountId"] != a {
		t.Fatalf("المنصب المضاف بعد النسخ ما انتقل بماسكه: %v", np)
	}
	tw := findPos(root, "twin")
	if tw == nil || len(tw["holders"].([]any)) != 1 {
		t.Errorf("التوأم (نفس الرمز) ما انربط: %v", tw)
	}
	// ودور المنصب انتقل وياه (ActivateHooks)
	e.Expect(aTok, 200, "GET", "/api/v1/org/tree", nil, "دور المنصب المضاف بعد النسخ")
}
