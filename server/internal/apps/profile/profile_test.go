package profile_test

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
	"alamani/internal/apps/authz"
	"alamani/internal/apps/geo"
	"alamani/internal/apps/org"
	"alamani/internal/apps/profile"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/dbtest"
)

type env struct {
	t     *testing.T
	srv   http.Handler
	acc   *accounts.Service
	owner string
	ownID string
}

func setup(t *testing.T) *env {
	conn := dbtest.Open(t)
	e := &env{t: t, acc: accounts.New(conn)}
	eng := authz.NewEngine(conn)
	o := org.New(conn)
	o.Guard = eng
	rt := core.NewRouter(eng, audit.Recorder{DB: conn})
	accounts.Mount(rt, e.acc)
	org.Mount(rt, o)
	authz.Mount(rt, authz.New(conn, eng))
	geo.Mount(rt, &geo.Service{DB: conn})
	profile.Mount(rt, profile.New(conn, eng))
	e.srv = e.acc.Authenticate(rt)
	e.acc.EnsureOwner(context.Background(), "boss", "المالك", "Strong-pass-2026")
	e.owner = e.login("boss", "Strong-pass-2026")
	_, me := e.call(e.owner, "GET", "/api/v1/me", nil)
	e.ownID = me["id"].(string)
	return e
}

