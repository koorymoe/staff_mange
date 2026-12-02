package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

var (
	tPublic   = Define(ActionDef{Code: "t.public", LabelAr: "عام للاختبار", Public: true})
	tStaff    = Define(ActionDef{Code: "t.staff", LabelAr: "موظفين للاختبار"})
	tSelf     = Define(ActionDef{Code: "t.self", LabelAr: "سجلاته هو للاختبار", Kinds: []Kind{Staff, Customer}, SelfOnly: true})
	tOwner    = Define(ActionDef{Code: "t.owner", LabelAr: "للمالك بس للاختبار", OwnerOnly: true})
	tCustomer = Define(ActionDef{Code: "t.customer", LabelAr: "زبائن للاختبار", Kinds: []Kind{Customer}})
)

type allow struct{}

func (allow) Authorize(context.Context, Actor, Action, *http.Request) Decision { return Permit("t") }

// allow يحسب نطاق: وحدة u1 بس
func (allow) ScopeFor(context.Context, Actor, Action) (Scope, error) {
	return Scope{Units: map[string]bool{"u1": true}}, nil
}

// noScope يسمح بالفعل بس نطاقه فاضي
type noScope struct{ allow }

func (noScope) ScopeFor(context.Context, Actor, Action) (Scope, error) {
	return Scope{Units: map[string]bool{}}, nil
}

// scoped معالج يفلتر بالنطاق (مثل أي معالج صحيح)
func scoped(w http.ResponseWriter, r *http.Request) {
	if ScopeOf(r).Covers("", "u1", "") {
		w.WriteHeader(200)
		return
	}
	w.WriteHeader(404)
}

type countRec struct{ n int }

func (c *countRec) Denied(context.Context, Actor, Action, string, *http.Request) { c.n++ }

func call(rt *Router, pattern, path string, a *Actor) int {
	req := httptest.NewRequest(pattern, path, nil)
	if a != nil {
		req = req.WithContext(WithActor(req.Context(), *a))
	}
	w := httptest.NewRecorder()
	rt.ServeHTTP(w, req)
	return w.Code
}

func ok(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) }

func TestRouterDecisions(t *testing.T) {
	rec := &countRec{}
	rt := NewRouter(nil, rec) // بلا محرك = DenyAll
	rt.Handle("GET /api/v1/t/public", tPublic, ok)
	rt.Handle("GET /api/v1/t/staff", tStaff, ok)
	rt.Handle("GET /api/v1/t/customer", tCustomer, ok)
	rt.Handle("GET /api/v1/t/self", tSelf, ok)
	agent := &Actor{Kind: Agent, ID: "a1"}

	staff := &Actor{Kind: Staff, ID: "e1"}
	owner := &Actor{Kind: Staff, ID: "o", IsOwner: true}
	cust := &Actor{Kind: Customer, ID: "c1"}
	cases := []struct {
		name, path string
		a          *Actor
		want       int
	}{
		{"العام بلا دخول", "/api/v1/t/public", nil, 200},
		{"بلا دخول على مسار موظفين", "/api/v1/t/staff", nil, 401},
		{"موظف بلا محرك = مرفوض", "/api/v1/t/staff", staff, 404},
		{"المالك يعبر", "/api/v1/t/staff", owner, 200},
		{"زبون على مسار موظفين = 404", "/api/v1/t/staff", cust, 404},
		{"المالك ما يعبر لمسار زبائن", "/api/v1/t/customer", owner, 404},
		{"زبون بلا محرك = مرفوض", "/api/v1/t/customer", cust, 404},
		{"سجلاته هو: موظف يعبر بلا محرك", "/api/v1/t/self", staff, 200},
		{"سجلاته هو: زبون يعبر", "/api/v1/t/self", cust, 200},
		{"سجلاته هو: نوع مو مسموح = 404", "/api/v1/t/self", agent, 404},
		{"سجلاته هو: بلا دخول = 401", "/api/v1/t/self", nil, 401},
	}
	for _, c := range cases {
		if got := call(rt, "GET", c.path, c.a); got != c.want {
			t.Errorf("%s: %d، المتوقع %d", c.name, got, c.want)
		}
	}
	if rec.n != 5 {
		t.Errorf("الرفض المسجل %d، المتوقع 5", rec.n)
	}

	rt2 := NewRouter(allow{}, nil)
	rt2.Handle("GET /api/v1/t/staff", tStaff, scoped)
	rt2.Handle("GET /api/v1/t/owner", tOwner, ok)
	if got := call(rt2, "GET", "/api/v1/t/staff", staff); got != 200 {
		t.Errorf("المحرك يسمح: %d", got)
	}
	// للمالك بس: حتى لو المحرك يسمح، غير المالك مرفوض
	if got := call(rt2, "GET", "/api/v1/t/owner", staff); got != 404 {
		t.Errorf("للمالك بس عبرها موظف: %d", got)
	}
	if got := call(rt2, "GET", "/api/v1/t/owner", owner); got != 200 {
		t.Errorf("للمالك بس والمالك انرفض: %d", got)
	}
}

