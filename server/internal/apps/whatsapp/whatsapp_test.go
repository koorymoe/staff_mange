package whatsapp_test

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"alamani/internal/apps/whatsapp"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

const secret = "test-app-secret"

func inbound(id, from, name, text string, at time.Time) []byte {
	b, _ := json.Marshal(map[string]any{"entry": []any{map[string]any{"changes": []any{map[string]any{"value": map[string]any{
		"contacts": []any{map[string]any{"wa_id": from, "profile": map[string]any{"name": name}}},
		"messages": []any{map[string]any{"id": id, "from": from, "timestamp": fmt.Sprint(at.Unix()), "type": "text", "text": map[string]any{"body": text}}},
	}}}}}})
	return b
}

func sign(b []byte, key string) string {
	m := hmac.New(sha256.New, []byte(key))
	m.Write(b)
	return "sha256=" + hex.EncodeToString(m.Sum(nil))
}

func TestWhatsApp(t *testing.T) {
	sent := []string{}
	meta := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		json.NewDecoder(r.Body).Decode(&b)
		sent = append(sent, b["to"].(string)+":"+b["text"].(map[string]any)["body"].(string))
		w.Write([]byte(`{"messages":[{"id":"wamid.out` + fmt.Sprint(len(sent)) + `"}]}`))
	}))
	defer meta.Close()
	var svc *whatsapp.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		svc = whatsapp.New(e.DB, whatsapp.NewClient("tok", "123", secret, "verify-me").WithBase(meta.URL))
		whatsapp.Mount(rt, svc)
	})
	O := e.Owner
	_, staffTok := e.Staff("wastaff", "موظف بلا صلاحية")
	e.Expect(staffTok, 404, "GET", "/api/v1/whatsapp/conversations", nil, "TestRule_WhatsApp_NeedsGrant")
	e.Expect("", 401, "GET", "/api/v1/whatsapp/conversations", nil, "TestRule_WhatsApp_Login")

	hook := func(body []byte, sig string) int {
		req := httptest.NewRequest("POST", "/api/v1/whatsapp/webhook", bytes.NewReader(body))
		req.Header.Set("X-Hub-Signature-256", sig)
		w := httptest.NewRecorder()
		e.Srv.ServeHTTP(w, req)
		return w.Code
	}
	// التحقق بأول ربط
	req := httptest.NewRequest("GET", "/api/v1/whatsapp/webhook?hub.mode=subscribe&hub.verify_token=verify-me&hub.challenge=42", nil)
	w := httptest.NewRecorder()
	e.Srv.ServeHTTP(w, req)
	if w.Code != 200 || w.Body.String() != "42" {
		t.Errorf("TestRule_WhatsApp_Verify: %d %s", w.Code, w.Body.String())
	}
	req = httptest.NewRequest("GET", "/api/v1/whatsapp/webhook?hub.mode=subscribe&hub.verify_token=nope&hub.challenge=42", nil)
	w = httptest.NewRecorder()
	e.Srv.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Errorf("TestRule_WhatsApp_VerifyWrong: %d", w.Code)
	}

	// التوقيع: غلط أو مفقود = 401 وما ينحفظ شي
	b := inbound("wamid.1", "9647701234567", "زبون (تجربة)", "شكد سعر الكاميرات؟", time.Now())
	if c := hook(b, sign(b, "wrong")); c != 401 {
		t.Errorf("TestRule_WhatsApp_Signature: %d", c)
	}
	if c := hook(b, ""); c != 401 {
		t.Errorf("TestRule_WhatsApp_Signature: %d", c)
	}
	if l := e.Must(O, 200, "GET", "/api/v1/whatsapp/conversations", nil)["list"].([]any); len(l) != 0 {
		t.Fatalf("unsigned stored: %v", l)
	}
	if c := hook(b, sign(b, secret)); c != 200 {
		t.Fatalf("signed: %d", c)
	}
	hook(b, sign(b, secret)) // نفس الرسالة مرتين = وحدة
	l := e.Must(O, 200, "GET", "/api/v1/whatsapp/conversations", nil)["list"].([]any)
	if len(l) != 1 {
		t.Fatalf("list: %v", l)
	}
	c := l[0].(map[string]any)
	id := c["id"].(string)
	if c["phone"] != "07701234567" || c["status"] != "new" || c["waitingReply"] != true || c["canReply"] != true {
		t.Errorf("TestRule_WhatsApp_Inbound: %v", c)
	}
	d := e.Must(O, 200, "GET", "/api/v1/whatsapp/conversations/"+id, nil)
	if len(d["messages"].([]any)) != 1 {
		t.Errorf("TestRule_WhatsApp_Dedupe: %v", d["messages"])
	}

	// الرد يحتاج استلام
	e.Expect(O, 400, "POST", "/api/v1/whatsapp/conversations/"+id+"/send", map[string]any{"text": "هلا"}, "TestRule_WhatsApp_TakeoverFirst")
	e.Must(O, 200, "POST", "/api/v1/whatsapp/conversations/"+id+"/takeover", nil)
	e.Expect(O, 400, "POST", "/api/v1/whatsapp/conversations/"+id+"/send", map[string]any{"text": "  "}, "TestRule_WhatsApp_EmptyReply")
	e.Expect(O, 400, "POST", "/api/v1/whatsapp/conversations/"+id+"/send", map[string]any{"text": "هلا", "x": 1}, "TestRule_WhatsApp_StrictJSON")
	e.Must(O, 200, "POST", "/api/v1/whatsapp/conversations/"+id+"/send", map[string]any{"text": "هلا بيك، شكد كاميرا تحتاج؟"})
	if len(sent) != 1 || !strings.HasPrefix(sent[0], "9647701234567:") {
		t.Errorf("TestRule_WhatsApp_SentToMeta: %v", sent)
	}
	d = e.Must(O, 200, "GET", "/api/v1/whatsapp/conversations/"+id, nil)
	if ms := d["messages"].([]any); len(ms) != 2 || ms[1].(map[string]any)["direction"] != "out" || ms[1].(map[string]any)["sentBy"] != "المالك" {
		t.Errorf("TestRule_WhatsApp_OutStored: %v", ms)
	}
	var auditN int
	e.DB.QueryRow(`SELECT count(*) FROM audit_log WHERE target_id = $1`, id).Scan(&auditN)
	if auditN < 2 {
		t.Errorf("TestRule_WhatsApp_Audited: %d", auditN)
	}

	// نافذة ٢٤ ساعة: رسالة قديمة من رقم ثاني ← ما ينرد عليها
	old := inbound("wamid.2", "9647809999999", "", "مرحبا", time.Now().Add(-30*time.Hour))
	hook(old, sign(old, secret))
	var oldID string
	e.DB.QueryRow(`SELECT id FROM wa_conversations WHERE wa_phone = '9647809999999'`).Scan(&oldID)
	e.Must(O, 200, "POST", "/api/v1/whatsapp/conversations/"+oldID+"/takeover", nil)
	e.Expect(O, 400, "POST", "/api/v1/whatsapp/conversations/"+oldID+"/send", map[string]any{"text": "هلا"}, "TestRule_WhatsApp_24hWindow")

	// التسكير، ورسالة جديدة ترجعها «جديدة»
	e.Must(O, 200, "POST", "/api/v1/whatsapp/conversations/"+id+"/close", nil)
	if l := e.Must(O, 200, "GET", "/api/v1/whatsapp/conversations", nil)["list"].([]any); len(l) != 1 {
		t.Errorf("closed still open list: %v", l)
	}
	b3 := inbound("wamid.3", "9647701234567", "", "رجعت", time.Now())
	hook(b3, sign(b3, secret))
	d = e.Must(O, 200, "GET", "/api/v1/whatsapp/conversations/"+id, nil)
	if d["conversation"].(map[string]any)["status"] != "new" {
		t.Errorf("TestRule_WhatsApp_Reopen: %v", d["conversation"])
	}

	// ماكو حذف ولا تعديل للرسائل
	if _, err := e.DB.Exec(`UPDATE wa_messages SET body = 'x'`); err == nil {
		t.Error("TestRule_WhatsApp_MessagesFixed")
	}
	if _, err := e.DB.Exec(`DELETE FROM wa_conversations`); err == nil {
		t.Error("TestRule_WhatsApp_NoDelete")
	}
	// بلا مفاتيح: الإرسال يرفض بالعربي
	svc.WA = whatsapp.NewClient("", "", "", "")
	e.Must(O, 200, "POST", "/api/v1/whatsapp/conversations/"+id+"/takeover", nil)
	e.Expect(O, 400, "POST", "/api/v1/whatsapp/conversations/"+id+"/send", map[string]any{"text": "هلا"}, "TestRule_WhatsApp_Off")
	if c := hook(b3, sign(b3, secret)); c != 401 {
		t.Errorf("TestRule_WhatsApp_OffRejectsHook: %d", c)
	}
}
