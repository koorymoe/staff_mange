package quality_test

import (
	"context"
	"testing"
	"time"

	"alamani/internal/apps/customers"
	_ "alamani/internal/apps/evaluation" // eval_members: مدير النظام (exempt) ما ينربط مسبّب
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/quality"
	"alamani/internal/apps/settings"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// مراجعة الهجوم 12-06 — quality: التكليف والتبليغ للي يفتح الشكوى، الملاحظة، المسبّب، بحث الزبون.
func TestFix_QualityAttack(t *testing.T) {
	now := time.Now()
	var qs *quality.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		notifications.Mount(rt, notifications.NewService(e.DB))
		settings.Mount(rt, &settings.Service{DB: e.DB})
		qs = quality.New(e.DB)
		qs.Now = func() time.Time { return now }
		cs := customers.New(e.DB, wf)
		cs.Open = qs
		customers.Mount(rt, cs)
		quality.Mount(rt, qs)
	})
	O, ctx := e.Owner, context.Background()
	u := e.Unit("quality", "staff")
	pos := func(unit, kind, code string, rank int) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": rank, "allowsMultiple": true})["id"].(string)
	}
	qTop := pos(u["quality"], "unit_manager", "q_top", 90)   // أعلى كرسي بلا أدوار
	qHead := pos(u["quality"], "employee", "q_head", 60)     // شوف + معالجة + تبديل
	qMember := pos(u["quality"], "employee", "q_member", 10) // شوف + معالجة
	qBare := pos(u["quality"], "employee", "q_bare", 10)     // كرسي بلا أدوار (مثل البذرة)
	sPos := pos(u["staff"], "employee", "s_emp", 10)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	team, lead := role("q_team", "quality.view", "quality.handle"), role("q_lead", "quality.reassign", "quality.manage_settings")
	for _, p := range []string{qHead, qMember} {
		e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": p, "roleId": team, "scope": "unit"})
	}
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": qHead, "roleId": lead, "scope": "unit"})
	top, _ := e.Staff("top", "مدير بلا أدوار")
	hana, hanaTok := e.Staff("hana", "هناء")
	sami, samiTok := e.Staff("sami", "سامي")
	bare, bareTok := e.Staff("bare", "عضو جديد")
	omar, omarTok := e.Staff("omar", "عمر")
	for acc, p := range map[string]string{top: qTop, hana: qHead, sami: qMember, bare: qBare, omar: sPos} {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}
	nots := func(acc, like string) int {
		var n int
		e.DB.QueryRow(`SELECT count(*) FROM notifications WHERE account_id = $1 AND title LIKE $2`, acc, like).Scan(&n)
		return n
	}
	set := func(tok string, want int, unit, why string) {
		t.Helper()
		e.Expect(tok, want, "PUT", "/api/v1/quality/settings", map[string]any{"unitId": unit, "contactHours": 2, "resolveDays": 3, "vipHours": 24, "followupHours": 24}, why)
	}

	// C48: وحدة ما بيها أحد يشوف ويعالج ما تنقبل وحدة جودة
	set(hanaTok, 400, u["staff"], "TestFix_C48_SettingsRejectUnitWithoutHandlers")
	set(hanaTok, 200, u["quality"], "وحدة الجودة الحقيقية")

	cust := e.Must(O, 201, "POST", "/api/v1/customers", map[string]any{"kind": "person", "name": "أحمد علي حسين كاظم", "phone": "07701111111"})
	cid, ccode := cust["id"].(string), cust["code"].(string)
	var ids []string
	for i := 0; i < 6; i++ {
		ids = append(ids, e.Must(omarTok, 201, "POST", "/api/v1/me/complaints", map[string]any{"customerId": cid, "description": "الكادر تأخر ساعتين"})["id"].(string))
	}
	// C4: التكليف بس للي يشوف ويعالج — العضو بلا أدوار والمدير بلا أدوار ما ياخذون، ولا يتبلّغون
	var bad int
	e.DB.QueryRow(`SELECT count(*) FROM complaints WHERE assignee_id IS NULL OR assignee_id NOT IN ($1, $2)`, hana, sami).Scan(&bad)
	if bad != 0 {
		t.Errorf("TestFix_C4_AutoAssignOnlyHandlers: %d شكوى راحت لواحد ما يفتحها", bad)
	}
	if n := nots(bare, "%شكوى%") + nots(top, "%شكوى%"); n != 0 {
		t.Errorf("TestFix_C48_NoNotifyWithoutAccess: %d تبليغ لناس ما يفتحون الرابط", n)
	}
	// رئيس الجودة (أعلى كرسي) ما يگدر يفتح ← المالك يتبلّغ بداله
	var ownerN int
	e.DB.QueryRow(`SELECT count(*) FROM notifications n JOIN accounts a ON a.id = n.account_id WHERE a.is_owner AND n.title LIKE 'شكوى جديدة%'`).Scan(&ownerN)
	if ownerN != len(ids) {
		t.Errorf("TestFix_C48_HeadFallbackOwner: المالك تبلّغ %d من %d", ownerN, len(ids))
	}
	e.Expect(bareTok, 404, "GET", "/api/v1/complaints/"+ids[0], nil, "العضو بلا أدوار ما يشوف (تأكيد الافتراض)")

	// C4: التبديل اليدوي لواحد ما يعالج ينرفض — وقائمة المكلّفين (L46) بيها اللي ينقبلون بس
	e.Expect(hanaTok, 400, "POST", "/api/v1/complaints/"+ids[0]+"/assign", map[string]any{"to": bare, "reason": "تجربة"}, "TestFix_C4_ReassignRejectsNoGrants")
	e.Expect(hanaTok, 400, "POST", "/api/v1/complaints/"+ids[0]+"/assign", map[string]any{"to": omar, "reason": "تجربة"}, "التبديل لبرا الوحدة")
	got := map[string]bool{}
	for _, x := range e.Must(hanaTok, 200, "GET", "/api/v1/quality/assignees", nil)["list"].([]any) {
		got[x.(map[string]any)["id"].(string)] = true
	}
	if len(got) != 2 || !got[hana] || !got[sami] {
		t.Errorf("TestFix_L46_AssigneesOnlyValid: %v", got)
	}
	// اللي بالقائمة ينقبل فعلاً
	var as string
	e.DB.QueryRow(`SELECT assignee_id FROM complaints WHERE id = $1`, ids[0]).Scan(&as)
	other := map[string]string{hana: sami, sami: hana}[as]
	e.Expect(hanaTok, 200, "POST", "/api/v1/complaints/"+ids[0]+"/assign", map[string]any{"to": other, "reason": "توزيع"}, "تبديل صحيح")
	tok := map[string]string{hana: hanaTok, sami: samiTok}

	// C45: «ملاحظة» على شكوى مفتوحة تنسجل (چانت 500)
	e.Expect(tok[other], 200, "POST", "/api/v1/complaints/"+ids[0]+"/act", map[string]any{"step": "note", "note": "اتصلت وما رد، أرجع العصر"}, "TestFix_C45_NoteStep")
	var noteN int
	e.DB.QueryRow(`SELECT count(*) FROM complaint_events WHERE complaint_id = $1 AND event = 'note'`, ids[0]).Scan(&noteN)
	if noteN != 1 {
		t.Errorf("TestFix_C45_NoteStep: الملاحظة بالسجل %d", noteN)
	}

	// L42: المالك ومدير النظام ما ينربطون مسبّب (ولا بالتسجيل) — وما يطلعون بالقائمة
	admin, _ := e.Staff("sysadmin", "مدير النظام")
	if _, err := e.DB.Exec(`INSERT INTO eval_members (account_id, group_code, set_by) VALUES ($1, 'exempt', $2)`, admin, e.OwnerID); err != nil {
		t.Fatal(err)
	}
	link := func(emp string) int {
		code, _ := e.Call(tok[other], "POST", "/api/v1/complaints/"+ids[0]+"/employee", map[string]any{"employeeId": emp, "confirmed": true, "note": "دليل"})
		return code
	}
	if c1, c2 := link(e.OwnerID), link(admin); c1 != 400 || c2 != 400 {
		t.Errorf("TestFix_L42_NoOwnerOrExemptCause: المالك %d، مدير النظام %d", c1, c2)
	}
	if n := nots(e.OwnerID, "%انربطت بيك%"); n != 0 {
		t.Errorf("TestFix_L42: المالك تبلّغ إنه مسبّب")
	}
	e.Expect(omarTok, 400, "POST", "/api/v1/me/complaints", map[string]any{"customerId": cid, "description": "الكادر تأخر ساعتين", "employeeId": e.OwnerID}, "TestFix_L42_ReportOwnerCause")
	if link(omar) != 200 {
		t.Error("ربط موظف عادي لازم يمشي")
	}
	for _, x := range e.Must(samiTok, 200, "GET", "/api/v1/quality/staff", nil)["list"].([]any) {
		if id := x.(map[string]any)["id"]; id == admin || id == e.OwnerID {
			t.Errorf("TestFix_L42: قائمة المسبّبين بيها %v", id)
		}
	}

	// L43: رموز LIKE ما تطابق الكل، والكود بالضبط
	e.Must(O, 201, "POST", "/api/v1/customers", map[string]any{"kind": "person", "name": "زيد علي حسين كاظم", "phone": "07702222222"})
	find := func(q string) int {
		l, err := qs.FindCustomer(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		return len(l)
	}
	if a, b, c := find("%%%"), find("___"), find(`\\\`); a+b+c != 0 {
		t.Errorf("TestFix_L43_NoWildcardEnumeration: %%%%%% = %d، ___ = %d، \\ = %d", a, b, c)
	}
	if find(ccode) != 1 || find("CUST-0000") != 0 || find("علي حسين") != 2 {
		t.Errorf("TestFix_L43: الكود بالضبط %d، جزء الكود %d، الاسم %d", find(ccode), find("CUST-0000"), find("علي حسين"))
	}
}
