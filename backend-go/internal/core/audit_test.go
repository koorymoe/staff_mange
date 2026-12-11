package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"staffmange-api/internal/middleware"
)

type auditApp struct{}

func (auditApp) Name() string { return "aud" }
func (auditApp) Policies() map[Action]Rule {
	return map[Action]Rule{
		"aud.view": {Label: "يشوف", Anyone: true},
		"aud.edit": {Label: "يعدّل", Perms: []string{"aud_edit"}},
		"aud.bad":  {Label: "يفشل", Anyone: true},
	}
}
func (auditApp) Routes(r *Router) {
	r.Handle("GET /aud", "aud.view", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })
	r.Handle("PUT /aud/{id}", "aud.edit", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	r.Handle("POST /aud/bad", "aud.bad", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(422) })
}

// TestRouterAudit (المرحلة ٢): الكتابة تنسجل بنتيجتها، والرفض ينسجل حتى للقراءة،
// والقراءة المسموحة ما تنسجل.
func TestRouterAudit(t *testing.T) {
	mux := http.NewServeMux()
	rt := NewRouter(mux, func(h http.Handler) http.Handler { return h }, fakePerms{"e2": {"aud_edit"}}, NewPolicies())
	got := []AuditEvent{}
	rt.SetAuditor(func(ev AuditEvent) { got = append(got, ev) })
	rt.Mount(auditApp{})
	do := func(method, path, emp string) int {
		req := httptest.NewRequest(method, path, nil)
		ctx := context.WithValue(req.Context(), middleware.ContextEmployeeID, emp)
		ctx = context.WithValue(ctx, middleware.ContextRole, "TECHNICIAN")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req.WithContext(ctx))
		return w.Code
	}
	do("GET", "/aud", "e1")      // قراءة مسموحة: ما تنسجل
	do("PUT", "/aud/x1", "e1")   // مرفوض
	do("PUT", "/aud/x2", "e2")   // مسموح
	do("POST", "/aud/bad", "e2") // فشل
	want := []struct {
		actor, act, target, outcome string
		status                      int
	}{
		{"e1", "aud.edit", "x1", "denied", 404},
		{"e2", "aud.edit", "x2", "ok", 204},
		{"e2", "aud.bad", "", "failed", 422},
	}
	if len(got) != len(want) {
		t.Fatalf("السطور %d، المطلوب %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		g := got[i]
		if g.ActorID != w.actor || string(g.Action) != w.act || g.TargetID != w.target || g.Outcome != w.outcome || g.Status != w.status {
			t.Errorf("السطر %d = %+v، المطلوب %+v", i, g, w)
		}
	}
}
