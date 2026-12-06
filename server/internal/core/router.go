package core

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
)

// Router الطريق الوحيد لتسجيل مسار. كل مسار لازم إله فعل متعرّف — بلاه panic.
// القرار يصير هنا قبل المعالج، فالمعالج ما يگدر ينسى الحماية.
type Router struct {
	mux    *http.ServeMux
	authz  Authorizer
	rec    Recorder
	routes []Route
}

type Route struct {
	Pattern string
	Action  Action
}

func NewRouter(authz Authorizer, rec Recorder) *Router {
	if authz == nil {
		authz = DenyAll{}
	}
	return &Router{mux: http.NewServeMux(), authz: authz, rec: rec}
}

// Handle يسجل "METHOD /api/v1/..." على فعل. كل المسارات تحت /api/v1/.
func (rt *Router) Handle(pattern string, code Action, h http.HandlerFunc) {
	def, ok := Lookup(code)
	if !ok {
		panic(fmt.Sprintf("core: المسار %q على فعل مو متعرّف %q", pattern, code))
	}
	parts := strings.SplitN(pattern, " ", 2)
	if len(parts) != 2 || !strings.HasPrefix(parts[1], "/api/v1/") {
		panic(fmt.Sprintf("core: المسار %q لازم يكون \"METHOD /api/v1/...\"", pattern))
	}
	rt.routes = append(rt.routes, Route{Pattern: pattern, Action: code})
	rt.mux.Handle(pattern, rt.guard(def, pattern, h))
}

// serve يسلّم المعالج نطاقه. الفعل المربوط بوحدة لازم معالجه يستعمل ScopeOf (وإلا StrictScope يطيّح).
func (rt *Router) serve(def ActionDef, pattern string, s Scope, h http.HandlerFunc, w http.ResponseWriter, r *http.Request) {
	r2, box := withScope(r, s)
	h(w, r2)
	if def.UnitBound() && !box.used.Load() {
		scopeUnused(def.Code, pattern)
	}
}

func (rt *Router) guard(def ActionDef, pattern string, h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a := ActorFrom(r.Context())
		if def.Public {
			h(w, r)
			return
		}
		if a.Kind == Anonymous {
			writeErr(w, http.StatusUnauthorized, "يجب تسجيل الدخول")
			return
		}
		// النوع غلط (زبون على مسار موظفين…) = كأن المسار مو موجود
		if !def.allows(a.Kind) {
			rt.deny(w, r, a, def.Code, "kind")
			return
		}
		// «سجلاته هو بس»: أي داخل من النوع الصحيح يعبر، والمعالج يفلتر بـActor.ID.
		if def.SelfOnly || def.Authenticated {
			rt.serve(def, pattern, Scope{Units: map[string]bool{}, Self: def.SelfOnly}, h, w, r)
			return
		}
		// المالك يعبر — بس على موظف (مو زبون ولا وكيل)، والفعل موجود أصلاً
		if a.Kind == Staff && a.IsOwner {
			rt.serve(def, pattern, Scope{All: true, Units: map[string]bool{}}, h, w, r)
			return
		}
		if def.OwnerOnly {
			rt.deny(w, r, a, def.Code, "owner_only")
			return
		}
		d := rt.authz.Authorize(r.Context(), a, def.Code, r)
		if !d.Allow {
			rt.deny(w, r, a, def.Code, d.Reason)
			return
		}
		s := Scope{All: true, Units: map[string]bool{}} // GlobalOnly أو «بلا وحدة»: المحرك قبل
		if def.UnitBound() {
			sc, ok := rt.authz.(Scoper)
			if !ok {
				rt.deny(w, r, a, def.Code, "no_scoper")
				return
			}
			got, err := sc.ScopeFor(r.Context(), a, def.Code)
			if err != nil || got.Empty() {
				rt.deny(w, r, a, def.Code, "no_scope")
				return
			}
			s = got
		}
		rt.serve(def, pattern, s, h, w, r)
	})
}

// الرفض دائماً 404 — ما نكشف إن المسار موجود.
func (rt *Router) deny(w http.ResponseWriter, r *http.Request, a Actor, code Action, reason string) {
	if rt.rec != nil {
		rt.rec.Denied(r.Context(), a, code, reason, r)
	}
	writeErr(w, http.StatusNotFound, "الصفحة غير موجودة")
}

// ServeHTTP مراجعة الهجوم L32: مسار مو موجود أو طريقة غلط = نفس رد الرفض بالضبط
// (چان 404 نص و405 — يكشف المسارات الموجودة). بلا دخول على /api/ = 401 مثل أي مسار محمي.
func (rt *Router) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if _, pattern := rt.mux.Handler(r); pattern == "" {
		if ActorFrom(r.Context()).Kind == Anonymous && strings.HasPrefix(r.URL.Path, "/api/") {
			writeErr(w, http.StatusUnauthorized, "يجب تسجيل الدخول")
			return
		}
		writeErr(w, http.StatusNotFound, "الصفحة غير موجودة")
		return
	}
	rt.mux.ServeHTTP(w, r)
}

// Routes كل المسارات المسجلة — للاختبارات وشاشة الصلاحيات.
func (rt *Router) Routes() []Route {
	out := append([]Route(nil), rt.routes...)
	sort.Slice(out, func(i, j int) bool { return out[i].Pattern < out[j].Pattern })
	return out
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	fmt.Fprintf(w, `{"error":%q}`, msg)
}
