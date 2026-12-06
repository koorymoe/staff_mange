package authz_test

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
	eng   *authz.Engine
	owner string
	ownID string
}

func setup(t *testing.T) *env {
	conn := dbtest.Open(t)
	e := &env{t: t, acc: accounts.New(conn), org: org.New(conn), eng: authz.NewEngine(conn)}
	e.org.Guard = e.eng
	rt := core.NewRouter(e.eng, audit.Recorder{DB: conn})
	accounts.Mount(rt, e.acc)
	org.Mount(rt, e.org)
	authz.Mount(rt, authz.New(conn, e.eng))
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
		e.t.Errorf("%s: %s %s = %d (المتوقع %d) %v", why, method, path, code, want, out)
	}
}

func (e *env) login(u, p string) string {
	_, out := e.call("", "POST", "/api/v1/auth/login", map[string]string{"username": u, "password": p})
	return out["token"].(string)
}

func (e *env) staff(user, name string) (id, tok string) {
	a, err := e.acc.CreateStaff(context.Background(), core.Actor{Kind: core.Staff, ID: e.ownID, IsOwner: true},
		accounts.NewStaff{Username: user, DisplayName: name, Password: "Secret-pass-1"}, "")
	if err != nil {
		e.t.Fatal(err)
	}
	return a.ID, e.login(user, "Secret-pass-1")
}

func day(off int) string { return clock.Format(clock.Day(time.Now()).AddDate(0, 0, off)) }

func caps(out map[string]any) map[string]string {
	m := map[string]string{}
	for _, c := range out["list"].([]any) {
		cm := c.(map[string]any)
		s := ""
		for _, x := range cm["scopes"].([]any) {
			s += x.(string) + " "
		}
		m[cm["action"].(string)] = s
	}
	return m
}