func (e *env) call(tok, method, path string, body any) (int, map[string]any) {
	var buf bytes.Buffer
	if body != nil {
		json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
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

func (e *env) must(tok string, want int, method, path string, body any) map[string]any {
	e.t.Helper()
	code, out := e.call(tok, method, path, body)
	if code != want {
		e.t.Fatalf("%s %s: %d (المتوقع %d) %v", method, path, code, want, out)
	}
	return out
}

func (e *env) expect(tok string, want int, method, path string, body any, why string) {
	e.t.Helper()
	if code, out := e.call(tok, method, path, body); code != want {
		e.t.Errorf("%s: %d (المتوقع %d) %v", why, code, want, out)
	}
}

func (e *env) login(u, p string) string {
	_, out := e.call("", "POST", "/api/v1/auth/login", map[string]string{"username": u, "password": p})
	return out["token"].(string)
}

func (e *env) staff(user, name string) (string, string) {
	a, err := e.acc.CreateStaff(context.Background(), core.Actor{Kind: core.Staff, ID: e.ownID, IsOwner: true},
		accounts.NewStaff{Username: user, DisplayName: name, Password: "Secret-pass-1"}, "")
	if err != nil {
		e.t.Fatal(err)
	}
	return a.ID, e.login(user, "Secret-pass-1")
}

func TestGeo(t *testing.T) {
	e := setup(t)
	_, tok := e.staff("ali", "علي")
	govs := e.must(tok, 200, "GET", "/api/v1/geo/divisions", nil)["list"].([]any)
	if len(govs) != 18 {
		t.Fatalf("المحافظات %d (المتوقع 18)", len(govs))
	}
	if n := len(e.must(tok, 200, "GET", "/api/v1/geo/divisions?parent=IQG08", nil)["list"].([]any)); n == 0 {
		t.Error("أقضية بغداد فاضية")
	}
	var dists, subs int
	db := e.acc.DB
	db.QueryRow(`SELECT count(*) FROM geo_divisions WHERE level = 1`).Scan(&dists)
	db.QueryRow(`SELECT count(*) FROM geo_divisions WHERE level = 2`).Scan(&subs)
	if dists != 101 || subs != 294 {
		t.Errorf("الأقضية %d والنواحي %d (المتوقع 101 و294 — حسب المصدر الرسمي)", dists, subs)
	}
	// بلا دخول ممنوع (مو عامة)
	e.expect("", 401, "GET", "/api/v1/geo/divisions", nil, "المناطق بلا دخول")
	// المنطقة: الموظف العادي ما يضيف، والمالك يضيف تحت قضاء بس
	e.expect(tok, 404, "POST", "/api/v1/geo/localities", map[string]string{"divisionCode": "IQG08Q01", "nameAr": "المنصور"}, "موظف يضيف منطقة")
	e.expect(e.owner, 400, "POST", "/api/v1/geo/localities", map[string]string{"divisionCode": "IQG08", "nameAr": "المنصور"}, "منطقة تحت محافظة")
	e.must(e.owner, 201, "POST", "/api/v1/geo/localities", map[string]string{"divisionCode": "IQG08Q01", "nameAr": "المنصور"})
	e.expect(e.owner, 400, "POST", "/api/v1/geo/localities", map[string]string{"divisionCode": "IQG08Q01", "nameAr": "المنصور"}, "منطقة مكررة")
	if _, err := db.Exec(`DELETE FROM geo_divisions WHERE code = 'IQG08'`); err == nil {
		t.Error("انحذفت بغداد!")
	}
}

func TestProfileAndMenu(t *testing.T) {
	e := setup(t)
	O := e.owner
	ali, aliTok := e.staff("ali", "علي")
	sara, saraTok := e.staff("sara", "سارة")

	// ملفي: ينفتح أول مرة بالاسم الظاهر
	p := e.must(aliTok, 200, "GET", "/api/v1/me/profile", nil)
	if p["fullName"] != "علي" || p["theme"] != "system" {
		t.Fatalf("ملفي: %v", p)
	}
	// تعديل ملفي: الطوارئ والعنوان والوضع
	p = e.must(aliTok, 200, "PUT", "/api/v1/me/profile", map[string]any{
		"emergencyName": "أبو علي", "emergencyPhone": "+964 780 000 1111",
		"address": map[string]string{"governorateCode": "IQG08", "districtCode": "IQG08Q01", "text": " قرب  الجامع "},
		"theme":   "dark"})
	if p["emergencyPhone"] != "07800001111" || p["districtCode"] != "IQG08Q01" || p["theme"] != "dark" || p["addressText"] != "قرب الجامع" {
		t.Fatalf("بعد التعديل: %v", p)
	}
	bad := []map[string]any{
		{"emergencyName": "أبو علي"}, // بلا رقم
		{"emergencyName": "أبو علي", "emergencyPhone": "123"},
		{"address": map[string]string{"governorateCode": "IQG08", "districtCode": "IQG02Q01"}}, // قضاء من البصرة ويا بغداد
		{"address": map[string]string{"districtCode": "IQG08Q01"}},                             // قضاء بلا محافظة
		{"theme": "pink"},
		{"fullName": "اسم جديد"}, // الاسم ما يتعدل من ملفي (حقل مو معروف هنا)
	}
	for _, b := range bad {
		e.expect(aliTok, 400, "PUT", "/api/v1/me/profile", b, "تعديل غلط بملفي")
	}

	// ملف غيري: يحتاج صلاحية بنطاق
	e.expect(aliTok, 404, "GET", "/api/v1/profiles/"+sara, nil, "علي يشوف ملف سارة بلا صلاحية")
	// نبني وحدة ونخلي علي مدير بيها ويا دور «يشوف ويعدل الملفات» على وحدته
	v := e.must(O, 201, "POST", "/api/v1/org/versions", map[string]string{"name": "هيكل"})
	root := e.must(O, 200, "GET", "/api/v1/org/tree?version="+v["id"].(string), nil)["root"].(map[string]any)["id"].(string)
	unit := e.must(O, 201, "POST", "/api/v1/org/units", map[string]any{"parentId": root, "typeCode": "unit", "code": "cam", "nameAr": "الكاميرات"})["id"].(string)
	other := e.must(O, 201, "POST", "/api/v1/org/units", map[string]any{"parentId": root, "typeCode": "unit", "code": "gps", "nameAr": "الجي بي اس"})["id"].(string)
	mgr := e.must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": "unit_manager", "code": "cam_mgr", "nameAr": "مدير", "authorityRank": 60})["id"].(string)
	tech := e.must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": "technician", "code": "cam_tech", "nameAr": "فني", "authorityRank": 10, "allowsMultiple": true})["id"].(string)
	gtech := e.must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": other, "kindCode": "technician", "code": "gps_tech", "nameAr": "فني", "authorityRank": 10, "allowsMultiple": true})["id"].(string)
	e.must(O, 200, "POST", "/api/v1/org/versions/"+v["id"].(string)+"/activate", nil)
	role := e.must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "hr_unit", "nameAr": "ملفات الوحدة", "actions": []string{"profile.view", "profile.manage"}})["id"].(string)
	e.must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": mgr, "roleId": role, "scope": "unit"})
	today := clock.Format(clock.Day(time.Now()))
	omar, _ := e.staff("omar", "عمر")
	e.must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": ali, "positionId": mgr, "startDate": today})
	e.must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": sara, "positionId": tech, "startDate": today})
	e.must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": omar, "positionId": gtech, "startDate": today})

	// علي يشوف ويعدّل سارة (بوحدته)، وما يشوف عمر (وحدة ثانية)، وما يعدّل نفسه من هنا
	e.expect(aliTok, 200, "GET", "/api/v1/profiles/"+sara, nil, "علي يشوف سارة")
	e.expect(aliTok, 404, "GET", "/api/v1/profiles/"+omar, nil, "علي يشوف عمر برّا وحدته")
	e.expect(aliTok, 400, "PUT", "/api/v1/profiles/"+ali, map[string]any{"fullName": "علي الكبير"}, "علي يعدّل اسمه")
	sp := e.must(aliTok, 200, "PUT", "/api/v1/profiles/"+sara, map[string]any{"fullName": "سارة أحمد محمد", "gender": "female", "birthDate": "1995-04-12"})
	if sp["fullName"] != "سارة أحمد محمد" || sp["birthDate"] != "1995-04-12" {
		t.Errorf("تعديل ملف سارة: %v", sp)
	}
	e.expect(aliTok, 400, "PUT", "/api/v1/profiles/"+sara, map[string]any{"birthDate": clock.Format(time.Now().AddDate(-10, 0, 0))}, "عمر 10 سنين")
	e.expect(aliTok, 400, "PUT", "/api/v1/profiles/"+sara, map[string]any{"gender": "x"}, "جنس غلط")

	// القائمة الدائرية: سارة (فني بلا أدوار) تشوف أشياءها بس، والترتيب ثابت
	keys := func(tok string) []string {
		var out []string
		for _, m := range e.must(tok, 200, "GET", "/api/v1/me/menu", nil)["list"].([]any) {
			out = append(out, m.(map[string]any)["key"].(string))
		}
		return out
	}
	want := []string{"profile", "positions", "capabilities", "password", "theme", "logout"}
	if got := keys(saraTok); len(got) != len(want) {
		t.Errorf("قائمة سارة: %v", got)
	} else {
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("ترتيب القائمة: %v", got)
				break
			}
		}
	}
	// السجل
	var n int
	e.acc.DB.QueryRow(`SELECT count(*) FROM audit_log WHERE target_type = 'profile'`).Scan(&n)
	if n < 2 {
		t.Errorf("تعديلات الملفات ما انسجلت: %d", n)
	}
}
