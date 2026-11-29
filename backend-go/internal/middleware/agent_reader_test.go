package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// (دازاي 11-29) مفتاح المراجعة: قراءة بعين المالك بس، الكتابة مرفوضة، والمفتاح الغلط ما يفتح شي.
func TestAgentReader(t *testing.T) {
	tok := strings.Repeat("k", 40)
	SetAgentReader(tok, func() string { return "owner-1" })
	t.Cleanup(func() { agentReaderToken, agentReaderOwner = "", nil })
	var seen string
	h := RequireAuth(nil, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = EmployeeIDFromContext(r) + "/" + RoleFromContext(r)
		w.WriteHeader(200)
	}))
	do := func(m, key string) int {
		r := httptest.NewRequest(m, "/api/x", nil)
		if key != "" {
			r.Header.Set(AgentReaderHeader, key)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if c := do(http.MethodGet, tok); c != 200 || seen != "owner-1/OWNER" {
		t.Fatalf("القراءة لازم تنفتح بعين المالك: %d %s", c, seen)
	}
	seen = ""
	if c := do(http.MethodPost, tok); c != http.StatusForbidden || seen != "" {
		t.Fatalf("الكتابة لازم تنرفض: %d", c)
	}
	if c := do(http.MethodGet, strings.Repeat("x", 40)); c != http.StatusUnauthorized {
		t.Fatalf("المفتاح الغلط لازم ينرفض: %d", c)
	}
	SetAgentWrite("yes")
	if c := do(http.MethodPost, tok); c != http.StatusForbidden {
		t.Fatalf("أي قيمة غير test-server-only ما تفتح الكتابة: %d", c)
	}
	SetAgentWrite("test-server-only")
	t.Cleanup(func() { agentWrite = false })
	if c := do(http.MethodPost, tok); c != 200 {
		t.Fatalf("بسيرفر التجربة الكتابة لازم تنفتح: %d", c)
	}
	SetAgentWrite("")
	SetAgentReader("short", func() string { return "owner-1" })
	if agentReaderToken != tok {
		t.Fatal("المفتاح القصير ما لازم يتفعّل")
	}
}