func TestEngineScenario(t *testing.T) {
	e := setup(t)
	O := e.owner

	// ── الهيكل: الشركة ← إدارة الصيانة ← (وحدة الكاميرات، وحدة الجي بي اس) ──
	v := e.must(O, 201, "POST", "/api/v1/org/versions", map[string]string{"name": "هيكل"})
	root := e.must(O, 200, "GET", "/api/v1/org/tree?version="+v["id"].(string), nil)["root"].(map[string]any)["id"].(string)
	div := e.must(O, 201, "POST", "/api/v1/org/units", map[string]any{"parentId": root, "typeCode": "division", "code": "maint", "nameAr": "إدارة الصيانة"})["id"].(string)
	cam := e.must(O, 201, "POST", "/api/v1/org/units", map[string]any{"parentId": div, "typeCode": "unit", "code": "cam", "nameAr": "الكاميرات"})["id"].(string)
	gps := e.must(O, 201, "POST", "/api/v1/org/units", map[string]any{"parentId": div, "typeCode": "unit", "code": "gps", "nameAr": "الجي بي اس"})["id"].(string)
	pos := func(unit, kind, code string, rank int, multi bool) string {
		return e.must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": rank, "allowsMultiple": multi})["id"].(string)
	}
	divMgr := pos(div, "division_manager", "div_mgr", 80, false)
	camMgr := pos(cam, "unit_manager", "cam_mgr", 60, false)
	camDeputy := pos(cam, "unit_manager", "cam_deputy", 70, false)
	camTech := pos(cam, "technician", "cam_tech", 10, true)
	gpsTech := pos(gps, "technician", "gps_tech", 10, true)
	e.must(O, 200, "POST", "/api/v1/org/versions/"+v["id"].(string)+"/activate", nil)

	// ── الأدوار ──
	e.expect(O, 400, "POST", "/api/v1/authz/roles", map[string]any{"code": "bad", "nameAr": "سيء", "actions": []string{"authz.manage"}}, "دور بيه صلاحية المالك")
	e.expect(O, 400, "POST", "/api/v1/authz/roles", map[string]any{"code": "bad2", "nameAr": "سيء", "actions": []string{"accounts.me"}}, "دور بيه «سجلاته هو»")
	e.expect(O, 400, "POST", "/api/v1/authz/roles", map[string]any{"code": "bad3", "nameAr": "سيء", "actions": []string{"no.such"}}, "دور بيه فعل مو موجود")
	supervisor := e.must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "supervisor", "nameAr": "مشرف", "actions": []string{"org.view", "org.view_history", "org.assign_position", "accounts.list"}})["id"].(string)
	reader := e.must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "hr_reader", "nameAr": "قارئ حسابات", "actions": []string{"accounts.list"}})["id"].(string)

	// كل «مدير وحدة» ياخذ المشرف على وحدته وما تحتها، ومدير الإدارة نفس الشي
	e.expect(O, 400, "POST", "/api/v1/authz/position-roles", map[string]any{"kindCode": "unit_manager", "roleId": supervisor, "scope": "global"}, "منصب بنطاق الشركة كلها")
	kindRole := e.must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"kindCode": "unit_manager", "roleId": supervisor, "scope": "subtree"})["id"].(string)
	e.must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": divMgr, "roleId": supervisor, "scope": "subtree"})
	e.expect(O, 400, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": divMgr, "roleId": supervisor, "scope": "unit"}, "نفس الدور لنفس المنصب مرتين")

	// ── الناس ──
	ali, aliTok := e.staff("ali", "علي")     // مدير الكاميرات
	sara, saraTok := e.staff("sara", "سارة") // مدير الإدارة
	omar, _ := e.staff("omar", "عمر")
	nour, nourTok := e.staff("nour", "نور") // بلا منصب
	e.must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": ali, "positionId": camMgr, "startDate": day(0)})
	e.must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": sara, "positionId": divMgr, "startDate": day(0)})

	// علي: يشوف الهيكل، بس قائمة الحسابات تحتاج «الشركة كلها» = 404
	e.expect(aliTok, 200, "GET", "/api/v1/org/tree", nil, "علي يشوف الهيكل")
	e.expect(aliTok, 404, "GET", "/api/v1/accounts", nil, "قائمة الحسابات بنطاق وحدة")
	c := caps(e.must(aliTok, 200, "GET", "/api/v1/me/capabilities", nil))
	if c["org.assign_position"] != "subtree " || c["accounts.me"] != "self " {
		t.Errorf("صلاحيات علي: %v", c)
	}
	if _, has := c["authz.manage"]; has {
		t.Error("علي عنده إدارة الصلاحيات!")
	}

	// علي يعيّن بوحدته وبرتبة أقل — ومرفوض برّا وحدته أو بأعلى من رتبته
	e.expect(aliTok, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": omar, "positionId": camTech, "startDate": day(0)}, "علي يعيّن فني بوحدته")
	// مراجعة الهجوم C24: الرفض 404 مثل المنصب اللي مو موجود (چان 400 برسالة صلاحية)
	e.expect(aliTok, 404, "POST", "/api/v1/org/assignments", map[string]any{"accountId": nour, "positionId": gpsTech, "startDate": day(0)}, "علي برّا وحدته")
	e.expect(aliTok, 404, "POST", "/api/v1/org/assignments", map[string]any{"accountId": nour, "positionId": camDeputy, "startDate": day(0)}, "علي برتبة أعلى من رتبته")
	// سارة (الإدارة وما تحتها) تعيّن بالجي بي اس
	e.expect(saraTok, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": nour, "positionId": gpsTech, "startDate": day(0)}, "سارة بالجي بي اس")
	// (لوفي 12-02) تاريخ المنصب بنطاق وحدته: علي يشوف الكاميرات بس، وسارة الإدارة كلها
	e.expect(aliTok, 200, "GET", "/api/v1/org/positions/"+camTech+"/assignments", nil, "علي يشوف تاريخ منصب بوحدته")
	e.expect(aliTok, 404, "GET", "/api/v1/org/positions/"+gpsTech+"/assignments", nil, "علي يشوف تاريخ منصب برّا وحدته")
	e.expect(saraTok, 200, "GET", "/api/v1/org/positions/"+gpsTech+"/assignments", nil, "سارة تشوف تاريخ الجي بي اس")
	e.expect(nourTok, 404, "GET", "/api/v1/org/positions/"+camTech+"/assignments", nil, "نور بلا صلاحية")
	// ماحد يدير الصلاحيات غير المالك، حتى لو عنده كلشي ثاني
	e.expect(saraTok, 404, "GET", "/api/v1/authz/roles", nil, "سارة تفتح الأدوار")
	e.expect(saraTok, 404, "POST", "/api/v1/authz/grants", map[string]any{}, "سارة تمنح")

	// نور: فني بس (ماكو دور لنوع الفني) = ما تشوف الهيكل
	e.expect(nourTok, 404, "GET", "/api/v1/org/tree", nil, "نور تشوف الهيكل")

	// ── منحة مباشرة (استثناء): بسبب وتاريخ، وتنسحب ──
	e.expect(O, 400, "POST", "/api/v1/authz/grants", map[string]any{"accountId": nour, "roleId": reader, "scope": "global", "startDate": day(0)}, "منحة بلا سبب")
	e.expect(O, 400, "POST", "/api/v1/authz/grants", map[string]any{"accountId": e.ownID, "roleId": reader, "scope": "global", "startDate": day(0), "reason": "تجربة"}, "المالك يمنح نفسه")
	e.expect(O, 400, "POST", "/api/v1/authz/grants", map[string]any{"accountId": nour, "roleId": reader, "scope": "unit", "startDate": day(0), "reason": "تجربة"}, "نطاق وحدة بلا وحدة")
	g := e.must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": nour, "roleId": reader, "scope": "global", "startDate": day(0), "endDate": day(30), "reason": "تغطية الموارد البشرية شهر"})["id"].(string)
	e.expect(nourTok, 200, "GET", "/api/v1/accounts", nil, "نور بالمنحة")
	if l := e.must(O, 200, "GET", "/api/v1/authz/grants", nil)["list"].([]any); len(l) != 1 {
		t.Errorf("تقرير الاستثناءات: %v", l)
	}
	e.must(O, 200, "POST", "/api/v1/authz/grants/"+g+"/revoke", map[string]string{"reason": "رجع الموظف"})
	e.expect(nourTok, 404, "GET", "/api/v1/accounts", nil, "نور بعد سحب المنحة")
	// منحة مستقبلية ما تعطي شي هسه
	e.must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": nour, "roleId": reader, "scope": "global", "startDate": day(3), "reason": "تبدي بعد 3 أيام"})
	e.expect(nourTok, 404, "GET", "/api/v1/accounts", nil, "منحة مستقبلية")

	// ── سحب الصلاحية من الدور = تنسحب من الكل فوراً ──
	e.must(O, 200, "POST", "/api/v1/authz/roles/"+supervisor+"/permissions", map[string]any{"action": "org.view", "granted": false})
	e.expect(aliTok, 404, "GET", "/api/v1/org/tree", nil, "بعد سحب org.view من الدور")
	e.must(O, 200, "POST", "/api/v1/authz/roles/"+supervisor+"/permissions", map[string]any{"action": "org.view", "granted": true})
	e.expect(aliTok, 200, "GET", "/api/v1/org/tree", nil, "بعد ما رجعت")

	// المعاينة: المالك يشوف شنو يملك علي
	if pc := caps(e.must(O, 200, "GET", "/api/v1/authz/accounts/"+ali+"/capabilities", nil)); pc["org.view"] == "" {
		t.Errorf("معاينة علي: %v", pc)
	}

	// ── الوكالة: سارة مجازة، علي وكيل مدير الإدارة → صلاحيات المنصب تنتقل وياه ──
	// (عمر يعيّنه المالك وكيل حتى نشوف الأصلي ينحرم)
	e.must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": omar, "positionId": divMgr, "type": "acting", "startDate": day(0), "endDate": day(5)})
	e.expect(saraTok, 404, "POST", "/api/v1/org/assignments", map[string]any{"accountId": ali, "positionId": gpsTech, "startDate": day(0)}, "سارة وقت الوكالة: ما تملك شي")
	omarTok := e.login("omar", "Secret-pass-1")
	e.expect(omarTok, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": ali, "positionId": gpsTech, "startDate": day(0)}, "عمر الوكيل يعيّن")

	// ── سحب دور النوع: كل مدراء الوحدات يفقدونه ──
	e.must(O, 200, "POST", "/api/v1/authz/position-roles/"+kindRole+"/withdraw", map[string]string{"reason": "إعادة توزيع"})
	e.expect(aliTok, 404, "GET", "/api/v1/org/tree", nil, "بعد سحب دور النوع")

	// ── الحساب الموقوف ما يملك شي، حتى بالمنصب ──
	_ = sara
	e.must(O, 200, "POST", "/api/v1/accounts/"+omar+"/active", map[string]any{"active": false, "reason": "تجربة الإيقاف"})
	if gs, _ := e.eng.Grants(context.Background(), omar, ""); len(gs) != 0 {
		t.Errorf("الموقوف عنده منح: %v", gs)
	}
}

func TestStructureChangeCarriesPermissions(t *testing.T) {
	e := setup(t)
	O := e.owner
	v := e.must(O, 201, "POST", "/api/v1/org/versions", map[string]string{"name": "هيكل"})
	root := e.must(O, 200, "GET", "/api/v1/org/tree?version="+v["id"].(string), nil)["root"].(map[string]any)["id"].(string)
	unit := e.must(O, 201, "POST", "/api/v1/org/units", map[string]any{"parentId": root, "typeCode": "unit", "code": "sales", "nameAr": "المبيعات"})["id"].(string)
	mgr := e.must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": "unit_manager", "code": "sales_mgr", "nameAr": "مدير المبيعات", "authorityRank": 60})["id"].(string)
	e.must(O, 200, "POST", "/api/v1/org/versions/"+v["id"].(string)+"/activate", nil)
	role := e.must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "viewer", "nameAr": "مشاهد", "actions": []string{"org.view"}})["id"].(string)
	reader := e.must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "reader", "nameAr": "قارئ", "actions": []string{"org.assign_position"}})["id"].(string)
	e.must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": mgr, "roleId": role, "scope": "unit"})
	hist := e.must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "hist", "nameAr": "تاريخ", "actions": []string{"org.view_history"}})["id"].(string)
	prHist := e.must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": mgr, "roleId": hist, "scope": "unit"})["id"].(string)
	ali, aliTok := e.staff("ali", "علي")
	nour, _ := e.staff("nour", "نور")
	e.must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": ali, "positionId": mgr, "startDate": day(0)})
	e.must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": nour, "roleId": reader, "scope": "unit", "unitId": unit, "startDate": day(0), "reason": "مساعدة المبيعات"})

	// نسخة جديدة وتفعيل باچر: علي يبقى مدير ويبقى يشوف، ومنحة نور تنتقل للوحدة الجديدة
	v2 := e.must(O, 201, "POST", "/api/v1/org/versions", map[string]string{"name": "هيكل 2", "cloneFrom": v["id"].(string)})
	// مراجعة 12-04: دور انسحب بعد النسخ وقبل التفعيل ما يرجع
	e.must(O, 200, "POST", "/api/v1/authz/position-roles/"+prHist+"/withdraw", map[string]any{"reason": "ما يحتاجه"})
	tomorrow := func() time.Time { return time.Now().AddDate(0, 0, 1) }
	e.org.Now, e.eng.Now = tomorrow, tomorrow
	e.must(O, 200, "POST", "/api/v1/org/versions/"+v2["id"].(string)+"/activate", nil)
	e.expect(aliTok, 200, "GET", "/api/v1/org/tree", nil, "علي بعد تغيير الهيكل")
	if gs, err := e.eng.Grants(context.Background(), ali, "org.view_history"); err != nil || len(gs) != 0 {
		t.Errorf("TestRule_Authz_WithdrawnStaysWithdrawn (الدور المسحوب رجع بالتفعيل): %v %v", gs, err)
	}
	gs, err := e.eng.Grants(context.Background(), nour, "org.assign_position")
	if err != nil || len(gs) != 1 || *gs[0].UnitID == unit {
		t.Errorf("منحة نور ما انتقلت للوحدة الجديدة: %v %v", gs, err)
	}
}

