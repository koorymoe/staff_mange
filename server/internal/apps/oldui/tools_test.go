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
	u := e.Unit("field")
	pos := e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": u["field"], "kindCode": "technician", "code": "tech", "nameAr": "فني", "authorityRank": 10, "allowsMultiple": true})["id"].(string)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": tech, "positionId": pos, "startDate": apptest.Day(0)})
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

	// ── الجرد اليومي ──
	meter := e.Must(O, 201, "POST", "/api/v1/tools/items", map[string]any{"code": "meter", "nameAr": "ملتيميتر (تجربة)"})["id"].(string)
	e.Must(tok, 200, "PUT", "/api/v1/me/tools/personal", map[string]any{"toolId": meter, "qty": 2})
	pt := e.Must(tok, 200, "GET", "/api/v1/old/inventory/personal?employeeId="+tech, nil)["list"].([]any)
	if len(pt) != 1 || pt[0].(map[string]any)["name"] != "ملتيميتر (تجربة) ×2" {
		t.Fatalf("TestRule_OldUI_PersonalFromKit: %v", pt)
	}
	e.Expect(tok, 404, "GET", "/api/v1/old/inventory/personal?employeeId="+e.OwnerActor().ID, nil, "TestRule_OldUI_InventorySelfOnly")
	e.Must(tok, 201, "POST", "/api/v1/old/inventory/checks", map[string]any{"complete": false, "missingItems": "ملتيميتر (تجربة) ×2"})
	if m := e.Must(tok, 200, "GET", "/api/v1/me/tools", nil); len(m["shortages"].([]any)) != 1 {
		t.Fatalf("TestRule_OldUI_CheckOpensShortage (الناقص بالجرد القديم = نقص بـv2): %v", m["shortages"])
	}
	if c := e.Must(tok, 200, "GET", "/api/v1/old/inventory/checks/mine", nil); c["complete"] != false {
		t.Errorf("checks/mine: %v", c)
	}
	e.Expect(tok, 400, "POST", "/api/v1/old/inventory/requests", map[string]any{"toolId": meter, "reason": "OTHER", "employeeId": tech}, "سبب آخر بلا شرح")
	q := e.Must(tok, 201, "POST", "/api/v1/old/inventory/requests", map[string]any{"toolId": meter, "reason": "WORN", "employeeId": tech})
	if q["status"] != "PENDING" || q["reason"] != "WORN" {
		t.Errorf("TestRule_OldUI_ToolRequestToV2: %v", q)
	}
}
