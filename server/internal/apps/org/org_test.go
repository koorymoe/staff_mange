package org_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"alamani/internal/apps/accounts"
	"alamani/internal/apps/audit"
	"alamani/internal/apps/org"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/dbtest"
)

type env struct {
	t     *testing.T
	srv   http.Handler
	acc   *accounts.Service
	org   *org.Service
	owner string
	ownID string
}

func setup(t *testing.T) *env {
	conn := dbtest.Open(t)
	e := &env{t: t, acc: accounts.New(conn), org: org.New(conn)}
	rt := core.NewRouter(core.DenyAll{}, audit.Recorder{DB: conn})
	accounts.Mount(rt, e.acc)
	org.Mount(rt, e.org)
	e.srv = e.acc.Authenticate(rt)
	if _, err := e.acc.EnsureOwner(context.Background(), "boss", "المالك", "Strong-pass-2026"); err != nil {
		t.Fatal(err)
	}
	e.owner = e.login("boss", "Strong-pass-2026")
	_, me := e.do("GET", "/api/v1/me", e.owner, nil)
	e.ownID = me["id"].(string)
	return e
}

func (e *env) do(method, path, token string, body any) (int, map[string]any) {
	var buf bytes.Buffer
	if body != nil {
		json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	e.srv.ServeHTTP(w, req)
	var out map[string]any
	if json.Unmarshal(w.Body.Bytes(), &out) != nil {
		var arr []any
		json.Unmarshal(w.Body.Bytes(), &arr)
		out = map[string]any{"list": arr}
	}
	return w.Code, out
}

// must يتوقع كود معين، ويرجع الجسم.
func (e *env) must(want int, method, path string, body any) map[string]any {
	e.t.Helper()
	code, out := e.do(method, path, e.owner, body)
	if code != want {
		e.t.Fatalf("%s %s: %d (المتوقع %d) %v", method, path, code, want, out)
	}
	return out
}

func (e *env) login(u, p string) string {
	_, out := e.do("POST", "/api/v1/auth/login", "", map[string]string{"username": u, "password": p})
	return out["token"].(string)
}

func (e *env) staff(user, name string) string {
	a, err := e.acc.CreateStaff(context.Background(), core.Actor{Kind: core.Staff, ID: e.ownID, IsOwner: true},
		accounts.NewStaff{Username: user, DisplayName: name, Password: "Secret-pass-1"}, "")
	if err != nil {
		e.t.Fatal(err)
	}
	return a.ID
}

func day(offset int) string { return clock.Format(clock.Day(time.Now()).AddDate(0, 0, offset)) }

// holders يرجع أسماء الماسكين اليوم لمنصب بالشجرة.
func holders(root map[string]any, posCode string) []string {
	var out []string
	var walk func(u map[string]any)
	walk = func(u map[string]any) {
		for _, p := range u["positions"].([]any) {
			pm := p.(map[string]any)
			if pm["code"] == posCode {
				for _, h := range pm["holders"].([]any) {
					hm := h.(map[string]any)
					out = append(out, hm["displayName"].(string)+":"+hm["type"].(string))
				}
			}
		}
		for _, c := range u["children"].([]any) {
			walk(c.(map[string]any))
		}
	}
	walk(root)
	return out
}

func TestOrgLifecycle(t *testing.T) {
	e := setup(t)

	// ── بناء الهيكل الأول ──
	v1 := e.must(201, "POST", "/api/v1/org/versions", map[string]string{"name": "هيكل 2027", "rootName": "شركة الأماني"})
	if code, _ := e.do("POST", "/api/v1/org/versions", e.owner, map[string]string{"name": "ثانية"}); code != 400 {
		t.Errorf("مسودتين بنفس الوقت: %d", code)
	}
	tree := e.must(200, "GET", "/api/v1/org/tree?version="+v1["id"].(string), nil)
	root := tree["root"].(map[string]any)
	rootID := root["id"].(string)
	if root["typeCode"] != "company" || root["nameAr"] != "شركة الأماني" {
		t.Fatalf("الجذر: %v", root)
	}
	div := e.must(201, "POST", "/api/v1/org/units", map[string]any{"parentId": rootID, "typeCode": "division", "code": "maintenance", "nameAr": "إدارة الصيانة"})["id"].(string)
	unit := e.must(201, "POST", "/api/v1/org/units", map[string]any{"parentId": div, "typeCode": "unit", "code": "cameras", "nameAr": "وحدة الكاميرات"})["id"].(string)
	for _, bad := range []map[string]any{
		{"parentId": rootID, "typeCode": "company", "code": "x2", "nameAr": "شركة ثانية"},
		{"parentId": rootID, "typeCode": "division", "code": "maintenance", "nameAr": "مكرر"},
		{"parentId": rootID, "typeCode": "division", "code": "Bad Code", "nameAr": "رمز غلط"},
		{"parentId": rootID, "typeCode": "nope", "code": "nope", "nameAr": "نوع غلط"},
		{"parentId": rootID, "typeCode": "division", "code": "ok_code", "nameAr": "x"},
	} {
		if code, out := e.do("POST", "/api/v1/org/units", e.owner, bad); code != 400 {
			t.Errorf("وحدة غلط انقبلت %v: %d %v", bad, code, out)
		}
	}
	// ما تنحط الوحدة تحت بنتها
	if code, _ := e.do("PUT", "/api/v1/org/units/"+div, e.owner, map[string]any{"parentId": unit}); code != 400 {
		t.Errorf("دائرة بالشجرة انقبلت: %d", code)
	}

	mgr := e.must(201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": "unit_manager", "code": "cam_manager", "nameAr": "مدير وحدة الكاميرات", "authorityRank": 60})["id"].(string)
	tech := e.must(201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": "technician", "code": "cam_tech", "nameAr": "فني كاميرات", "authorityRank": 10, "allowsMultiple": true, "reportsTo": mgr})["id"].(string)
	if code, _ := e.do("POST", "/api/v1/org/positions", e.owner, map[string]any{"unitId": unit, "kindCode": "technician", "code": "x_rank", "nameAr": "رتبة غلط", "authorityRank": 500}); code != 400 {
		t.Errorf("رتبة 500 انقبلت: %d", code)
	}

	// التعيين بالمسودة ممنوع
	ali, sara, omar := e.staff("ali", "علي"), e.staff("sara", "سارة"), e.staff("omar", "عمر")
	if code, _ := e.do("POST", "/api/v1/org/assignments", e.owner, map[string]any{"accountId": ali, "positionId": mgr, "startDate": day(0)}); code != 400 {
		t.Errorf("تعيين بالمسودة: %d", code)
	}

	// ── التفعيل ──
	act := e.must(200, "POST", "/api/v1/org/versions/"+v1["id"].(string)+"/activate", nil)
	if act["version"].(map[string]any)["status"] != "active" {
		t.Fatalf("التفعيل: %v", act)
	}

	// ── التعيينات ──
	e.must(201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": ali, "positionId": mgr, "startDate": day(0)})
	bad := []map[string]any{
		{"accountId": sara, "positionId": mgr, "startDate": day(5)},                                       // المدير لشخص واحد
		{"accountId": e.ownID, "positionId": tech, "startDate": day(0)},                                   // يعيّن نفسه
		{"accountId": sara, "positionId": tech, "startDate": day(-1)},                                     // قبل تفعيل الهيكل
		{"accountId": sara, "positionId": tech, "startDate": day(3), "endDate": day(1)},                   // النهاية قبل البداية
		{"accountId": sara, "positionId": mgr, "type": "acting", "startDate": day(0)},                     // وكالة بلا نهاية
		{"accountId": sara, "positionId": tech, "type": "acting", "startDate": day(0), "endDate": day(3)}, // وكالة على منصب متعدد
		{"accountId": sara, "positionId": tech, "startDate": "1/12/2026"},                                 // صيغة تاريخ غلط
	}
	for _, b := range bad {
		if code, out := e.do("POST", "/api/v1/org/assignments", e.owner, b); code != 400 {
			t.Errorf("تعيين غلط انقبل %v: %d %v", b, code, out)
		}
	}
	e.must(201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": sara, "positionId": tech, "startDate": day(0)})
	omarTech := e.must(201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": omar, "positionId": tech, "startDate": day(0)})["id"].(string)
	if code, _ := e.do("POST", "/api/v1/org/assignments", e.owner, map[string]any{"accountId": omar, "positionId": tech, "startDate": day(2)}); code != 400 {
		t.Errorf("نفس الشخص بنفس الكرسي مرتين: %d", code)
	}

	tr := e.must(200, "GET", "/api/v1/org/tree", nil)["root"].(map[string]any)
	if h := holders(tr, "cam_manager"); len(h) != 1 || h[0] != "علي:regular" {
		t.Errorf("ماسك المدير: %v", h)
	}
	if h := holders(tr, "cam_tech"); len(h) != 2 {
		t.Errorf("الفنيين: %v", h)
	}

	// الوكالة توقف الأصلي مؤقتاً
	acting := e.must(201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": sara, "positionId": mgr, "type": "acting", "startDate": day(0), "endDate": day(7)})["id"].(string)
	tr = e.must(200, "GET", "/api/v1/org/tree", nil)["root"].(map[string]any)
	if h := holders(tr, "cam_manager"); len(h) != 1 || h[0] != "سارة:acting" {
		t.Errorf("وقت الوكالة الماسك لازم سارة بس: %v", h)
	}
	e.must(200, "POST", "/api/v1/org/assignments/"+acting+"/cancel", map[string]string{"reason": "انسجلت بالغلط"})
	tr = e.must(200, "GET", "/api/v1/org/tree", nil)["root"].(map[string]any)
	if h := holders(tr, "cam_manager"); len(h) != 1 || h[0] != "علي:regular" {
		t.Errorf("بعد إلغاء الوكالة: %v", h)
	}
	if code, _ := e.do("POST", "/api/v1/org/assignments/"+omarTech+"/cancel", e.owner, map[string]string{}); code != 400 {
		t.Errorf("إلغاء بلا سبب: %d", code)
	}

	// الموظف يشوف مناصبه، وما يشوف الهيكل ولا يعيّن (المحرك يرفض لحد ما ينبني authz)
	saraTok := e.login("sara", "Secret-pass-1")
	if code, out := e.do("GET", "/api/v1/me/positions", saraTok, nil); code != 200 || len(out["list"].([]any)) != 1 {
		t.Errorf("مناصبي: %d %v", code, out)
	}
	if code, _ := e.do("GET", "/api/v1/org/tree", saraTok, nil); code != 404 {
		t.Errorf("الموظف شاف الهيكل بلا صلاحية: %d", code)
	}

	// الإيقاف: ما يصير والمنصب بيه ناس، ولا الوحدة بيها مناصب
	if code, _ := e.do("POST", "/api/v1/org/positions/"+tech+"/active", e.owner, map[string]any{"active": false, "reason": "تجربة"}); code != 400 {
		t.Errorf("إيقاف منصب بيه ناس: %d", code)
	}
	if code, _ := e.do("POST", "/api/v1/org/units/"+unit+"/active", e.owner, map[string]any{"active": false, "reason": "تجربة"}); code != 400 {
		t.Errorf("إيقاف وحدة بيها مناصب: %d", code)
	}
	if code, _ := e.do("POST", "/api/v1/org/units/"+rootID+"/active", e.owner, map[string]any{"active": false, "reason": "تجربة"}); code != 400 {
		t.Errorf("إيقاف الشركة: %d", code)
	}
	// النقل بالهيكل الفعال ممنوع
	if code, _ := e.do("PUT", "/api/v1/org/units/"+unit, e.owner, map[string]any{"parentId": rootID}); code != 400 {
		t.Errorf("نقل وحدة بالهيكل الفعال: %d", code)
	}

	// ── نسخة جديدة: ننسخ، نشيل منصب الفني، ونفعّل باچر ──
	v2 := e.must(201, "POST", "/api/v1/org/versions", map[string]string{"name": "هيكل معدّل", "cloneFrom": v1["id"].(string)})
	tr2 := e.must(200, "GET", "/api/v1/org/tree?version="+v2["id"].(string), nil)["root"].(map[string]any)
	var techV2 string
	var walk func(u map[string]any)
	walk = func(u map[string]any) {
		for _, p := range u["positions"].([]any) {
			if pm := p.(map[string]any); pm["code"] == "cam_tech" {
				techV2 = pm["id"].(string)
				if pm["reportsTo"] == nil {
					t.Error("المسؤول ما انتقل بالنسخ")
				}
			}
		}
		for _, c := range u["children"].([]any) {
			walk(c.(map[string]any))
		}
	}
	walk(tr2)
	e.must(200, "POST", "/api/v1/org/positions/"+techV2+"/active", map[string]any{"active": false, "reason": "دمج الفنيين"})
	if code, _ := e.do("POST", "/api/v1/org/versions/"+v2["id"].(string)+"/activate", e.owner, nil); code != 400 {
		t.Errorf("تفعيلين بنفس اليوم: %d", code)
	}
	e.org.Now = func() time.Time { return time.Now().AddDate(0, 0, 1) }
	res := e.must(200, "POST", "/api/v1/org/versions/"+v2["id"].(string)+"/activate", nil)
	if res["moved"].(float64) != 1 || res["ended"].(float64) != 2 {
		t.Errorf("النقل: انتقل %v (المتوقع 1: المدير) وانتهى %v (المتوقع 2: الفنيين)", res["moved"], res["ended"])
	}
	tr = e.must(200, "GET", "/api/v1/org/tree", nil)["root"].(map[string]any)
	if h := holders(tr, "cam_manager"); len(h) != 1 || h[0] != "علي:regular" {
		t.Errorf("المدير بالهيكل الجديد: %v", h)
	}
	// القديمة مؤرشفة وما تتعدل
	if code, _ := e.do("PUT", "/api/v1/org/units/"+unit, e.owner, map[string]any{"nameAr": "اسم جديد"}); code != 400 {
		t.Errorf("تعديل بالمؤرشفة: %d", code)
	}
	// تاريخ المنصب يجمع النسختين
	var mgrV2 string
	walk = func(u map[string]any) {
		for _, p := range u["positions"].([]any) {
			if pm := p.(map[string]any); pm["code"] == "cam_manager" {
				mgrV2 = pm["id"].(string)
			}
		}
		for _, c := range u["children"].([]any) {
			walk(c.(map[string]any))
		}
	}
	walk(tr)
	if out := e.must(200, "GET", "/api/v1/org/positions/"+mgrV2+"/assignments", nil); len(out["list"].([]any)) != 3 {
		t.Errorf("تاريخ المنصب (الأصلي + الوكالة الملغاة + المنقول): %v", out["list"])
	}
}

func TestDBGuards(t *testing.T) {
	e := setup(t)
	v := e.must(201, "POST", "/api/v1/org/versions", map[string]string{"name": "هيكل"})
	root := e.must(200, "GET", "/api/v1/org/tree?version="+v["id"].(string), nil)["root"].(map[string]any)["id"].(string)
	db := e.acc.DB
	if _, err := db.Exec(`DELETE FROM org_units WHERE id = $1`, root); err == nil {
		t.Error("حذف وحدة!")
	}
	if _, err := db.Exec(`INSERT INTO org_units (version_id, type_code, code, name_ar) VALUES ($1, 'company', 'c2', 'شركة ثانية')`, v["id"]); err == nil {
		t.Error("جذرين بنفس الهيكل!")
	}
	if _, err := db.Exec(`INSERT INTO org_structure_versions (name, status, effective_from) VALUES ('ثانية', 'active', now())`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO org_structure_versions (name, status, effective_from) VALUES ('ثالثة', 'active', now())`); err == nil {
		t.Error("هيكلين فعالين!")
	}
}

func TestBlueprint(t *testing.T) {
	e := setup(t)
	res := e.must(201, "POST", "/api/v1/org/versions/blueprint", map[string]string{"name": "الهيكل الجديد"})
	if res["divisions"].(float64) != 8 || res["units"].(float64) != 15 || res["positions"].(float64) != 61 {
		t.Fatalf("العدد: %v", res)
	}
	vid := res["version"].(map[string]any)["id"].(string)
	// مسودة ثانية ممنوعة لحد ما تنطرح أو تتفعل
	if code, _ := e.do("POST", "/api/v1/org/versions/blueprint", e.owner, map[string]string{}); code != 400 {
		t.Errorf("مسودتين: %d", code)
	}
	root := e.must(200, "GET", "/api/v1/org/tree?version="+vid, nil)["root"].(map[string]any)
	// الشكل: تحت الشركة «الإدارة» و«IT» بس، والست الباقيات تحت «الإدارة»
	top := map[string]map[string]any{}
	for _, c := range root["children"].([]any) {
		cm := c.(map[string]any)
		top[cm["code"].(string)] = cm
	}
	if len(top) != 2 || top["admin"] == nil || top["it"] == nil {
		t.Fatalf("تحت الشركة: %v", top)
	}
	admin := top["admin"]
	var subDivs, adminUnits int
	for _, c := range admin["children"].([]any) {
		if c.(map[string]any)["typeCode"] == "division" {
			subDivs++
		} else {
			adminUnits++
		}
	}
	if subDivs != 6 || adminUnits != 3 {
		t.Errorf("تحت الإدارة: %d إدارة و%d وحدة (المتوقع 6 و3)", subDivs, adminUnits)
	}
	// مناصب الإدارة: مدير ونائب، والنائب يرجع للمدير
	ps := admin["positions"].([]any)
	if len(ps) != 2 {
		t.Fatalf("مناصب الإدارة: %v", ps)
	}
	mgr := ps[0].(map[string]any)
	if mgr["nameAr"] != "مدير الإدارة" || mgr["authorityRank"].(float64) != 90 || ps[1].(map[string]any)["reportsTo"] != mgr["id"] {
		t.Errorf("مدير الإدارة ونائبه: %v", ps)
	}
	// الطرح: يحتاج سبب، وبعده ما يتعدل، والبناء ينفتح من جديد
	if code, _ := e.do("POST", "/api/v1/org/versions/"+vid+"/discard", e.owner, map[string]string{}); code != 400 {
		t.Errorf("طرح بلا سبب: %d", code)
	}
	e.must(200, "POST", "/api/v1/org/versions/"+vid+"/discard", map[string]string{"reason": "تجربة"})
	if code, _ := e.do("POST", "/api/v1/org/units", e.owner, map[string]any{"parentId": root["id"], "typeCode": "division", "code": "x_new", "nameAr": "جديدة"}); code != 400 {
		t.Errorf("تعديل مسودة مطروحة: %d", code)
	}
	if code, _ := e.do("POST", "/api/v1/org/versions/"+vid+"/activate", e.owner, nil); code != 400 {
		t.Errorf("تفعيل مطروحة: %d", code)
	}
	v2 := e.must(201, "POST", "/api/v1/org/versions/blueprint", map[string]string{})["version"].(map[string]any)["id"].(string)
	e.must(200, "POST", "/api/v1/org/versions/"+v2+"/activate", nil)
	// تعيين بمنصب من الهيكل الجديد
	ali := e.staff("ali", "علي")
	tree := e.must(200, "GET", "/api/v1/org/tree", nil)["root"].(map[string]any)
	if h := holders(tree, "ops_bookings_member"); h != nil {
		t.Errorf("شاغر لازم: %v", h)
	}
	var member string
	var find func(u map[string]any)
	find = func(u map[string]any) {
		for _, p := range u["positions"].([]any) {
			if pm := p.(map[string]any); pm["code"] == "ops_bookings_member" {
				member = pm["id"].(string)
			}
		}
		for _, c := range u["children"].([]any) {
			find(c.(map[string]any))
		}
	}
	find(tree)
	e.must(201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": ali, "positionId": member, "startDate": day(0)})
}