func TestRouterRefusesUnknownAction(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("مسار على فعل مو متعرّف لازم يطيّح التشغيل")
		}
	}()
	NewRouter(nil, nil).Handle("GET /api/v1/x", "nope.nope", ok)
}

func TestRouterRefusesPathOutsideV1(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("مسار برّا /api/v1/ لازم يطيّح التشغيل")
		}
	}()
	NewRouter(nil, nil).Handle("GET /api/x", tStaff, ok)
}

func TestDefineRules(t *testing.T) {
	for _, d := range []ActionDef{{Code: "Bad", LabelAr: "x"}, {Code: "a.b"},
		{Code: "t.direct_self", LabelAr: "x", SelfOnly: true, DirectOnly: "سبب"},
		{Code: "t.direct_owner", LabelAr: "x", OwnerOnly: true, DirectOnly: "سبب"}} {
		func() {
			defer func() { recover() }()
			Define(d)
			t.Errorf("Define(%v) لازم يرفض", d)
		}()
	}
}

// (لوفي 12-02) الفعل المربوط بوحدة: الراوتر يسلّم النطاق، والمعالج اللي ينساه يطيّح الاختبار،
// والنطاق الفاضي = رفض، و«بلا وحدة» لازم سبب.
func TestScopeIsHandedAndEnforced(t *testing.T) {
	staff := &Actor{Kind: Staff, ID: "e1"}
	rt := NewRouter(allow{}, nil)
	rt.Handle("GET /api/v1/t/scoped", tStaff, scoped)
	if got := call(rt, "GET", "/api/v1/t/scoped", staff); got != 200 {
		t.Errorf("النطاق ما وصل المعالج: %d", got)
	}
	// نطاق فاضي = 404 حتى لو عنده الفعل
	rt2 := NewRouter(noScope{}, nil)
	rt2.Handle("GET /api/v1/t/scoped", tStaff, scoped)
	if got := call(rt2, "GET", "/api/v1/t/scoped", staff); got != 404 {
		t.Errorf("نطاق فاضي عبر: %d", got)
	}
	// معالج نسى النطاق = يطيّح بالاختبارات
	StrictScope = true
	defer func() { StrictScope = false }()
	rt3 := NewRouter(allow{}, nil)
	rt3.Handle("GET /api/v1/t/forgot", tStaff, ok)
	func() {
		defer func() {
			if recover() == nil {
				t.Error("معالج نسى ScopeOf وما طاح")
			}
		}()
		call(rt3, "GET", "/api/v1/t/forgot", staff)
	}()
	// «بلا وحدة» ويا سبب: يعبر بلا ScopeOf
	free := Define(ActionDef{Code: "t.free", LabelAr: "بلا وحدة للاختبار", Unscoped: "قائمة ثابتة"})
	rt4 := NewRouter(allow{}, nil)
	rt4.Handle("GET /api/v1/t/free", free, ok)
	if got := call(rt4, "GET", "/api/v1/t/free", staff); got != 200 {
		t.Errorf("«بلا وحدة»: %d", got)
	}
	// «بلا وحدة» ويا قيد ثاني = رفض التعريف
	func() {
		defer func() {
			if recover() == nil {
				t.Error("«بلا وحدة» ويا GlobalOnly لازم يرفض")
			}
		}()
		Define(ActionDef{Code: "t.bad_free", LabelAr: "غلط", Unscoped: "x", GlobalOnly: true})
	}()
}
