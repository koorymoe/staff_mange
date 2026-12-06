package core

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// L2: الوكيل الذكي ممنوع من الفلوس — فعل فلوس بالأنواع الافتراضية للموظف بس، والوكيل المكتوب صراحة = panic.
var tMoney = Define(ActionDef{Code: "finance.t_money", LabelAr: "فلوس للاختبار", Unscoped: "تجربة"})

func TestFix_L2_MoneyActionsNeverAllowAgent(t *testing.T) {
	d, _ := Lookup(tMoney)
	if d.allows(Agent) || !d.allows(Staff) {
		t.Errorf("فعل الفلوس مفتوح للوكيل: %v", d.Kinds)
	}
	for _, c := range Catalog() {
		if IsMoney(c.Code) && c.allows(Agent) {
			t.Errorf("فعل فلوس مفتوح للوكيل: %s", c.Code)
		}
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("فعل فلوس بالوكيل صراحة لازم panic")
			}
		}()
		Define(ActionDef{Code: "payroll.t_agent", LabelAr: "رواتب للوكيل", Kinds: []Kind{Staff, Agent}, Unscoped: "تجربة"})
	}()
	// الراوتر: الوكيل على مسار فلوس = 404 حتى لو المحرك يقبل
	rt := NewRouter(allow{}, nil)
	rt.Handle("GET /api/v1/t/money", tMoney, ok)
	if c := call(rt, "GET", "/api/v1/t/money", &Actor{Kind: Agent, ID: "a1"}); c != 404 {
		t.Errorf("الوكيل على مسار فلوس: %d", c)
	}
	if c := call(rt, "GET", "/api/v1/t/money", &Actor{Kind: Staff, ID: "s1"}); c != 200 {
		t.Errorf("الموظف على مسار فلوس: %d", c)
	}
}

// L32: مسار مو موجود أو طريقة غلط = نفس رد الرفض بالضبط (الكود والنوع والجسم)، وبلا دخول = 401 مثل المحمي.
func TestFix_L32_UnknownRouteLooksLikeDenied(t *testing.T) {
	rt := NewRouter(DenyAll{}, nil)
	rt.Handle("GET /api/v1/t/secret", tStaff, ok)
	staff := &Actor{Kind: Staff, ID: "s1"}
	get := func(method, path string, a *Actor) (int, string, string) {
		req := httptest.NewRequest(method, path, nil)
		if a != nil {
			req = req.WithContext(WithActor(req.Context(), *a))
		}
		w := httptest.NewRecorder()
		rt.ServeHTTP(w, req)
		return w.Code, w.Header().Get("Content-Type"), w.Body.String()
	}
	dc, dt, db := get("GET", "/api/v1/t/secret", staff)
	if dc != http.StatusNotFound {
		t.Fatalf("الرفض: %d", dc)
	}
	for _, x := range [][2]string{{"GET", "/api/v1/t/zzz-not-a-route"}, {"DELETE", "/api/v1/t/secret"}, {"POST", "/api/v1/t/secret"}} {
		if c, ct, b := get(x[0], x[1], staff); c != dc || ct != dt || b != db {
			t.Errorf("%s %s = %d %q %q — يختلف عن الرفض %d %q %q", x[0], x[1], c, ct, b, dc, dt, db)
		}
	}
	ac, at, ab := get("GET", "/api/v1/t/secret", nil)
	if c, ct, b := get("GET", "/api/v1/t/zzz", nil); c != ac || ct != at || b != ab || ac != http.StatusUnauthorized {
		t.Errorf("بلا دخول: المو موجود %d %q، المحمي %d %q", c, b, ac, ab)
	}
}
