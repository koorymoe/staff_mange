package workflow_test

import (
	"context"
	"database/sql"
	"testing"

	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

func init() {
	workflow.RegisterFlow(workflow.Flow{Code: "wftest.paths", App: "wftest", LabelAr: "إجازة بمسار", AmountLabel: "يوم",
		OnClose: func(ctx context.Context, tx *sql.Tx, r workflow.Request, o workflow.Outcome) error {
			outMu.Lock()
			outcomes[r.ID] = o
			outMu.Unlock()
			return nil
		}})
}

func TestApprovalPaths(t *testing.T) {
	var wf *workflow.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf = workflow.New(e.DB)
		workflow.Mount(rt, wf)
	})
	O := e.Owner
	ctx := context.Background()

	// ── الهيكل: الشركة ← (إدارة الصيانة ← الكاميرات) و(إدارة الكوادر ← وحدة الكوادر) ──
	v := e.Must(O, 201, "POST", "/api/v1/org/versions", map[string]string{"name": "هيكل"})
	vid := v["id"].(string)
	root := e.Must(O, 200, "GET", "/api/v1/org/tree?version="+vid, nil)["root"].(map[string]any)["id"].(string)
	unit := func(parent, typ, code string) string {
		return e.Must(O, 201, "POST", "/api/v1/org/units", map[string]any{"parentId": parent, "typeCode": typ, "code": code, "nameAr": "وحدة " + code})["id"].(string)
	}
	maint := unit(root, "division", "maint")
	cam := unit(maint, "unit", "cam")
	hrDiv := unit(root, "division", "hr")
	hrUnit := unit(hrDiv, "unit", "hr_staff")
	pos := func(unit, kind, code string, rank int, multi bool) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": rank, "allowsMultiple": multi})["id"].(string)
	}
	divMgr := pos(maint, "division_manager", "div_mgr", 80, false)
	camMgr := pos(cam, "unit_manager", "cam_mgr", 60, false)
	camTech := pos(cam, "technician", "cam_tech", 10, true)
	hrHead := pos(hrUnit, "unit_manager", "hr_head", 60, false)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+vid+"/activate", nil)

	sara, saraTok := e.Staff("sara", "سارة") // مدير إدارة الصيانة
	ali, aliTok := e.Staff("ali", "علي")     // رئيس الكاميرات
	omar, _ := e.Staff("omar", "عمر")        // فني
	hana, hanaTok := e.Staff("hana", "هناء") // رئيسة الكوادر
	for acc, p := range map[string]string{sara: divMgr, ali: camMgr, omar: camTech, hana: hrHead} {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}

	open := func(subject, path string, days int64) (string, error) {
		tx, _ := e.DB.BeginTx(ctx, nil)
		defer tx.Rollback()
		id, _, err := wf.Open(ctx, tx, core.Actor{Kind: core.Staff, ID: omar}, workflow.Start{Flow: "wftest.paths", SubjectType: "leave",
			SubjectID: subject, UnitID: cam, Title: "إجازة " + subject, Amount: &days, Path: path})
		if err != nil {
			return "", err
		}
		return id, tx.Commit()
	}
	mustOpen := func(subject, path string, days int64) string {
		t.Helper()
		id, err := open(subject, path, days)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	task := func(tok, id string) map[string]any {
		for _, x := range e.Must(tok, 200, "GET", "/api/v1/me/approvals/tasks", nil)["list"].([]any) {
			if m := x.(map[string]any); m["id"] == id {
				return m
			}
		}
		return nil
	}
	decide := func(tok string, want int, id, d, note, why string) {
		t.Helper()
		e.Expect(tok, want, "POST", "/api/v1/me/approvals/tasks/"+id+"/decide", map[string]string{"decision": d, "note": note}, why)
	}
	status := func(id string) string {
		var s string
		e.DB.QueryRow(`SELECT status FROM workflow_requests WHERE id = $1`, id).Scan(&s)
		return s
	}
	step := func(name, seat string, extra ...string) map[string]string {
		m := map[string]string{"name": name, "seat": seat}
		if len(extra) == 2 {
			m[extra[0]] = extra[1]
		}
		return m
	}

	// ── رسم المسار: للأدمن بس، وكل خطوة بكرسي صحيح ──
	e.Expect(aliTok, 404, "GET", "/api/v1/workflow/paths", nil, "علي يشوف المسارات")
	opts := e.Must(O, 200, "GET", "/api/v1/workflow/paths/options", nil)
	if len(opts["seats"].([]any)) != 6 || len(opts["positions"].([]any)) != 4 || len(opts["units"].([]any)) != 5 {
		t.Errorf("خيارات الرسم: %v", opts)
	}
	bad := map[string]any{
		"كرسي مو معروف":     []any{step("خطوة", "boss")},
		"نوع منصب مو موجود": []any{step("خطوة", "kind", "kind", "astronaut")},
		"منصب مو موجود":     []any{step("خطوة", "position", "position", "00000000-0000-0000-0000-000000000000")},
		"وحدة مو موجودة":    []any{step("خطوة", "unit", "unit", "no_such_unit")},
		"اسم خطوة قصير":     []any{step("خ", "unit_head")},
	}
	for why, steps := range bad {
		e.Expect(O, 400, "POST", "/api/v1/workflow/paths", map[string]any{"flow": "wftest.paths", "code": "leave_default", "nameAr": "مسار", "steps": steps}, why)
	}
	e.Expect(O, 400, "POST", "/api/v1/workflow/paths", map[string]any{"flow": "no.flow", "code": "x1", "nameAr": "مسار", "steps": []any{}}, "تطبيق مو موجود")
	e.Expect(O, 400, "POST", "/api/v1/workflow/paths", map[string]any{"flow": "wftest.paths", "code": "Bad Code", "nameAr": "مسار", "steps": []any{}}, "رمز غلط")

	v1 := e.Must(O, 201, "POST", "/api/v1/workflow/paths", map[string]any{"flow": "wftest.paths", "code": "leave_default", "nameAr": "إجازة — مسودة",
		"steps": []any{}})["id"].(string)
	e.Expect(O, 400, "POST", "/api/v1/workflow/paths/"+v1+"/publish", nil, "نشر بلا خطوات")
	e.Expect(O, 400, "POST", "/api/v1/workflow/paths", map[string]any{"flow": "wftest.paths", "code": "leave_default", "nameAr": "ثانية", "steps": []any{}}, "مسودتين لنفس الرمز")
	e.Must(O, 200, "PUT", "/api/v1/workflow/paths/"+v1, map[string]any{"nameAr": "الإجازة الافتراضية",
		"steps": []any{step("موافقة مدير الإدارة", "division_head"), step("تسجيل الكوادر", "position", "position", hrHead)}})
	if _, err := open("x0", "leave_default", 1); err == nil {
		t.Error("فتح طلب على مسار بعده مسودة")
	}
	e.Must(O, 200, "POST", "/api/v1/workflow/paths/"+v1+"/publish", nil)
	e.Expect(O, 400, "PUT", "/api/v1/workflow/paths/"+v1, map[string]any{"nameAr": "تعديل", "steps": []any{step("خطوة", "unit_head")}}, "تعديل المنشور")

	// ── كرسي «رئيس وحدة محددة» برمزها: يروح لوحدة غير وحدة الطالب (مثل «مكرر» ← مراقبة الوحدات) ──
	byUnit := e.Must(O, 201, "POST", "/api/v1/workflow/paths", map[string]any{"flow": "wftest.paths", "code": "by_unit", "nameAr": "برمز الوحدة",
		"steps": []any{step("الكوادر", "unit", "unit", "hr_staff")}})["id"].(string)
	e.Must(O, 200, "POST", "/api/v1/workflow/paths/"+byUnit+"/publish", nil)
	ru := mustOpen("u1", "by_unit", 1)
	if task(aliTok, ru) != nil || task(saraTok, ru) != nil || task(hanaTok, ru) == nil {
		t.Error("كرسي الوحدة المحددة: لازم يروح لرئيسة الكوادر بس")
	}
	decide(hanaTok, 200, ru, "approve", "", "هناء (رئيسة وحدة hr_staff)")
	if status(ru) != "approved" {
		t.Error("الموافقة بكرسي الوحدة")
	}
	if _, err := open("x0", "no_such_path", 1); err == nil {
		t.Error("رمز مسار مو موجود انقبل (لازم ما يرجع للسلسلة بصمت)")
	}

	// ── 1) مسار خطوتين: مدير الإدارة (سارة) ثم الكوادر (هناء) ──
	r1 := mustOpen("l1", "leave_default", 2)
	if task(aliTok, r1) != nil {
		t.Error("المسار يبدي بمدير الإدارة — علي ما يشوفه")
	}
	tk := task(saraTok, r1)
	if tk == nil || tk["pathName"] != "الإجازة الافتراضية" || tk["pathStep"].(float64) != 1 || tk["pathSteps"].(float64) != 2 {
		t.Fatalf("الخطوة الأولى عند سارة: %v", tk)
	}
	decide(saraTok, 200, r1, "approve", "", "سارة توافق (خطوة 1)")
	if status(r1) != "pending" || task(hanaTok, r1) == nil {
		t.Fatal("بعد الخطوة الأولى لازم يروح للكوادر")
	}
	decide(saraTok, 404, r1, "approve", "", "سارة مرة ثانية")
	decide(hanaTok, 200, r1, "approve", "", "هناء توافق (آخر خطوة)")
	if status(r1) != "approved" || outcome(r1) != workflow.Approved {
		t.Errorf("بعد آخر خطوة: %s / %q", status(r1), outcome(r1))
	}

	// ── 2) الإرجاع والرفض ──
	r2 := mustOpen("l2", "leave_default", 1)
	decide(saraTok, 400, r2, "return", "ارجع", "إرجاع من الخطوة الأولى")
	decide(saraTok, 200, r2, "approve", "", "سارة")
	decide(hanaTok, 400, r2, "return", "", "إرجاع بلا سبب")
	decide(hanaTok, 200, r2, "return", "التواريخ تتعارض ويا جدول الشفت", "هناء ترجعه")
	if tk := task(saraTok, r2); tk == nil || tk["pathStep"].(float64) != 1 {
		t.Fatalf("الإرجاع لازم يرجّعه لسارة بالخطوة 1: %v", tk)
	}
	decide(saraTok, 200, r2, "reject", "ما ينفع هالأسبوع", "سارة ترفض")
	if status(r2) != "rejected" || outcome(r2) != workflow.Rejected {
		t.Error("الرفض بالمسار")
	}

	// ── 3) نسخة جديدة: القديمة تنأرشف، والطلب المفتوح يكمل على نسخته ──
	r3 := mustOpen("l3", "leave_default", 1)
	decide(saraTok, 200, r3, "approve", "", "سارة (r3 على النسخة 1)")
	v2 := e.Must(O, 201, "POST", "/api/v1/workflow/paths", map[string]any{"flow": "wftest.paths", "code": "leave_default", "nameAr": "الإجازة — ثلاث خطوات",
		"steps": []any{step("رئيس الوحدة", "unit_head"), step("مدير الإدارة", "kind", "kind", "division_manager"), step("الكوادر", "position", "position", hrHead)}})["id"].(string)
	e.Must(O, 200, "POST", "/api/v1/workflow/paths/"+v2+"/publish", nil)
	decide(hanaTok, 200, r3, "approve", "", "هناء تكمل r3")
	if status(r3) != "approved" {
		t.Error("الطلب المفتوح ما كمل على نسخته القديمة (خطوتين)")
	}
	var archived int
	e.DB.QueryRow(`SELECT count(*) FROM workflow_definitions WHERE id = $1 AND status = 'archived'`, v1).Scan(&archived)
	if archived != 1 {
		t.Error("النسخة القديمة ما انأرشفت")
	}

	// ── 4) ثلاث خطوات + الرفع بخطوة + الحد الإجباري بعد آخر خطوة ──
	e.Must(O, 201, "POST", "/api/v1/workflow/limits", map[string]any{"flow": "wftest.paths", "minRank": 60, "maxAmount": 3, "enforced": true})
	r4 := mustOpen("l4", "leave_default", 5)
	if task(aliTok, r4) == nil {
		t.Fatal("خطوات المسار ما تنعبر بالحد — لازم تبدي بعلي حتى لو 5 أيام فوگ حده")
	}
	decide(aliTok, 200, r4, "raise", "خله يشوفه المدير", "علي يرفع بالخطوة 1")
	if tk := task(saraTok, r4); tk == nil || tk["pathStep"].(float64) != 1 {
		t.Fatalf("الرفع ياخذ نفس الخطوة لسارة: %v", tk)
	}
	decide(saraTok, 200, r4, "approve", "", "سارة (بدل علي) خطوة 1")
	if tk := task(saraTok, r4); tk == nil || tk["pathStep"].(float64) != 2 {
		t.Fatalf("الخطوة 2 (مدير الإدارة بالنوع) عند سارة: %v", tk)
	}
	decide(saraTok, 200, r4, "approve", "", "سارة خطوة 2")
	decide(hanaTok, 200, r4, "approve", "", "هناء آخر خطوة — بس فوگ حدها الإجباري")
	if status(r4) != "pending" || task(O, r4) == nil {
		t.Fatal("فوگ الحد الإجباري بعد آخر خطوة: لازم يصعد (هنا للمالك)")
	}
	decide(O, 200, r4, "approve", "", "المالك")
	if status(r4) != "approved" {
		t.Error("بعد موافقة المالك")
	}
	var overSteps int
	e.DB.QueryRow(`SELECT count(*) FROM workflow_steps WHERE request_id = $1 AND event = 'approved' AND over_limit`, r4).Scan(&overSteps)
	if overSteps != 1 {
		t.Errorf("موافقة هناء فوگ الحد ما انسجلت «فوگ الحد» (%d)", overSteps)
	}

	// ── 4ب) ت٤٧: سارة (مديرة الإدارة) تطلب على وحدة الكاميرات — «رئيس الوحدة» (علي) مرؤوسها، فما يوصله؛ يصعد فوگها ──
	{
		tx, _ := e.DB.BeginTx(ctx, nil)
		one := int64(1)
		rs, _, err := wf.Open(ctx, tx, core.Actor{Kind: core.Staff, ID: sara}, workflow.Start{Flow: "wftest.paths", SubjectType: "leave",
			SubjectID: "l4b", UnitID: cam, Title: "إجازة سارة", Amount: &one, Path: "leave_default"})
		if err != nil {
			t.Fatal(err)
		}
		tx.Commit()
		if task(aliTok, rs) != nil || task(O, rs) == nil {
			t.Errorf("TestRule_ت47_SeatClimbsAboveRequester (علي %v، المالك %v)", task(aliTok, rs) != nil, task(O, rs) != nil)
		}
		decide(aliTok, 404, rs, "approve", "", "TestRule_ت47_SeatClimbsAboveRequester (المرؤوس يوافق على طلب مديرته)")
	}

	// ── 5) كرسي ما موجود بالهيكل = للمالك وينسجل ──
	v3 := e.Must(O, 201, "POST", "/api/v1/workflow/paths", map[string]any{"flow": "wftest.paths", "code": "acct", "nameAr": "مسار المحاسب",
		"steps": []any{step("المحاسب", "kind", "kind", "accountant")}})["id"].(string)
	e.Must(O, 200, "POST", "/api/v1/workflow/paths/"+v3+"/publish", nil)
	r5 := mustOpen("l5", "acct", 1)
	if task(O, r5) == nil {
		t.Error("كرسي مو موجود: لازم يوصل للمالك")
	}

	// ── 6) طرح مسودة، وحمايات القاعدة ──
	d := e.Must(O, 201, "POST", "/api/v1/workflow/paths", map[string]any{"flow": "wftest.paths", "code": "acct", "nameAr": "تجربة", "steps": []any{}})["id"].(string)
	e.Expect(O, 400, "POST", "/api/v1/workflow/paths/"+d+"/discard", map[string]string{}, "طرح بلا سبب")
	e.Must(O, 200, "POST", "/api/v1/workflow/paths/"+d+"/discard", map[string]string{"reason": "ما نحتاجها"})
	for _, q := range []string{
		`UPDATE workflow_definitions SET steps = '[]' WHERE id = '` + v2 + `'`,
		`UPDATE workflow_definitions SET status = 'draft' WHERE id = '` + v1 + `'`,
		`DELETE FROM workflow_definitions WHERE id = '` + d + `'`,
		`UPDATE workflow_requests SET definition_id = NULL, def_step = NULL WHERE id = '` + r5 + `'`,
	} {
		if _, err := e.DB.Exec(q); err == nil {
			t.Errorf("القاعدة قبلت: %s", q)
		}
	}
	if paths, err := wf.PathsFor(ctx, "wftest.paths"); err != nil || len(paths) != 3 { // leave_default + acct + by_unit
		t.Errorf("المسارات المنشورة للتطبيقات: %d %v", len(paths), err)
	}
	// ── 7) المسار الافتراضي: رمز default يصير مسار الطلبات اللي ما تحدد مسار ──
	openLeave := func(subject string) string {
		tx, _ := e.DB.BeginTx(ctx, nil)
		defer tx.Rollback()
		id, _, err := wf.Open(ctx, tx, core.Actor{Kind: core.Staff, ID: omar}, workflow.Start{Flow: "wftest.leave", SubjectType: "leave", SubjectID: subject, UnitID: cam, Title: "طلب " + subject})
		if err != nil {
			t.Fatal(err)
		}
		tx.Commit()
		return id
	}
	c1 := openLeave("c1")
	if task(aliTok, c1) == nil {
		t.Error("بلا مسار default: السلسلة (رئيس الوحدة)")
	}
	dp := e.Must(O, 201, "POST", "/api/v1/workflow/paths", map[string]any{"flow": "wftest.leave", "code": "default", "nameAr": "افتراضي",
		"steps": []any{step("الكوادر", "position", "position", hrHead)}})["id"].(string)
	e.Must(O, 200, "POST", "/api/v1/workflow/paths/"+dp+"/publish", nil)
	c2 := openLeave("c2")
	if task(hanaTok, c2) == nil || task(aliTok, c2) != nil {
		t.Error("ويا مسار default منشور: الطلب لازم يمشي بيه")
	}
	_ = camMgr
}
