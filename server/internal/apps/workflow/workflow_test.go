package workflow_test

import (
	"context"
	"database/sql"
	"sync"
	"testing"
	"time"

	"alamani/internal/apps/notifications"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// مسار اختبار: «خصم» بمبلغ، والتطبيق يسجل النتيجة. موضوع "boom" يرفض الإغلاق (القرار لازم يرجع كله).
var (
	outMu    sync.Mutex
	outcomes = map[string]workflow.Outcome{}
)

func init() {
	workflow.RegisterFlow(workflow.Flow{Code: "wftest.discount", App: "wftest", LabelAr: "خصم تجريبي", AmountLabel: "دينار",
		OnClose: func(ctx context.Context, tx *sql.Tx, r workflow.Request, o workflow.Outcome) error {
			if r.Title == "boom" {
				return httpx.UserError{Msg: "التطبيق رفض"}
			}
			outMu.Lock()
			outcomes[r.ID] = o
			outMu.Unlock()
			return nil
		}})
	workflow.RegisterFlow(workflow.Flow{Code: "wftest.leave", App: "wftest", LabelAr: "إجازة تجريبية"})
}

func outcome(id string) workflow.Outcome {
	outMu.Lock()
	defer outMu.Unlock()
	return outcomes[id]
}

func TestApprovalChain(t *testing.T) {
	var wf *workflow.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf = workflow.New(e.DB)
		workflow.Mount(rt, wf)
		notifications.Mount(rt, notifications.NewService(e.DB))
	})
	O := e.Owner
	ctx := context.Background()

	// ── الهيكل: الشركة ← إدارة الصيانة ← (الكاميرات، الجي بي اس) ──
	v := e.Must(O, 201, "POST", "/api/v1/org/versions", map[string]string{"name": "هيكل"})
	vid := v["id"].(string)
	root := e.Must(O, 200, "GET", "/api/v1/org/tree?version="+vid, nil)["root"].(map[string]any)["id"].(string)
	unit := func(parent, typ, code string) string {
		return e.Must(O, 201, "POST", "/api/v1/org/units", map[string]any{"parentId": parent, "typeCode": typ, "code": code, "nameAr": "وحدة " + code})["id"].(string)
	}
	div := unit(root, "division", "maint")
	cam := unit(div, "unit", "cam")
	gps := unit(div, "unit", "gps")
	pos := func(unit, kind, code string, rank int, multi bool) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": rank, "allowsMultiple": multi})["id"].(string)
	}
	divMgr := pos(div, "division_manager", "div_mgr", 80, false)
	camMgr := pos(cam, "unit_manager", "cam_mgr", 60, false)
	camTech := pos(cam, "technician", "cam_tech", 10, true)
	gpsTech := pos(gps, "technician", "gps_tech", 10, true)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+vid+"/activate", nil)

	sara, saraTok := e.Staff("sara", "سارة") // مدير الإدارة
	ali, aliTok := e.Staff("ali", "علي")     // مدير الكاميرات
	omar, omarTok := e.Staff("omar", "عمر")  // فني كاميرات
	nour, nourTok := e.Staff("nour", "نور")  // فنية كاميرات
	zaid, zaidTok := e.Staff("zaid", "زيد")  // فني جي بي اس
	assign := func(acc, p string) {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}
	assign(sara, divMgr)
	assign(ali, camMgr)
	assign(omar, camTech)
	assign(nour, camTech)
	assign(zaid, gpsTech)

	actor := func(id string) core.Actor { return core.Actor{Kind: core.Staff, ID: id} }
	open := func(by core.Actor, flow, subject, unit, title string, amount *int64) (string, string, error) {
		tx, err := e.DB.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		id, st, err := wf.Open(ctx, tx, by, workflow.Start{Flow: flow, SubjectType: "booking", SubjectID: subject, UnitID: unit, Title: title, Amount: amount})
		if err != nil {
			return "", "", err
		}
		return id, st, tx.Commit()
	}
	amt := func(n int64) *int64 { return &n }
	mustOpen := func(by core.Actor, subject, unit, title string, amount int64) string {
		t.Helper()
		id, _, err := open(by, "wftest.discount", subject, unit, title, amt(amount))
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	tasks := func(tok string) map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, x := range e.Must(tok, 200, "GET", "/api/v1/me/approvals/tasks", nil)["list"].([]any) {
			m := x.(map[string]any)
			out[m["id"].(string)] = m
		}
		return out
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

	// ── فتح: المسار والمبلغ لازم يتطابقون، والوحدة فعالة ──
	if _, _, err := open(actor(omar), "wftest.nope", "b0", cam, "مسار مو موجود", nil); err == nil {
		t.Error("مسار مو مسجل انفتح")
	}
	if _, _, err := open(actor(omar), "wftest.discount", "b0", cam, "بلا مبلغ", nil); err == nil {
		t.Error("مسار بمبلغ انفتح بلا مبلغ")
	}
	if _, _, err := open(actor(omar), "wftest.leave", "b0", cam, "بمبلغ", amt(5)); err == nil {
		t.Error("مسار بلا مبلغ انفتح بمبلغ")
	}
	if _, _, err := open(core.Actor{Kind: core.Customer, ID: omar}, "wftest.leave", "b0", cam, "زبون", nil); err == nil {
		t.Error("زبون فتح طلب موافقة")
	}

	// ── 1) عمر (فني) يطلب خصم بوحدته → يوصل لعلي (أعلى كرسي بالوحدة) ──
	r1 := mustOpen(actor(omar), "b1", cam, "خصم حجز 1", 300000)
	if _, _, err := open(actor(nour), "wftest.discount", "b1", cam, "نفس الحجز", amt(1)); err == nil {
		t.Error("طلبين مفتوحين على نفس الحجز")
	}
	if _, ok := tasks(aliTok)[r1]; !ok {
		t.Fatal("الطلب ما وصل لعلي")
	}
	if _, ok := tasks(saraTok)[r1]; ok {
		t.Error("الطلب وصل لسارة قبل ما علي يرفعه")
	}
	if _, ok := tasks(nourTok)[r1]; ok {
		t.Error("زميلته الفنية تشوفه بقراراتها")
	}
	if n := e.Must(aliTok, 200, "GET", "/api/v1/me/notifications?unread=1", nil)["unread"].(float64); n != 1 {
		t.Errorf("علي تبليغاته %v (المتوقع 1)", n)
	}
	decide(nourTok, 404, r1, "approve", "", "زميلة توافق")
	decide(omarTok, 404, r1, "approve", "", "صاحب الطلب يوافق على طلبه")
	decide(saraTok, 404, r1, "approve", "", "سارة قبل ما يوصلها")
	decide(aliTok, 400, r1, "reject", "", "رفض بلا سبب")
	decide(aliTok, 400, r1, "maybe", "", "قرار مو معروف")

	// علي يرفع → سارة (مدير الإدارة، فوگ وحدة الكاميرات)
	decide(aliTok, 200, r1, "raise", "فوگ صلاحيتي", "علي يرفع")
	decide(aliTok, 404, r1, "approve", "", "علي بعد ما رفع")
	if _, ok := tasks(saraTok)[r1]; !ok {
		t.Fatal("الرفع ما وصل لسارة")
	}
	decide(saraTok, 200, r1, "approve", "تمام", "سارة توافق")
	if status(r1) != "approved" || outcome(r1) != workflow.Approved {
		t.Errorf("بعد الموافقة: الحالة %s والتطبيق استلم %q", status(r1), outcome(r1))
	}
	decide(saraTok, 404, r1, "approve", "", "قرار ثاني على طلب مسكّر")
	e.Expect(omarTok, 404, "POST", "/api/v1/me/approvals/requests/"+r1+"/withdraw", map[string]string{}, "سحب طلب مسكّر")
	mine := e.Must(omarTok, 200, "GET", "/api/v1/me/approvals/requests", nil)["list"].([]any)
	if len(mine) != 1 || len(mine[0].(map[string]any)["steps"].([]any)) != 5 { // فتح، وصل علي، رفع، وصل سارة، موافقة
		t.Errorf("طلبات عمر وخطواتها غلط: %v", mine)
	}
	var notif int
	e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND title LIKE 'طلبك انقبل%'`, omar).Scan(&notif)
	if notif != 1 {
		t.Errorf("عمر ما تبلّغ بالموافقة (%d)", notif)
	}

	// ── 2) الرفض يرجع للتطبيق، وخطأ التطبيق يرجّع القرار كله ──
	r2 := mustOpen(actor(nour), "b2", cam, "خصم حجز 2", 1000)
	decide(aliTok, 200, r2, "reject", "السعر نهائي", "علي يرفض")
	if status(r2) != "rejected" || outcome(r2) != workflow.Rejected {
		t.Errorf("الرفض: %s / %q", status(r2), outcome(r2))
	}
	boom := mustOpen(actor(omar), "b3", cam, "boom", 10)
	decide(aliTok, 400, boom, "approve", "", "التطبيق رفض الإغلاق")
	if status(boom) != "pending" {
		t.Error("القرار ما رجع لما التطبيق رفض")
	}

	// ── 3) السحب: صاحبه بس ──
	r4 := mustOpen(actor(omar), "b4", cam, "خصم حجز 4", 10)
	e.Expect(nourTok, 404, "POST", "/api/v1/me/approvals/requests/"+r4+"/withdraw", map[string]string{}, "غيره يسحب")
	e.Expect(omarTok, 200, "POST", "/api/v1/me/approvals/requests/"+r4+"/withdraw", map[string]string{"note": "انحلت"}, "عمر يسحب")
	if status(r4) != "withdrawn" || outcome(r4) != workflow.Withdrawn {
		t.Error("السحب ما وصل")
	}

	// ── 3.1) «🔔 ذكّر المدير»: بعد يومين، مرة باليوم، صاحبه بس ──
	rRem := mustOpen(actor(omar), "bRem", cam, "خصم حجز للتذكير", 10)
	reminded := func() int {
		var n int
		e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND event_key LIKE 'wf-remind:%'`, ali).Scan(&n)
		return n
	}
	e.Expect(omarTok, 400, "POST", "/api/v1/me/approvals/requests/"+rRem+"/remind", nil, "TestRemind_After48h")
	wf.Now = func() time.Time { return time.Now().Add(49 * time.Hour) }
	e.Expect(nourTok, 404, "POST", "/api/v1/me/approvals/requests/"+rRem+"/remind", nil, "TestRemind_OwnerOfRequestOnly")
	e.Must(omarTok, 200, "POST", "/api/v1/me/approvals/requests/"+rRem+"/remind", nil)
	if reminded() != 1 {
		t.Errorf("TestRemind_ApproverNotified: %d", reminded())
	}
	e.Expect(omarTok, 400, "POST", "/api/v1/me/approvals/requests/"+rRem+"/remind", nil, "TestRemind_OncePerDay")
	e.Expect(omarTok, 404, "POST", "/api/v1/me/approvals/requests/"+r4+"/remind", nil, "TestRemind_PendingOnly")
	wf.Now = time.Now

	// ── 4) حدود القرار: مرجع (يوافق فوگه وينسجل) ثم إجباري (يصعد تلقائياً) ──
	e.Expect(aliTok, 404, "POST", "/api/v1/workflow/limits", map[string]any{}, "علي يحط حدود")
	e.Expect(O, 400, "POST", "/api/v1/workflow/limits", map[string]any{"flow": "wftest.leave", "minRank": 60, "maxAmount": 3}, "حد لمسار بلا مبلغ")
	l60 := e.Must(O, 201, "POST", "/api/v1/workflow/limits", map[string]any{"flow": "wftest.discount", "minRank": 60, "maxAmount": 100000})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/workflow/limits", map[string]any{"flow": "wftest.discount", "minRank": 80, "maxAmount": 1000000, "enforced": true})
	e.Expect(O, 400, "POST", "/api/v1/workflow/limits", map[string]any{"flow": "wftest.discount", "minRank": 60, "maxAmount": 5}, "حدين لنفس الرتبة")

	r5 := mustOpen(actor(omar), "b5", cam, "خصم حجز 5", 200000)
	if tk := tasks(aliTok)[r5]; tk == nil || tk["limit"].(float64) != 100000 || tk["overLimit"] != true {
		t.Errorf("علي لازم يشوف حده وإن المبلغ فوگه: %v", tk)
	}
	decide(aliTok, 200, r5, "approve", "", "حد مرجعي: يوافق فوگه")
	var over bool
	e.DB.QueryRow(`SELECT over_limit FROM workflow_steps WHERE request_id = $1 AND event = 'approved'`, r5).Scan(&over)
	if !over {
		t.Error("الموافقة فوگ الحد ما انسجلت «فوگ الحد»")
	}

	e.Expect(O, 400, "POST", "/api/v1/workflow/limits/"+l60+"/stop", map[string]string{}, "إيقاف بلا سبب")
	e.Must(O, 200, "POST", "/api/v1/workflow/limits/"+l60+"/stop", map[string]string{"reason": "نخليه إجباري"})
	l60e := e.Must(O, 201, "POST", "/api/v1/workflow/limits", map[string]any{"flow": "wftest.discount", "minRank": 60, "maxAmount": 100000, "enforced": true})["id"].(string)
	r6 := mustOpen(actor(omar), "b6", cam, "خصم حجز 6", 500000)
	if _, ok := tasks(aliTok)[r6]; ok {
		t.Error("حد إجباري: الطلب وصل لعلي وهو فوگ حده")
	}
	if _, ok := tasks(saraTok)[r6]; !ok {
		t.Error("حد إجباري: ما صعد لسارة")
	}
	r7 := mustOpen(actor(omar), "b7", cam, "خصم حجز 7", 5000000)
	if _, ok := tasks(O)[r7]; !ok {
		t.Error("فوگ حد الكل: ما وصل للمالك")
	}
	decide(saraTok, 404, r7, "approve", "", "سارة على طلب عند المالك")
	decide(O, 400, r7, "raise", "", "المالك يرفع")
	decide(O, 200, r7, "approve", "", "المالك يوافق")

	// الطلب وصل لعلي تحت حده، وبعدين الحد نزل: الموافقة تنمنع ويرفعه
	r8 := mustOpen(actor(omar), "b8", cam, "خصم حجز 8", 50000)
	r8b := mustOpen(actor(omar), "b8b", cam, "خصم حجز 8ب", 50000)
	decide(aliTok, 200, r8, "approve", "", "تحت الحد")
	e.Must(O, 200, "POST", "/api/v1/workflow/limits/"+l60e+"/stop", map[string]string{"reason": "نزلنا الحد"})
	e.Must(O, 201, "POST", "/api/v1/workflow/limits", map[string]any{"flow": "wftest.discount", "minRank": 60, "maxAmount": 10000, "enforced": true})
	decide(aliTok, 400, r8b, "approve", "", "حد إجباري نزل: فوگ حده")
	decide(aliTok, 200, r8b, "raise", "", "علي يرفعه")
	if _, ok := tasks(saraTok)[r8b]; !ok {
		t.Error("الرفع بعد الحد ما وصل لسارة")
	}

	// ── 5) الوكالة والكرسي الشاغر: عمر وكيل علي → طلب عمر يعبر كرسي علي (هو ماسكه) لسارة ──
	e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": omar, "positionId": camMgr, "type": "acting", "startDate": apptest.Day(0), "endDate": apptest.Day(3)})
	r9 := mustOpen(actor(omar), "b9", cam, "خصم حجز 9", 10)
	if _, ok := tasks(saraTok)[r9]; !ok {
		t.Error("الوكيل صاحب الطلب: ما عبر لسارة")
	}
	r10 := mustOpen(actor(nour), "b10", cam, "خصم حجز 10", 10)
	if _, ok := tasks(omarTok)[r10]; !ok {
		t.Error("الوكيل ما يشوف الطلبات اللي بكرسي علي")
	}
	if _, ok := tasks(aliTok)[r10]; ok {
		t.Error("علي وهو موكّل بعده يشوف الطلبات")
	}
	decide(omarTok, 200, r10, "approve", "", "الوكيل يوافق")

	// زيد بالجي بي اس: ماكو كرسي مسؤول بوحدته → أعلى كرسي بالإدارة (سارة)
	r11 := mustOpen(actor(zaid), "b11", gps, "خصم جي بي اس", 10)
	if _, ok := tasks(saraTok)[r11]; !ok {
		t.Error("وحدة بلا مسؤول: ما صعد للإدارة")
	}

	// المالك يفتح = ينقبل فوراً
	if _, st, err := open(e.OwnerActor(), "wftest.discount", "b12", cam, "خصم المالك", amt(1)); err != nil || st != "approved" {
		t.Errorf("طلب المالك: %s %v", st, err)
	}

	// ── 6) المتابعة بنطاق الوحدة ──
	mon := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "wf_monitor", "nameAr": "متابع الموافقات", "actions": []string{"workflow.monitor"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": nour, "roleId": mon, "scope": "unit", "unitId": gps, "startDate": apptest.Day(0), "reason": "متابعة الجي بي اس"})
	seen := e.Must(nourTok, 200, "GET", "/api/v1/workflow/requests", nil)["list"].([]any)
	if len(seen) != 1 || seen[0].(map[string]any)["id"] != r11 {
		t.Errorf("نور بنطاق الجي بي اس لازم تشوف طلب زيد بس: %d طلب", len(seen))
	}
	e.Expect(zaidTok, 404, "GET", "/api/v1/workflow/requests", nil, "زيد بلا صلاحية متابعة")
	if all := e.Must(O, 200, "GET", "/api/v1/workflow/requests?status=pending", nil)["list"].([]any); len(all) < 3 {
		t.Errorf("المالك يشوف المعلق كله: %d", len(all))
	}
	e.Expect(O, 400, "GET", "/api/v1/workflow/requests?status=xx", nil, "حالة مو معروفة")

	// ── 7) القاعدة: ماكو حذف، والمسكّر ما يتغير، والخطوات تنضاف بس ──
	for _, bad := range []string{
		`DELETE FROM workflow_requests WHERE id = '` + r1 + `'`,
		`UPDATE workflow_requests SET status = 'pending', decided_at = NULL WHERE id = '` + r1 + `'`,
		`UPDATE workflow_requests SET amount = 1 WHERE id = '` + r6 + `'`,
		`UPDATE workflow_steps SET note = 'x'`,
		`DELETE FROM workflow_steps`,
		`DELETE FROM workflow_limits`,
		`UPDATE workflow_limits SET max_amount = 1 WHERE active`,
	} {
		if _, err := e.DB.Exec(bad); err == nil {
			t.Errorf("القاعدة قبلت: %s", bad)
		}
	}
	var n int
	e.DB.QueryRow(`SELECT count(*) FROM audit_log WHERE action LIKE 'workflow.%' AND outcome = 'ok'`).Scan(&n)
	if n < 15 {
		t.Errorf("السجل ناقص: %d سطر", n)
	}
	_ = ali
	// مراجعة 12-04: علي (مدير الوحدة) يفتح طلب «بالنيابة» عن عمر — ما يقرر عليه هو (يعبر لفوگ)
	{
		tx, _ := e.DB.BeginTx(ctx, nil)
		rf, _, err := wf.Open(ctx, tx, actor(ali), workflow.Start{Flow: "wftest.discount", SubjectType: "booking", SubjectID: "bfor", UnitID: cam, Title: "خصم بالنيابة", Amount: amt(1000), For: omar})
		if err != nil {
			t.Fatal(err)
		}
		tx.Commit()
		decide(aliTok, 404, rf, "approve", "", "TestRule_WF_OpenerCannotDecide (اللي فتح بالنيابة)")
		decide(saraTok, 200, rf, "approve", "", "يعبر لمدير الإدارة")
	}
}
