package plansets_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"testing"

	"alamani/internal/apps/files"
	"alamani/internal/apps/plansets"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// rules/PLAN-SETS.md — سيت المخططات.
func TestPlanSets(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		plansets.Mount(rt, plansets.New(e.DB, files.New(e.DB, t.TempDir())))
	})
	O := e.Owner
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	grant := func(acc, roleID string) {
		e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": acc, "roleId": roleID, "scope": "global", "startDate": apptest.Day(0), "reason": "اختبار"})
	}
	eng, engTok := e.Staff("eng", "المهندسة زينب")
	viewer, viewTok := e.Staff("viewer", "المحاسب")
	_, nobodyTok := e.Staff("nobody", "موظف")
	grant(eng, role("ps_m", "plansets.manage", "plansets.view"))
	grant(viewer, role("ps_v", "plansets.view"))

	e.Expect(nobodyTok, 404, "GET", "/api/v1/plansets", nil, "بلا صلاحية = مو موجود")
	e.Expect(viewTok, 404, "POST", "/api/v1/plansets", map[string]any{"title": "بيت"}, "الشوف ما يفتح سيت")
	e.Expect(engTok, 400, "POST", "/api/v1/plansets", map[string]any{"title": "x"}, "TestRule_1_1_Title")
	e.Expect(engTok, 400, "POST", "/api/v1/plansets", map[string]any{"title": "بيت", "projectId": "00000000-0000-0000-0000-000000000000"}, "TestRule_1_1_ProjectExists")
	e.Expect(engTok, 400, "POST", "/api/v1/plansets", map[string]any{"title": "بيت", "bogus": 1}, "قراءة صارمة")
	set := e.Must(engTok, 201, "POST", "/api/v1/plansets", map[string]any{"title": "بيت أبو أحمد — المنصور", "site": "بغداد — المنصور"})["id"].(string)

	upload := func(tok, typ string, want int) string {
		t.Helper()
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		mw.WriteField("type", typ)
		mw.WriteField("scale", "1:100")
		fw, _ := mw.CreateFormFile("file", "plan.pdf")
		fw.Write([]byte("%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF"))
		mw.Close()
		req := httptest.NewRequest("POST", "/api/v1/plansets/"+set+"/files", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		e.Srv.ServeHTTP(w, req)
		var m map[string]any
		json.Unmarshal(w.Body.Bytes(), &m)
		if w.Code != want {
			t.Fatalf("رفع %s: %d %v", typ, w.Code, m)
		}
		id, _ := m["id"].(string)
		return id
	}
	upload(engTok, "11.1", 400) // TestRule_1_2_CatalogOnly
	upload(viewTok, "1.1", 404) // الشوف ما يرفع
	f1 := upload(engTok, "1.1", 201)
	upload(engTok, "3.6", 201)

	d := e.Must(viewTok, 200, "GET", "/api/v1/plansets/"+set, nil)
	items := d["items"].([]any)
	if len(items) != 2 || d["code"] != "PS-0001" || items[0].(map[string]any)["by"] != "المهندسة زينب" || d["createdBy"] != "المهندسة زينب" {
		t.Fatalf("TestRule_3_1_Package: %v", d)
	}
	if c, _ := e.Call(viewTok, "GET", "/api/v1/plansets/files/"+f1, nil); c != 200 {
		t.Errorf("الشوف يفتح الملف: %d", c)
	}
	e.Expect(engTok, 400, "POST", "/api/v1/plansets/files/"+f1+"/remove", map[string]any{"reason": ""}, "TestRule_2_1_RemoveNeedsReason")
	e.Must(engTok, 200, "POST", "/api/v1/plansets/files/"+f1+"/remove", map[string]any{"reason": "نسخة غلط"})
	e.Expect(viewTok, 404, "GET", "/api/v1/plansets/files/"+f1, nil, "المشال ما ينفتح")
	if _, err := e.DB.Exec(`UPDATE plan_files SET title = 'x' WHERE id = $1`, f1); err == nil {
		t.Error("TestRule_2_1_Immutable: المشال تعدّل")
	}
	if _, err := e.DB.Exec(`DELETE FROM plan_sets`); err == nil {
		t.Error("TestRule_1_3_NoDelete")
	}
	e.Expect(engTok, 400, "POST", "/api/v1/plansets/"+set+"/archive", map[string]any{"reason": ""}, "TestRule_1_3_ArchiveReason")
	e.Must(engTok, 200, "POST", "/api/v1/plansets/"+set+"/archive", map[string]any{"reason": "الزبون ألغى"})
	upload(engTok, "2.1", 404) // المؤرشف ما ينرفع بيه
	l := e.Must(viewTok, 200, "GET", "/api/v1/plansets?archived=1", nil)["list"].([]any)
	if len(l) != 1 {
		t.Errorf("المؤرشف: %v", l)
	}
}