func TestDBGuards(t *testing.T) {
	e := setup(t)
	db := e.acc.DB
	var role string
	db.QueryRow(`INSERT INTO authz_roles (code, name_ar) VALUES ('r1', 'دور') RETURNING id`).Scan(&role)
	if _, err := db.Exec(`DELETE FROM authz_roles WHERE id = $1`, role); err == nil {
		t.Error("حذف دور!")
	}
	if _, err := db.Exec(`INSERT INTO authz_position_roles (kind_code, role_id, scope_type) VALUES ('technician', $1, 'global')`, role); err == nil {
		t.Error("منصب بنطاق الشركة كلها!")
	}
	if _, err := db.Exec(`INSERT INTO authz_position_roles (role_id, scope_type) VALUES ($1, 'unit')`, role); err == nil {
		t.Error("دور منصب بلا منصب ولا نوع!")
	}
	var cust string
	db.QueryRow(`INSERT INTO accounts (kind, username, display_name, password_hash) VALUES ('customer', 'cust1', 'زبون', 'h') RETURNING id`).Scan(&cust)
	if _, err := db.Exec(`INSERT INTO authz_role_grants (account_id, role_id, scope_type, start_date, reason) VALUES ($1, $2, 'global', now(), 'تجربة')`, cust, role); err == nil {
		t.Error("منحة لزبون!")
	}
}
