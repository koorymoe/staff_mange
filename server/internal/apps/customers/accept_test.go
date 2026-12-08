package customers_test

import (
	"encoding/json"
	"strings"
	"testing"

	"alamani/internal/apps/customers"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// TestAccept_Customers_FileHistory (٢.٥ — قبول 12-08) ملف الزبون نفسه يبيّن «منو عدّل شنو» (القديم والجديد، والإيقاف بسببه)
// مثل قصة الحجز — مو بشاشة التدقيق العامة بس.
func TestAccept_Customers_FileHistory(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		notifications.Mount(rt, notifications.NewService(e.DB))
		customers.Mount(rt, customers.New(e.DB, wf))
	})
	O := e.Owner
	id := e.Must(O, 201, "POST", "/api/v1/customers", map[string]any{"kind": "person", "name": "حيدر كريم عباس جواد", "phone": "07801234567",
		"address": map[string]string{"text": "حي الحسين"}})["id"].(string)
	e.Must(O, 200, "PUT", "/api/v1/customers/"+id, map[string]any{"name": "حيدر كريم عباس جواد", "phone": "07801234567",
		"address": map[string]string{"text": "حي العباس"}, "notes": "يفضّل العصر"})
	e.Must(O, 200, "POST", "/api/v1/customers/"+id+"/active", map[string]any{"active": false, "reason": "تسجيل غلط"})

	d := e.Must(O, 200, "GET", "/api/v1/customers/"+id, nil)
	h, _ := d["history"].([]any)
	raw, _ := json.Marshal(h)
	if len(h) != 3 {
		t.Fatalf("TestAccept_Customers_FileHistory: لازم 3 أسطر (الإضافة، التعديل، الإيقاف) — %s", raw)
	}
	last, edit := h[0].(map[string]any), h[1].(map[string]any)
	if last["reason"] != "تسجيل غلط" || last["by"] == nil || last["at"] == nil {
		t.Errorf("TestAccept_Customers_FileHistory: الإيقاف بسببه ومنو ووكت — %v", last)
	}
	ch, _ := edit["changes"].(map[string]any)
	addr, _ := json.Marshal(ch["address"])
	if notes, _ := ch["notes"].([]any); len(notes) != 2 || notes[0] != "" || notes[1] != "يفضّل العصر" ||
		!strings.Contains(string(addr), "حي الحسين") || !strings.Contains(string(addr), "حي العباس") || ch["name"] != nil {
		t.Errorf("TestAccept_Customers_FileHistory: التعديل بالقديم والجديد للحقول اللي تغيّرت بس — %v", ch)
	}
}
