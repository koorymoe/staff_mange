package design_test

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"testing"
	"time"

	"alamani/internal/apps/design"
	"alamani/internal/apps/files"
	"alamani/internal/apps/notifications"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// rules/DESIGN-WORK.md — صيت التصاميم.
func TestDesignSets(t *testing.T) {
	now := time.Now()
	var svc *design.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		notifications.Mount(rt, notifications.NewService(e.DB))
		svc = design.New(e.DB, files.New(e.DB, t.TempDir()))
		svc.Now = func() time.Time { return now }
		design.Mount(rt, svc)
	})
	O, ctx := e.Owner, context.Background()
	day := func(n int) string { return clock.Format(clock.Day(now).AddDate(0, 0, n)) }
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	grant := func(acc, roleID string) {
		e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": acc, "roleId": roleID, "scope": "global", "startDate": day(0), "reason": "اختبار"})
	}
	ali, aliTok := e.Staff("ali", "علي")
	sara, saraTok := e.Staff("sara", "سارة")
	head, headTok := e.Staff("head", "رئيس التصميم")
	nobody, _ := e.Staff("nobody", "موظف")
	rev2, rev2Tok := e.Staff("rev2", "مراجع ثاني")
	worker := role("d_work", "design.work")
	grant(ali, worker)
	grant(sara, worker)
	grant(head, role("d_head", "design.manage", "design.review", "design.work"))
	grant(rev2, role("d_rev", "design.review"))
	notes := func(acc string) int {
		var n int
		e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND category = 'design'`, acc).Scan(&n)
		return n
	}

	// ── ١ الصيت والتخصصات ──
	e.Expect(aliTok, 404, "GET", "/api/v1/design/sets", nil, "المصمم ما يشوف كل الصيتات")
	e.Expect(headTok, 400, "POST", "/api/v1/design/sets", map[string]any{"title": "بيت أبو أحمد"}, "TestRule_1_2_NeedsDiscipline")
	e.Expect(headTok, 400, "POST", "/api/v1/design/sets", map[string]any{"title": "بيت أبو أحمد", "disciplines": []string{"arch", "arch"}}, "TestRule_1_2_NoDuplicates")
	e.Expect(headTok, 400, "POST", "/api/v1/design/sets", map[string]any{"title": "بيت أبو أحمد", "disciplines": []string{"plumbing"}}, "TestRule_1_2_KnownOnly")
	set := e.Must(headTok, 201, "POST", "/api/v1/design/sets", map[string]any{"title": "بيت أبو أحمد", "disciplines": []string{"arch", "electrical"}})["id"].(string)
	e.Must(headTok, 200, "POST", "/api/v1/design/sets/"+set+"/disciplines", map[string]any{"code": "cameras"})
	e.Expect(headTok, 404, "POST", "/api/v1/design/sets/00000000-0000-0000-0000-000000000000/disciplines", map[string]any{"code": "arch"}, "صيت مو موجود = 404")
	e.Expect(headTok, 400, "POST", "/api/v1/design/sets/"+set+"/disciplines", map[string]any{"code": "cameras"}, "التخصص موجود")
	full := e.Must(headTok, 200, "GET", "/api/v1/design/sets/"+set, nil)
	secs := map[string]string{}
	for _, x := range full["sections"].([]any) {
		m := x.(map[string]any)
		secs[m["discipline"].(string)] = m["id"].(string)
	}
	if len(secs) != 3 || full["code"] != "DS-0001" {
		t.Fatalf("TestRule_1_1_Set: %v", full)
	}
	arch, elec, cam := secs["arch"], secs["electrical"], secs["cameras"]

	// ── ٢.١ التكليف ──
	assign := func(sec, to, due, reason string) (int, map[string]any) {
		return e.Call(headTok, "POST", "/api/v1/design/sections/"+sec+"/assign", map[string]any{"assigneeId": to, "due": due, "reason": reason})
	}
	if c, _ := assign(arch, nobody, day(3), ""); c != 400 {
		t.Error("TestRule_2_1_DesignerOnly: انكلّف واحد بلا صلاحية مصمم")
	}
	if c, _ := assign(arch, ali, day(-1), ""); c != 400 {
		t.Error("TestRule_2_1_DueNotPast")
	}
	a0 := notes(ali)
	e.Must(headTok, 200, "POST", "/api/v1/design/sections/"+arch+"/assign", map[string]any{"assigneeId": ali, "due": day(0)}) // مراجعة: موعد اليوم چان ينرفض
	e.Must(headTok, 200, "POST", "/api/v1/design/sections/"+arch+"/assign", map[string]any{"assigneeId": ali, "due": day(2), "reason": "موعد أوسع"})
	e.Must(headTok, 200, "POST", "/api/v1/design/sections/"+elec+"/assign", map[string]any{"assigneeId": ali, "due": day(1)})
	if notes(ali) != a0+3 {
		t.Error("TestRule_2_1_AssigneeNotified")
	}
	if c, _ := assign(elec, sara, day(1), ""); c != 400 {
		t.Error("TestRule_2_1_ReassignNeedsReason")
	}

	// ── ٢.٢ الشغل: المصمم على تخصصه بس ──
	e.Expect(saraTok, 404, "POST", "/api/v1/me/designs/"+arch+"/link", map[string]any{"url": "https://figma.com/x"}, "TestRule_2_2_OwnSectionOnly")
	e.Expect(aliTok, 400, "POST", "/api/v1/me/designs/"+arch+"/link", map[string]any{"url": "http://figma.com/x"}, "TestRule_2_2_HttpsOnly")
	e.Expect(aliTok, 400, "POST", "/api/v1/me/designs/"+arch+"/submit", nil, "TestRule_2_3_NeedsFile")
	link := e.Must(aliTok, 201, "POST", "/api/v1/me/designs/"+arch+"/link", map[string]any{"title": "المخطط", "url": "https://figma.com/file/abc"})["id"].(string)
	upload := func(tok, sec string, body []byte, want int) string {
		t.Helper()
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		mw.WriteField("title", "الواجهة")
		fw, _ := mw.CreateFormFile("file", "front.pdf")
		fw.Write(body)
		mw.Close()
		req := httptest.NewRequest("POST", "/api/v1/me/designs/"+sec+"/file", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		e.Srv.ServeHTTP(w, req)
		var m map[string]any
		json.Unmarshal(w.Body.Bytes(), &m)
		if w.Code != want {
			t.Fatalf("upload %s: %d (المتوقع %d) %v", sec, w.Code, want, m)
		}
		id, _ := m["id"].(string)
		return id
	}
	pdf := append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte{'x'}, 100)...)
	upload(aliTok, arch, []byte("not a pdf at all"), 400)
	f1 := upload(aliTok, arch, pdf, 201)
	upload(saraTok, arch, pdf, 404)
	if c, _ := e.Call(saraTok, "GET", "/api/v1/me/designs/files/"+f1, nil); c != 404 {
		t.Error("TestRule_2_2_FileOwnOnly: غيره فتح الملف")
	}
	if c, _ := e.Call(aliTok, "GET", "/api/v1/me/designs/files/"+f1, nil); c != 200 {
		t.Errorf("المصمم ما فتح ملفه: %d", c)
	}
	e.Expect(aliTok, 400, "POST", "/api/v1/me/designs/files/"+link+"/remove", map[string]any{}, "TestRule_2_2_RemoveNeedsReason")
	e.Must(aliTok, 200, "POST", "/api/v1/me/designs/files/"+link+"/remove", map[string]any{"reason": "رابط قديم"})
	if _, err := e.DB.Exec(`DELETE FROM design_files WHERE id = $1`, f1); err == nil {
		t.Error("TestRule_2_2_NoDelete")
	}

	// ── ٢.٣ الإرسال ← الرؤساء يتبلّغون، والمرسل يتقفل ──
	h0 := notes(head)
	e.Must(aliTok, 200, "POST", "/api/v1/me/designs/"+arch+"/submit", nil)
	if notes(head) != h0+1 {
		t.Error("TestRule_2_3_ReviewersNotified")
	}
	upload(aliTok, arch, pdf, 400)
	if c, _ := assign(arch, sara, day(5), "تبديل"); c != 400 {
		t.Error("TestRule_2_1_NoReassignInReview")
	}

	// ── ٢.٤ المراجعة ──
	e.Expect(aliTok, 404, "POST", "/api/v1/design/review/"+arch, map[string]any{"decision": "approve"}, "المصمم ما يعتمد")
	e.Expect(headTok, 400, "POST", "/api/v1/design/review/"+arch, map[string]any{"decision": "return", "note": "غلط"}, "TestRule_2_4_ReturnNeedsNote")
	e.Expect(headTok, 400, "POST", "/api/v1/design/review/"+elec, map[string]any{"decision": "approve"}, "TestRule_2_4_ApproveFromReviewOnly")
	a1 := notes(ali)
	e.Must(headTok, 200, "POST", "/api/v1/design/review/"+arch, map[string]any{"decision": "return", "note": "الأبعاد ناقصة بالواجهة"})
	if notes(ali) != a1+1 {
		t.Error("TestRule_2_4_AssigneeNotified")
	}
	upload(aliTok, arch, pdf, 201) // الراجع ينشغل عليه
	e.Must(aliTok, 200, "POST", "/api/v1/me/designs/"+arch+"/submit", nil)
	e.Must(headTok, 200, "POST", "/api/v1/design/review/"+arch, map[string]any{"decision": "approve"})
	if c, _ := e.Call(headTok, "GET", "/api/v1/design/review/files/"+f1, nil); c != 200 {
		t.Errorf("المراجع ما فتح الملف: %d", c)
	}
	// ما يراجع شغله هو
	e.Must(headTok, 200, "POST", "/api/v1/design/sections/"+cam+"/assign", map[string]any{"assigneeId": head, "due": day(4)})
	e.Must(headTok, 201, "POST", "/api/v1/me/designs/"+cam+"/link", map[string]any{"url": "https://figma.com/cam"})
	e.Must(headTok, 200, "POST", "/api/v1/me/designs/"+cam+"/submit", nil)
	e.Expect(headTok, 400, "POST", "/api/v1/design/review/"+cam, map[string]any{"decision": "approve"}, "TestRule_2_4_NotOwnWork")
	// مراجعة 12-04: ينرجع، ينتقل لعلي، علي يرسل ملفات رئيس التصميم نفسها ← رئيس التصميم بعده ما يعتمدها، وعلي ما يشيل ملفات غيره
	e.Must(rev2Tok, 200, "POST", "/api/v1/design/review/"+cam, map[string]any{"decision": "return", "note": "ناقصة الزوايا"})
	e.Must(headTok, 200, "POST", "/api/v1/design/sections/"+cam+"/assign", map[string]any{"assigneeId": ali, "due": day(4), "reason": "رئيس التصميم مشغول"})
	var headFile string
	e.DB.QueryRow(`SELECT id FROM design_files WHERE section_id = $1 AND removed_at IS NULL`, cam).Scan(&headFile)
	e.Expect(aliTok, 400, "POST", "/api/v1/me/designs/files/"+headFile+"/remove", map[string]any{"reason": "مو مالتي"}, "TestRule_2_2_RemoveOwnFilesOnly")
	e.Must(aliTok, 200, "POST", "/api/v1/me/designs/"+cam+"/submit", nil)
	e.Expect(headTok, 400, "POST", "/api/v1/design/review/"+cam, map[string]any{"decision": "approve"}, "TestRule_2_4_NotOwnFiles")
	if l := e.Must(headTok, 200, "GET", "/api/v1/design/review", nil)["list"].([]any); len(l) != 2 { // arch معتمد، cam بالمراجعة
		t.Errorf("قائمة المراجعة: %d", len(l))
	}

	// ── ٢.٥ فات الموعد: تنبيه مرة لكل موعد ──
	if n, _ := svc.Sweep(ctx); n != 0 {
		t.Error("قبل الموعد ماكو تنبيه")
	}
	now = now.AddDate(0, 0, 2)
	a2 := notes(ali)
	if n, _ := svc.Sweep(ctx); n != 1 || notes(ali) != a2+1 {
		t.Errorf("TestRule_2_5_Overdue: %d", n)
	}
	if n, _ := svc.Sweep(ctx); n != 0 {
		t.Error("TestRule_2_5_Once")
	}
	mine := e.Must(aliTok, 200, "GET", "/api/v1/me/designs", nil)["list"].([]any)
	if len(mine) != 3 {
		t.Errorf("تخصصاتي: %d", len(mine))
	}

	// ── ١.٣ الأرشفة: يطلع من شغل المصمم ──
	e.Expect(headTok, 400, "POST", "/api/v1/design/sets/"+set+"/archive", map[string]any{}, "TestRule_1_3_ArchiveNeedsReason")
	e.Must(headTok, 200, "POST", "/api/v1/design/sets/"+set+"/archive", map[string]any{"reason": "المشروع انلغى"})
	if l := e.Must(aliTok, 200, "GET", "/api/v1/me/designs", nil)["list"].([]any); len(l) != 0 {
		t.Error("TestRule_1_3_ArchivedHidden")
	}
	e.Expect(aliTok, 404, "POST", "/api/v1/me/designs/"+elec+"/link", map[string]any{"url": "https://figma.com/y"}, "TestRule_1_3_ArchivedLocked")
	if c, _ := e.Call(aliTok, "GET", "/api/v1/me/designs/files/"+f1, nil); c != 404 {
		t.Errorf("TestRule_1_3_ArchivedFilesHidden: %d", c)
	}
	if _, err := e.DB.Exec(`DELETE FROM design_sets WHERE id = $1`, set); err == nil {
		t.Error("TestRule_1_3_NoDelete")
	}
}

// TestRule_1_2_AllFifteen: كل تخصص من الـ15 ينفتح — «منظور 3D» (view3d) بيه رقم وكان قيد القاعدة يرفضه بـ400.
func TestRule_1_2_AllFifteen(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		design.Mount(rt, design.New(e.DB, files.New(e.DB, t.TempDir())))
	})
	all := make([]string, 0, len(design.Disciplines))
	for _, d := range design.Disciplines {
		all = append(all, d.Code)
	}
	if len(all) != 15 {
		t.Fatalf("التخصصات %d بدل 15", len(all))
	}
	set := e.Must(e.Owner, 201, "POST", "/api/v1/design/sets", map[string]any{"title": "صيت كل التخصصات", "disciplines": all})["id"].(string)
	var n int
	e.DB.QueryRow(`SELECT count(*) FROM design_sections WHERE set_id = $1`, set).Scan(&n)
	if n != 15 {
		t.Fatalf("انفتح %d تخصص بدل 15", n)
	}
	one := e.Must(e.Owner, 201, "POST", "/api/v1/design/sets", map[string]any{"title": "صيت معماري", "disciplines": []string{"arch"}})["id"].(string)
	e.Must(e.Owner, 200, "POST", "/api/v1/design/sets/"+one+"/disciplines", map[string]any{"code": "view3d"})
}
