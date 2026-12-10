package oldui_test

import (
	"testing"

	"alamani/internal/apps/agents"
	"alamani/internal/apps/oldui"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// «ايريس» القديمة على كمال بـv2: نفس الشكل، الرد بالقواعد لمن كمال موقوف، والحذف = تسكير، والبصمة ما تطلع.
func TestOldUISecretary(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		agents.Mount(rt, agents.New(e.DB, e.Eng))
		oldui.Mount(rt, oldui.New(e.DB, e.Eng))
	})
	O := e.Owner
	_, staffTok := e.Staff("emp", "موظف")
	e.Expect(staffTok, 404, "GET", "/api/v1/old/secretary/today", nil, "TestRule_OldUI_SecretaryGrantOnly")
	if td := e.Must(O, 200, "GET", "/api/v1/old/secretary/today", nil); td["greeting"] == "" {
		t.Fatalf("today: %v", td)
	}
	r := e.Must(O, 200, "POST", "/api/v1/old/secretary/message", map[string]any{"text": "شكو اليوم؟"})
	if r["reply"] == "" || r["conversationId"] == "" || len(r["cards"].([]any)) != 1 {
		t.Fatalf("TestRule_OldUI_SecretaryOnKamal: %v", r)
	}
	conv := r["conversationId"].(string)
	if l := e.Must(O, 200, "GET", "/api/v1/old/secretary/history?limit=50&conversationId="+conv, nil)["list"].([]any); len(l) != 2 {
		t.Errorf("history: %v", l)
	}
	e.Must(O, 200, "DELETE", "/api/v1/old/secretary/conversations/"+conv, nil)
	if l := e.Must(O, 200, "GET", "/api/v1/old/secretary/conversations", nil)["list"].([]any); len(l) != 0 {
		t.Errorf("TestRule_OldUI_SecretaryDeleteIsClose: %v", l)
	}
	var n int
	e.DB.QueryRow(`SELECT count(*) FROM kamal_conversations WHERE NOT active AND reason IS NOT NULL`).Scan(&n)
	if n != 1 {
		t.Errorf("closed rows: %d", n)
	}
}
