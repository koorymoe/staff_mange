package leaves_test

import (
	"strings"
	"testing"

	"alamani/internal/apps/attendance"
	"alamani/internal/apps/leaves"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

func TestLeaves(t *testing.T) {
	var lv *leaves.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		lv = leaves.New(e.DB, wf)
		leaves.Mount(rt, lv)
		att := attendance.New(e.DB, wf)
		att.Leaves = lv
		attendance.Mount(rt, att)
	})
	O := e.Owner
	day := apptest.Day

	// ── الهيكل: الشركة ← (الصيانة ← الكاميرات، الجي بي اس) و(الكوادر ← وحدة الكوادر) ──
	v := e.Must(O, 201, "POST", "/api/v1/org/versions", map[string]string{"name": "هيكل"})
	vid := v["id"].(string)
	root := e.Must(O, 200, "GET", "/api/v1/org/tree?version="+vid, nil)["root"].(map[string]any)["id"].(string)
	unit := func(parent, typ, code string) string {
		return e.Must(O, 201, "POST", "/api/v1/org/units", map[string]any{"parentId": parent, "typeCode": typ, "code": code, "nameAr": "وحدة " + code})["id"].(string)
	}
	maint := unit(root, "division", "maint")
	cam := unit(maint, "unit", "cam")
	gps := unit(maint, "unit", "gps")
	hrDiv := unit(root, "division", "hr")
	hrUnit := unit(hrDiv, "unit", "hr_staff")
	pos := func(unit, kind, code string, rank int, multi bool) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": rank, "allowsMultiple": multi})["id"].(string)
	}
	divMgr := pos(maint, "division_manager", "div_mgr", 80, false)
	camMgr := pos(cam, "unit_manager", "cam_mgr", 60, false)
	camTech := pos(cam, "technician", "cam_tech", 10, true)
	gpsTech := pos(gps, "technician", "gps_tech", 10, true)
	hrHead := pos(hrUnit, "unit_manager", "hr_head", 60, false)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+vid+"/activate", nil)
	role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "leave_sup", "nameAr": "متابع إجازات", "actions": []string{"leaves.view", "leaves.request_for"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": camMgr, "roleId": role, "scope": "unit"})

	sara, saraTok := e.Staff("sara", "سارة")
	ali, aliTok := e.Staff("ali", "علي")
	omar, omarTok := e.Staff("omar", "عمر")
	zaid, _ := e.Staff("zaid", "زيد")
	hana, hanaTok := e.Staff("hana", "هناء")
	for acc, p := range map[string]string{sara: divMgr, ali: camMgr, omar: camTech, zaid: gpsTech, hana: hrHead} {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": day(0)})
	}

	// الأنواع الأربعة المعتمدة (٦.٦) ومسارها الافتراضي (٦.٣ مدير الإدارة)
	tl := e.Must(O, 200, "GET", "/api/v1/leaves/types", nil)
	types := map[string]map[string]any{}
	for _, x := range tl["types"].([]any) {
		m := x.(map[string]any)
		types[m["nameAr"].(string)] = m
	}
	for _, n := range []string{"اعتيادية", "مرضية", "زمنية", "بلا راتب"} {
		if types[n] == nil || types[n]["pathCode"] != "leave_default" {
			t.Fatalf("النوع %s مو موجود أو بلا مسار: %v", n, types[n])
		}
	}
	annual, sick, hourly := types["اعتيادية"]["id"].(string), types["مرضية"]["id"].(string), types["زمنية"]["id"].(string)
	if types["زمنية"]["unit"] != "hour" || types["بلا راتب"]["unpaid"] != true {
		t.Error("خصائص الأنواع")
	}

	req := func(tok string, want int, body map[string]any, why string) string {
		t.Helper()
		code, out := e.Call(tok, "POST", "/api/v1/me/leaves", body)
		if code != want {
			t.Fatalf("%s: %d (المتوقع %d) %v", why, code, want, out)
		}
		id, _ := out["id"].(string)
		return id
	}
	task := func(tok string) []any {
		return e.Must(tok, 200, "GET", "/api/v1/me/approvals/tasks", nil)["list"].([]any)
	}
	decide := func(tok string, d, note string) {
		t.Helper()
		ts := task(tok)
		if len(ts) == 0 {
			t.Fatal("ماكو طلب بانتظار القرار")
		}
		e.Must(tok, 200, "POST", "/api/v1/me/approvals/tasks/"+ts[0].(map[string]any)["id"].(string)+"/decide", map[string]string{"decision": d, "note": note})
	}
	status := func(id string) string {
		var s string
		e.DB.QueryRow(`SELECT status FROM leave_requests WHERE id = $1`, id).Scan(&s)
		return s
	}

	// ── 1) اعتيادية يومين → مدير الإدارة (سارة) يوافق → تطلع «إجازة» بدوامه ──
	l1 := req(omarTok, 201, map[string]any{"typeId": annual, "start": day(1), "end": day(2), "reason": "سفر"}, "عمر يطلب")
	if len(task(aliTok)) != 0 || len(task(saraTok)) != 1 {
		t.Fatal("المسار الافتراضي يبدي بمدير الإدارة")
	}
	req(omarTok, 400, map[string]any{"typeId": annual, "start": day(2), "end": day(3)}, "تتداخل")
	req(omarTok, 400, map[string]any{"typeId": annual, "start": day(-1)}, "أثر رجعي لنوع ما يقبله")
	req(omarTok, 400, map[string]any{"typeId": annual, "start": day(3), "end": day(1)}, "النهاية قبل البداية")
	decide(saraTok, "approve", "")
	if status(l1) != "approved" {
		t.Fatalf("بعد موافقة سارة: %s", status(l1))
	}
	// ٦.٧ الموافق يشوف شكد اخذ الموظف هالسنة (من نفس النوع)
	if day(1)[:4] == day(3)[:4] {
		l1b := req(omarTok, 201, map[string]any{"typeId": annual, "start": day(3), "reason": "مراجعة"}, "طلب ثاني")
		ts := task(saraTok)
		if len(ts) != 1 || !strings.Contains(ts[0].(map[string]any)["title"].(string), "أخذ هالسنة 2 يوم") {
			t.Errorf("TestRule_6_7_ApproverSeesYearTaken: %v", ts)
		}
		var wf string
		e.DB.QueryRow(`SELECT id FROM workflow_requests WHERE subject_id = $1`, l1b).Scan(&wf)
		e.Must(omarTok, 200, "POST", "/api/v1/me/approvals/requests/"+wf+"/withdraw", map[string]string{"note": "انحلت"})
	}
	month := day(1)[:7]
	found := false
	for _, x := range e.Must(omarTok, 200, "GET", "/api/v1/me/attendance?month="+month, nil)["days"].([]any) {
		if d := x.(map[string]any); d["date"] == day(1) {
			found = d["status"] == "leave" && d["leave"] == "اعتيادية"
		}
	}
	if !found {
		t.Error("الإجازة المعتمدة ما طلعت بدوامه (٥.٢)")
	}

	// ── 2) زمنية بالساعات، والسحب ──
	req(omarTok, 400, map[string]any{"typeId": hourly, "start": day(5), "from": "10:00", "to": "08:00"}, "ساعات مقلوبة")
	l2 := req(omarTok, 201, map[string]any{"typeId": hourly, "start": day(5), "from": "08:00", "to": "10:00"}, "زمنية")
	mine := e.Must(omarTok, 200, "GET", "/api/v1/me/leaves", nil)
	if r := mine["requests"].([]any)[0].(map[string]any); r["amount"].(float64) != 2 || r["from"] != "08:00" {
		t.Errorf("الزمنية: %v", r)
	}
	e.Expect(aliTok, 404, "POST", "/api/v1/me/leaves/"+l2+"/withdraw", map[string]string{}, "غيره يسحب")
	e.Must(omarTok, 200, "POST", "/api/v1/me/leaves/"+l2+"/withdraw", map[string]string{"note": "ما احتاجها"})
	if status(l2) != "withdrawn" || len(task(saraTok)) != 0 {
		t.Error("السحب ما وصل للمحرك")
	}

	// ── 3) القواعد من صفحة الإدارة (بتاريخ سريان) ──
	e.Expect(omarTok, 404, "GET", "/api/v1/leaves/types", nil, "الموظف يشوف الإدارة")
	e.Expect(O, 400, "POST", "/api/v1/leaves/types/"+annual+"/rules", map[string]any{"key": "max_per_request", "value": 3, "from": day(-1), "reason": "قرار"}, "قاعدة للماضي")
	e.Expect(O, 400, "POST", "/api/v1/leaves/types/"+annual+"/rules", map[string]any{"key": "magic", "value": 3, "from": day(0), "reason": "قرار"}, "بند مو معروف")
	r1 := e.Must(O, 201, "POST", "/api/v1/leaves/types/"+annual+"/rules", map[string]any{"key": "max_per_request", "value": 3, "from": day(0), "reason": "قرار الإدارة"})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/leaves/types/"+annual+"/rules", map[string]any{"key": "notice_days", "value": 1, "from": day(0), "reason": "قرار الإدارة"})
	req(omarTok, 400, map[string]any{"typeId": annual, "start": day(10), "end": day(14)}, "5 أيام فوگ أكثر مدة")
	req(omarTok, 400, map[string]any{"typeId": annual, "start": day(0)}, "بلا إشعار مسبق")
	e.Must(O, 200, "POST", "/api/v1/leaves/rules/"+r1+"/stop", map[string]string{"reason": "انلغت"})
	e.Expect(O, 400, "POST", "/api/v1/leaves/rules/"+r1+"/stop", map[string]string{"reason": "مرة ثانية"}, "مسكّرة")

	// ── 4) الرصيد (٦.٧): يندخل يدوياً، الطلب يحجز، الرفض يرجّع ──
	e.Must(O, 200, "PUT", "/api/v1/leaves/types/"+annual, map[string]any{"nameAr": "اعتيادية", "hasBalance": true, "pathCode": "leave_default", "sortOrder": 10})
	req(omarTok, 400, map[string]any{"typeId": annual, "start": day(20), "end": day(21)}, "بلا رصيد")
	e.Expect(O, 400, "POST", "/api/v1/leaves/balances", map[string]any{"all": true, "typeId": sick, "year": 2026, "kind": "opening", "amount": 10, "note": "سنوي"}, "رصيد لنوع بلا رصيد")
	year := 0
	for _, c := range day(20)[:4] {
		year = year*10 + int(c-'0')
	}
	if n := e.Must(O, 201, "POST", "/api/v1/leaves/balances", map[string]any{"all": true, "typeId": annual, "year": year, "kind": "opening", "amount": 21, "note": "رصيد السنة"})["rows"].(float64); n != 5 {
		t.Errorf("رصيد الكل: %v صف (المتوقع 5 موظفين)", n)
	}
	if n := e.Must(O, 201, "POST", "/api/v1/leaves/balances", map[string]any{"accounts": []string{omar}, "typeId": annual, "year": year, "kind": "opening", "amount": 30, "note": "مرة ثانية"})["rows"].(float64); n != 0 {
		t.Error("رصيد السنة انضاف مرتين")
	}
	l3 := req(omarTok, 201, map[string]any{"typeId": annual, "start": day(20), "end": day(21)}, "بالرصيد")
	bal := func() map[string]any {
		for _, b := range e.Must(omarTok, 200, "GET", "/api/v1/me/leaves", nil)["balances"].([]any) {
			if m := b.(map[string]any); m["year"].(float64) == float64(year) {
				return m
			}
		}
		return nil
	}
	if b := bal(); b == nil || b["available"].(float64) != 19 || b["pending"].(float64) != 2 {
		t.Errorf("بعد الطلب: %v (المتوقع متاح 19 ومحجوز 2)", b)
	}
	decide(saraTok, "reject", "ضغط شغل")
	if status(l3) != "rejected" {
		t.Fatal(status(l3))
	}
	if b := bal(); b["available"].(float64) != 21 || b["pending"].(float64) != 0 {
		t.Errorf("بعد الرفض الرصيد لازم يرجع: %v", b)
	}

	// ── 5) بالنيابة (٦.٢): علي لعمر (بوحدته) — صاحب الطلب يبقى عمر ──
	forPath := func(tok string, want int, acc string, body map[string]any, why string) {
		t.Helper()
		e.Expect(tok, want, "POST", "/api/v1/leaves/for/"+acc, body, why)
	}
	forPath(aliTok, 404, zaid, map[string]any{"typeId": sick, "start": day(30)}, "علي لزيد برّا وحدته")
	forPath(aliTok, 400, ali, map[string]any{"typeId": sick, "start": day(30)}, "علي لنفسه من هنا")
	forPath(omarTok, 404, ali, map[string]any{"typeId": sick, "start": day(30)}, "عمر بلا صلاحية")
	forPath(aliTok, 201, omar, map[string]any{"typeId": sick, "start": day(30), "reason": "تلفونه مطفي"}, "علي لعمر")
	forPath(O, 201, zaid, map[string]any{"typeId": sick, "start": day(45), "reason": "المالك يسجّل"}, "TestRule_6_2_OwnerFilesFor (مراجعة 12-04: چان 500)")
	var ownSt string
	e.DB.QueryRow(`SELECT status FROM leave_requests WHERE account_id = $1 AND start_date = $2 AND workflow_id IS NOT NULL`, zaid, day(45)).Scan(&ownSt)
	if ownSt != "approved" {
		t.Errorf("المالك ينحسم بنفس اللحظة ويا مساره: %q", ownSt)
	}
	var byOther bool
	var reqBy string
	e.DB.QueryRow(`SELECT r.created_by <> r.account_id, w.requested_by FROM leave_requests r JOIN workflow_requests w ON w.id = r.workflow_id WHERE r.start_date = $1`, day(30)).Scan(&byOther, &reqBy)
	if !byOther || reqBy != omar {
		t.Errorf("بالنيابة: صاحب الطلب لازم عمر (%s)", reqBy)
	}
	decide(saraTok, "approve", "")

	// ── 6) مسار يرسمه الأدمن (٦.٣أ): المرضية = مدير الإدارة ثم الكوادر، والسقف (٦.٤) بعد آخر خطوة ──
	pid := e.Must(O, 201, "POST", "/api/v1/workflow/paths", map[string]any{"flow": "leaves.request", "code": "leave_hr", "nameAr": "الإجازة — المدير ثم الكوادر",
		"steps": []any{map[string]string{"name": "مدير الإدارة", "seat": "division_head"}, map[string]string{"name": "تسجيل الكوادر", "seat": "position", "position": hrHead}}})["id"].(string)
	e.Expect(O, 400, "PUT", "/api/v1/leaves/types/"+sick, map[string]any{"nameAr": "مرضية", "pathCode": "leave_hr"}, "مسار بعده مسودة")
	e.Must(O, 200, "POST", "/api/v1/workflow/paths/"+pid+"/publish", nil)
	e.Must(O, 200, "PUT", "/api/v1/leaves/types/"+sick, map[string]any{"nameAr": "مرضية", "pathCode": "leave_hr", "sortOrder": 20})
	e.Must(O, 201, "POST", "/api/v1/workflow/limits", map[string]any{"flow": "leaves.request", "minRank": 60, "maxAmount": 1, "enforced": true})
	l6 := req(omarTok, 201, map[string]any{"typeId": sick, "start": day(40), "end": day(41)}, "مرضية يومين")
	decide(saraTok, "approve", "")
	if len(task(hanaTok)) != 1 {
		t.Fatal("الخطوة الثانية لازم عند الكوادر")
	}
	decide(hanaTok, "approve", "")
	if status(l6) != "pending" || len(task(O)) != 1 {
		t.Fatalf("يومين فوگ سقف الكوادر (يوم) — لازم يصعد للمالك: %s", status(l6))
	}
	decide(O, "approve", "")
	if status(l6) != "approved" {
		t.Error("بعد المالك")
	}

	// ── 7) المتابعة بالنطاق، وحمايات القاعدة ──
	list := e.Must(aliTok, 200, "GET", "/api/v1/leaves", nil)["list"].([]any)
	for _, x := range list {
		if x.(map[string]any)["accountId"] != omar {
			t.Errorf("علي يشوف إجازة مو من وحدته: %v", x)
		}
	}
	if len(list) == 0 {
		t.Error("علي ما يشوف إجازات وحدته")
	}
	e.Expect(omarTok, 404, "GET", "/api/v1/leaves", nil, "عمر بلا متابعة")
	for _, q := range []string{
		`DELETE FROM leave_requests`,
		`UPDATE leave_requests SET amount = 1 WHERE id = '` + l1 + `'`,
		`UPDATE leave_balance_entries SET amount = 99`,
		`DELETE FROM leave_balance_entries`,
		`UPDATE leave_types SET code = 'x' WHERE id = '` + annual + `'`,
		`DELETE FROM leave_types`,
		`UPDATE leave_rules SET value = 9`,
	} {
		if _, err := e.DB.Exec(q); err == nil {
			t.Errorf("القاعدة قبلت: %s", q)
		}
	}
	var n int
	e.DB.QueryRow(`SELECT count(*) FROM audit_log WHERE action LIKE 'leaves.%' AND outcome = 'ok'`).Scan(&n)
	if n < 12 {
		t.Errorf("سجل الإجازات %d", n)
	}
	_ = strings.TrimSpace
}
