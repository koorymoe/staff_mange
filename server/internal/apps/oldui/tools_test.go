package oldui_test

import (
	"encoding/base64"
	"testing"

	"alamani/internal/apps/files"
	"alamani/internal/apps/oldui"
	"alamani/internal/apps/tools"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// عهدة الأدوات من الشاشة القديمة: نفس خدمة tools بـv2 (الأخذ بوقته الحقيقي، الإرجاع بصورة، التدقيق من المخزن).
func TestOldUIToolCustody(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		tools.Mount(rt, tools.New(e.DB, wf, files.New(e.DB, t.TempDir())))
		oldui.Mount(rt, oldui.New(e.DB, e.Eng))
	})
	O := e.Owner
	drill := e.Must(O, 201, "POST", "/api/v1/tools/items", map[string]any{"code": "drill", "nameAr": "دريل (تجربة)"})["id"].(string)
	e.Must(O, 200, "POST", "/api/v1/tools/store/"+drill+"/receive", map[string]any{"qty": 2})

	tech, tok := e.Staff("oldtech", "فني تجربة")
	r := e.Must(tok, 200, "GET", "/api/v1/old/tool-custody", nil)
	if r["canManage"] != false || len(r["tools"].([]any)) != 1 || r["tools"].([]any)[0].(map[string]any)["available"].(float64) != 2 {
		t.Fatalf("TestRule_OldUI_ToolsShape (الفني يشوف أدوات المخزن وما يدير): %v", r)
	}
	// باسم غيره = مرفوض بسبب واضح
	e.Expect(tok, 400, "POST", "/api/v1/old/tool-custody/take", map[string]any{"toolId": drill, "employeeId": e.OwnerActor().ID}, "TestRule_OldUI_CustodySelfOnly")
	r = e.Must(tok, 200, "POST", "/api/v1/old/tool-custody/take", map[string]any{"toolId": drill, "takenAt": "2020-01-01T00:00:00Z", "employeeId": tech})
	mine := r["mine"].([]any)
	if len(mine) != 1 || mine[0].(map[string]any)["takenAt"].(string) < "2026" {
		t.Fatalf("TestRule_OldUI_TakenAtReal (وقت الأخذ = وقت الضغط، مو المكتوب): %v", mine)
	}
	id := mine[0].(map[string]any)["id"].(string)
	e.Expect(tok, 400, "POST", "/api/v1/old/tool-custody/"+id+"/return", map[string]any{"photo": "https://x/y.jpg"}, "TestRule_OldUI_ReturnNeedsPhoto")
	png := "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\n0000000000000000"))
	r = e.Must(tok, 200, "POST", "/api/v1/old/tool-custody/"+id+"/return", map[string]any{"photo": png, "note": ""})
	if r["mine"].([]any)[0].(map[string]any)["returnRequestedAt"] == nil {
		t.Fatalf("الإرجاع لازم ينتظر التدقيق: %v", r)
	}
	e.Expect(tok, 404, "POST", "/api/v1/old/tool-custody/"+id+"/verify", map[string]any{"ok": true}, "TestRule_OldUI_VerifyStoreOnly")
	all := e.Must(O, 200, "GET", "/api/v1/old/tool-custody", nil)
	if all["canManage"] != true || len(all["all"].([]any)) != 1 {
		t.Fatalf("المخزن يشوف العهد: %v", all)
	}
	e.Must(O, 200, "POST", "/api/v1/old/tool-custody/"+id+"/verify", map[string]any{"ok": true})
	if r = e.Must(tok, 200, "GET", "/api/v1/old/tool-custody", nil); len(r["mine"].([]any)) != 0 {
		t.Errorf("بعد التدقيق ترجع للمخزن: %v", r)
	}
}
