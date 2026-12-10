package tools_test

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"alamani/internal/apps/files"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/tools"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

func TestTools(t *testing.T) {
	var ts *tools.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		notifications.Mount(rt, notifications.NewService(e.DB))
		ts = tools.New(e.DB, wf, files.New(e.DB, t.TempDir()))
		tools.Mount(rt, ts)
	})
	O, ctx := e.Owner, context.Background()

	// ── الهيكل: العُدد والمركبات (رئيس + عضو)، المخزن (عضوين)، الفنيين ──
	u := e.Unit("ops_fleet", "supply_procurement", "field")
	pos := func(unit, kind, code string, rank int) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": rank, "allowsMultiple": true})["id"].(string)
	}
	fleetHead, fleetMember := pos(u["ops_fleet"], "unit_manager", "fleet_head", 60), pos(u["ops_fleet"], "employee", "fleet_member", 10)
	storePos, techPos := pos(u["supply_procurement"], "employee", "store_member", 10), pos(u["field"], "technician", "tech", 10)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	for p, r := range map[string]string{fleetMember: role("kits", "tools.kits"), storePos: role("store", "tools.store")} {
		e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": p, "roleId": r, "scope": "unit"})
	}
	assign := func(acc, p string) {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}
	ali, aliTok := e.Staff("ali", "علي") // رئيس العُدد
	_, nourTok := e.Staff("nour", "نور") // عضو العُدد
	s1, s1Tok := e.Staff("store1", "مخزن ١")
	s2, s2Tok := e.Staff("store2", "مخزن ٢")
	t1, t1Tok := e.Staff("tech1", "فني ١")
	t2, t2Tok := e.Staff("tech2", "فني ٢")
	assign(ali, fleetHead)
	assign(func() string {
		var id string
		e.DB.QueryRow(`SELECT id FROM accounts WHERE username = 'nour'`).Scan(&id)
		return id
	}(), fleetMember)
	assign(s1, storePos)
	assign(s2, storePos)
	assign(t1, techPos)

	// ── ١.١ الأدوات والعدة القياسية لنوع المنصب ──
	tool := func(code, name string) string {
		return e.Must(nourTok, 201, "POST", "/api/v1/tools/items", map[string]any{"code": code, "nameAr": name})["id"].(string)
	}
	e.Expect(t1Tok, 404, "POST", "/api/v1/tools/items", map[string]any{"code": "x1", "nameAr": "أداة"}, "الفني يضيف أدوات")
	drill, ladder, meter := tool("drill", "دريل"), tool("ladder", "سلّم"), tool("meter", "ميزان ماء")
	e.Must(nourTok, 200, "PUT", "/api/v1/tools/kits/technician", map[string]any{"lines": []map[string]any{{"toolId": drill, "qty": 1}, {"toolId": ladder, "qty": 1}}})
	mine := func(tok string) map[string]any { return e.Must(tok, 200, "GET", "/api/v1/me/tools", nil) }
	if n := len(mine(t1Tok)["expected"].([]any)); n != 2 {
		t.Errorf("TestRule_1_1_KitByPositionKind: %d", n)
	}
	if n := len(mine(t2Tok)["expected"].([]any)); n != 0 {
		t.Errorf("بلا منصب فني = بلا عدة: %d", n)
	}
	assign(t2, techPos) // ١.١ ينطبق فوراً على الجديد
	if n := len(mine(t2Tok)["expected"].([]any)); n != 2 {
		t.Errorf("TestRule_1_1_AppliesToNewcomer: %d", n)
	}
	e.Must(t1Tok, 200, "PUT", "/api/v1/me/tools/personal", map[string]any{"toolId": meter, "qty": 1})
	if n := len(mine(t1Tok)["expected"].([]any)); n != 3 {
		t.Errorf("TestRule_1_1_PersonalExtra: %d", n)
	}

	// ── ١.٢ الجرد مرة باليوم، والناقص يصير نقص (١.٣) ──
	e.Expect(t1Tok, 400, "POST", "/api/v1/me/tools/check", map[string]any{"lines": []map[string]any{{"toolId": drill, "present": 1}}}, "جرد ناقص أدوات")
	r := e.Must(t1Tok, 200, "POST", "/api/v1/me/tools/check", map[string]any{"lines": []map[string]any{{"toolId": drill, "present": 1}, {"toolId": ladder, "present": 0}, {"toolId": meter, "present": 1}}})
	if r["shortages"].(float64) != 1 {
		t.Errorf("TestRule_1_3_MissingBecomesShortage: %v", r)
	}
	e.Expect(t1Tok, 400, "POST", "/api/v1/me/tools/check", map[string]any{"lines": []map[string]any{{"toolId": drill, "present": 1}, {"toolId": ladder, "present": 1}, {"toolId": meter, "present": 1}}}, "TestRule_1_2_OncePerDay")
	tx, _ := e.DB.BeginTx(ctx, nil)
	missing, err := ts.Missing(ctx, tx, []string{t1, t2, s1}, clock.Day(time.Now()))
	tx.Rollback()
	if err != nil || len(missing) != 1 || missing[0] != "فني ٢" {
		t.Errorf("TestRule_1_2_DepartureNeedsCheck (منو ما جرد وعنده عدة): %v %v", missing, err)
	}
	sh := e.Must(nourTok, 200, "GET", "/api/v1/tools/shortages", nil)["list"].([]any)
	if len(sh) != 1 || sh[0].(map[string]any)["priority"] != "normal" || sh[0].(map[string]any)["tool"] != "سلّم" {
		t.Fatalf("النقص بأولوية محسوبة (بلا شغل = عادي): %v", sh)
	}
	shID := sh[0].(map[string]any)["id"].(string)
	// «جرد الأدوات» القديم: نتائج جرد اليوم — الفني الأول جرد وناقصه سلّم واحد
	ov := e.Must(nourTok, 200, "GET", "/api/v1/tools/overview", nil)
	if cs := ov["checks"].([]any); len(cs) < 1 || cs[0].(map[string]any)["missing"].(float64) != 1 {
		t.Errorf("نتائج جرد اليوم: %v", ov["checks"])
	}
	e.Expect(t1Tok, 404, "GET", "/api/v1/tools/overview", nil, "الفني ما يشوف جرد الكل")
	e.Expect(nourTok, 400, "POST", "/api/v1/tools/shortages/"+shID, map[string]any{"priority": "critical"}, "أولوية غلط")
	e.Must(nourTok, 200, "POST", "/api/v1/tools/shortages/"+shID, map[string]any{"priority": "urgent", "note": "عنده شغل كبير"})
	if p := e.Must(nourTok, 200, "GET", "/api/v1/tools/shortages", nil)["list"].([]any)[0].(map[string]any); p["priority"] != "urgent" || p["manualPriority"] != true {
		t.Errorf("TestRule_1_3_ManualPriority: %v", p)
	}
	// باچر: الجرد لگى السلّم ← النقص ينغلق لحاله
	ts.Now = func() time.Time { return time.Now().AddDate(0, 0, 1) }
	e.Must(t1Tok, 200, "POST", "/api/v1/me/tools/check", map[string]any{"lines": []map[string]any{{"toolId": drill, "present": 1}, {"toolId": ladder, "present": 1}, {"toolId": meter, "present": 1}}})
	ts.Now = time.Now
	if res := e.Must(nourTok, 200, "GET", "/api/v1/tools/shortages?status=resolved", nil)["list"].([]any); len(res) != 1 || res[0].(map[string]any)["resolution"] != "found" {
		t.Errorf("TestRule_1_3_AutoCloseWhenFound: %v", res)
	}

	// ── ١.٤ طلب الأداة: العُدد يوافق (مسار مرسوم)، المخزن يصرف أو يحوّل للشراء ──
	e.Expect(t1Tok, 400, "POST", "/api/v1/me/tools/requests", map[string]any{"toolId": ladder, "reasonCode": "because"}, "سبب مو من القائمة")
	e.Expect(t1Tok, 400, "POST", "/api/v1/me/tools/requests", map[string]any{"toolId": ladder, "reasonCode": "other"}, "سبب آخر بلا شرح")
	req1 := e.Must(t1Tok, 201, "POST", "/api/v1/me/tools/requests", map[string]any{"toolId": ladder, "reasonCode": "damaged"})["id"].(string)
	req2 := e.Must(t1Tok, 201, "POST", "/api/v1/me/tools/requests", map[string]any{"toolId": drill, "reasonCode": "lost"})["id"].(string)
	tasks := e.Must(aliTok, 200, "GET", "/api/v1/me/approvals/tasks", nil)["list"].([]any)
	if len(tasks) != 2 {
		t.Fatalf("TestRule_1_4_FleetHeadApproves (المسار المرسوم ops_fleet): %v", tasks)
	}
	for _, tk := range tasks {
		e.Must(aliTok, 200, "POST", "/api/v1/me/approvals/tasks/"+tk.(map[string]any)["id"].(string)+"/decide", map[string]string{"decision": "approve"})
	}
	e.Expect(t1Tok, 404, "POST", "/api/v1/tools/requests/"+req1+"/dispense", map[string]any{}, "الفني يصرف")
	code, out := e.Call(s1Tok, "POST", "/api/v1/tools/requests/"+req1+"/dispense", map[string]any{})
	if code != 400 || !strings.Contains(out["error"].(string), "ما يكفي") {
		t.Errorf("TestRule_1_6_NoNegativeStock: %d %v", code, out)
	}
	e.Must(s1Tok, 200, "POST", "/api/v1/tools/requests/"+req1+"/dispense", map[string]any{"toPurchase": true})
	e.Expect(s1Tok, 400, "POST", "/api/v1/tools/requests/"+req1+"/dispense", map[string]any{}, "TestRule_1_4_DecidedIsFinal")
	e.Must(s1Tok, 200, "POST", "/api/v1/tools/store/"+drill+"/receive", map[string]any{"qty": 3})
	e.Must(s1Tok, 200, "POST", "/api/v1/tools/requests/"+req2+"/dispense", map[string]any{})
	balance := func(id string) float64 {
		for _, x := range e.Must(s1Tok, 200, "GET", "/api/v1/tools/store", nil)["tools"].([]any) {
			if m := x.(map[string]any); m["id"] == id {
				return m["inStore"].(float64)
			}
		}
		return -1
	}
	if b := balance(drill); b != 2 {
		t.Errorf("الصرف ينقص الرصيد: %v", b)
	}
	e.Expect(s1Tok, 400, "POST", "/api/v1/tools/store/"+drill+"/receive", map[string]any{"qty": -1, "adjust": true}, "تسوية بلا سبب")
	e.Expect(s1Tok, 400, "POST", "/api/v1/tools/store/"+drill+"/receive", map[string]any{"qty": -5, "adjust": true, "reason": "جرد"}, "تسوية تنزل تحت الصفر")

	// ── ١.٥ العهدة: ياخذ، يسلّم بصورة، والمخزن يدقق (مو نفسه) — والإرجاع يزيد واحد بالضبط (١.٦) ──
	due := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	e.Expect(t1Tok, 400, "POST", "/api/v1/me/tools/custody", map[string]any{"toolId": drill, "due": time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)}, "وقت إرجاع بالماضي")
	c1 := e.Must(t1Tok, 201, "POST", "/api/v1/me/tools/custody", map[string]any{"toolId": drill, "due": due})["id"].(string)
	cs := e.Must(s1Tok, 201, "POST", "/api/v1/me/tools/custody", map[string]any{"toolId": drill, "due": due})["id"].(string) // عضو المخزن ياخذ لنفسه
	if b := balance(drill); b != 0 {
		t.Errorf("العهدة تنقص المخزن: %v", b)
	}
	code, out = e.Call(t2Tok, "POST", "/api/v1/me/tools/custody", map[string]any{"toolId": drill, "due": due})
	if code != 400 {
		t.Errorf("عهدة من مخزن فاضي: %d %v", code, out)
	}
	jpeg := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte{7}, 100)...)
	ret := func(tok, id string, want int) {
		t.Helper()
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("photo", "tool.jpg")
		fw.Write(jpeg)
		mw.Close()
		req := httptest.NewRequest("POST", "/api/v1/me/tools/custody/"+id+"/return", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		e.Srv.ServeHTTP(w, req)
		if w.Code != want {
			var m map[string]any
			json.Unmarshal(w.Body.Bytes(), &m)
			t.Fatalf("إرجاع %s: %d %v", id, w.Code, m)
		}
	}
	ret(t2Tok, c1, 404) // مو عهدته
	ret(t1Tok, c1, 200)
	ret(t1Tok, c1, 400) // سلّمها قبل
	e.Expect(s1Tok, 400, "POST", "/api/v1/tools/custody/"+c1+"/verify", map[string]any{"ok": false}, "رفض بلا سبب")
	e.Must(s1Tok, 200, "POST", "/api/v1/tools/custody/"+c1+"/verify", map[string]any{"ok": false, "reason": "الدريل مو نفسه"})
	if c := mine(t1Tok)["custody"].([]any)[0].(map[string]any); c["status"] != "out" {
		t.Errorf("TestRule_1_5_RejectedReturnBackToCustody: %v", c["status"])
	}
	ret(t1Tok, c1, 200)
	e.Must(s1Tok, 200, "POST", "/api/v1/tools/custody/"+c1+"/verify", map[string]any{"ok": true})
	if b := balance(drill); b != 1 {
		t.Errorf("TestRule_1_6_ReturnAddsExactlyOne: %v", b)
	}
	ret(s1Tok, cs, 200)
	code, out = e.Call(s1Tok, "POST", "/api/v1/tools/custody/"+cs+"/verify", map[string]any{"ok": true})
	if code != 400 {
		t.Errorf("TestRule_1_5_NoSelfVerify: %d %v", code, out)
	}
	e.Must(s2Tok, 200, "POST", "/api/v1/tools/custody/"+cs+"/verify", map[string]any{"ok": true})
	if b := balance(drill); b != 2 {
		t.Errorf("بعد الإرجاعين: %v", b)
	}

	// ── الحراسة بالقاعدة ──
	for why, q := range map[string]string{
		"تعديل حركة":          `UPDATE tool_moves SET delta = 5`,
		"حذف حركة":            `DELETE FROM tool_moves`,
		"رصيد تحت الصفر":      `INSERT INTO tool_moves (tool_id, delta, kind) VALUES ('` + drill + `', -10, 'issue')`,
		"إعادة طلب محسوم":     `UPDATE tool_requests SET status = 'approved' WHERE id = '` + req1 + `'`,
		"حذف طلب":             `DELETE FROM tool_requests WHERE id = '` + req2 + `'`,
		"تدقيق نفسه بالقاعدة": `INSERT INTO tool_custody (tool_id, account_id, due_at, status, photo_id, verified_by) SELECT '` + drill + `', '` + s1 + `', now() + interval '1 day', 'returned', photo_id, '` + s1 + `' FROM tool_custody WHERE id = '` + cs + `'`,
	} {
		if _, err := e.DB.Exec(q); err == nil {
			t.Errorf("TestRule_DBGuard: %s مشى", why)
		}
	}

	// ── ٤.١ ملخص المخازن اليومي: بعد 11، مرة باليوم ──
	c3 := e.Must(t2Tok, 201, "POST", "/api/v1/me/tools/custody", map[string]any{"toolId": drill, "due": due})["id"].(string)
	tx2, _ := e.DB.Begin()
	tx2.Exec(`SET LOCAL session_replication_role = replica`)
	tx2.Exec(`UPDATE tool_custody SET taken_at = now() - interval '3 days', due_at = now() - interval '1 day' WHERE id = $1`, c3)
	tx2.Commit()
	// مادة مخزن بحد ورصيد صفر ← تنعد بالملخص (المخزن ٢.٤)
	e.DB.Exec(`INSERT INTO stock_products (code, name_ar, min_qty) VALUES ('CAM1', 'كاميرا', 2)`)
	by, bm, bd := time.Now().In(clock.Baghdad).Date() // يوم بغداد (بعد نص الليل UTC بعده باليوم اللي فات)
	noon := time.Date(by, bm, bd, 12, 0, 0, 0, clock.Baghdad)
	ts.Now = func() time.Time { return noon }
	sum, sent, err := ts.DailySummary(ctx)
	if err != nil || !sent || sum.OverdueCustody != 1 || sum.BelowMin != 1 {
		t.Errorf("TestRule_4_1_DailySummary: %+v %v %v", sum, sent, err)
	}
	if _, sent2, _ := ts.DailySummary(ctx); sent2 {
		t.Error("TestRule_4_1_OncePerDay")
	}
	ts.Now = func() time.Time { return noon.Add(-2 * time.Hour) }
	if _, sent3, _ := ts.DailySummary(ctx); sent3 {
		t.Error("قبل 11 ما ينرسل")
	}

	// مراجعة الهجوم C32 (القاعدة الثابتة): كل تبليغ عُدد يودي المستلم لصفحة يحمل فعلها —
	// المخزن (tools.store بلا tools.kits) ← «مخزن الأدوات»، مو «العُدد».
	pageAction := map[string]string{"/admin/tool-store": "tools.store", "/admin/tools": "tools.kits", "/me/tools": "tools.my"}
	rows, err := e.DB.Query(`SELECT n.account_id, n.link, a.is_owner, n.title FROM notifications n JOIN accounts a ON a.id = n.account_id WHERE n.category = 'tools'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	storeLinks := 0
	for rows.Next() {
		var acc, link, title string
		var owner bool
		rows.Scan(&acc, &link, &owner, &title)
		act, ok := pageAction[strings.SplitN(link, "?", 2)[0]]
		if !ok {
			t.Errorf("TestFix_C32: رابط مو صفحة معروفة %q (%s)", link, title)
			continue
		}
		if acc == s1 || acc == s2 {
			storeLinks++
		}
		if owner || act == "tools.my" {
			continue
		}
		var holds bool
		e.DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM authz_live_grants($1, $2) g WHERE g.action = $3)`, acc, apptest.Day(0), act).Scan(&holds)
		if !holds {
			t.Errorf("TestFix_C32_StoreLinkOpenable: «%s» يودي %s والمستلم ما عنده %s", title, link, act)
		}
	}
	if storeLinks == 0 {
		t.Error("TestFix_C32: المخزن ما توصله تبليغات؟")
	}
}
