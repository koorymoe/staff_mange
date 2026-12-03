package attendance_test

import (
	"context"
	"testing"
	"time"

	"alamani/internal/apps/attendance"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

func TestAttendanceApp(t *testing.T) {
	y, m, d := time.Now().In(clock.Baghdad).Date()
	now := time.Date(y, m, d, 10, 0, 0, 0, clock.Baghdad) // اليوم الساعة 10 الصبح
	today := clock.Format(clock.Day(now))
	tomorrow := clock.Format(clock.Day(now).AddDate(0, 0, 1))
	var svc *attendance.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		svc = attendance.New(e.DB, workflow.New(e.DB))
		workflow.Mount(rt, svc.WF)
		svc.Now = func() time.Time { return now }
		attendance.Mount(rt, svc)
	})
	O := e.Owner

	// ── الهيكل: الكاميرات والجي بي اس، ومدير الكاميرات عنده دور «مشرف دوام» على وحدته ──
	u := e.Unit("cam", "gps")
	pos := func(unit, kind, code string, rank int, multi bool) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": rank, "allowsMultiple": multi})["id"].(string)
	}
	camMgr := pos(u["cam"], "unit_manager", "cam_mgr", 60, false)
	camTech := pos(u["cam"], "technician", "cam_tech", 10, true)
	gpsTech := pos(u["gps"], "technician", "gps_tech", 10, true)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "att_sup", "nameAr": "مشرف دوام", "actions": []string{"attendance.view", "attendance.manage_schedules"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": camMgr, "roleId": role, "scope": "unit"})

	ali, aliTok := e.Staff("ali", "علي")
	omar, omarTok := e.Staff("omar", "عمر")
	zaid, zaidTok := e.Staff("zaid", "زيد")
	for acc, p := range map[string]string{ali: camMgr, omar: camTech, zaid: gpsTech} {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}

	// ── شبكة الشركة (٢.١): برّاها ما يسجل، وبيها أول اتصال = الحضور ──
	if r := e.Must(omarTok, 200, "POST", "/api/v1/me/attendance/check-in", nil); r["checkedIn"] != false || r["note"] == "" {
		t.Errorf("بلا شبكة مسجلة لازم ما يسجل: %v", r)
	}
	e.Expect(aliTok, 404, "POST", "/api/v1/attendance/networks", map[string]string{"cidr": "192.0.2.0/24", "label": "المكتب"}, "مو الشركة كلها")
	e.Expect(O, 400, "POST", "/api/v1/attendance/networks", map[string]string{"cidr": "10.0.0.0/8", "label": "واسعة"}, "شبكة واسعة")
	e.Expect(O, 400, "POST", "/api/v1/attendance/networks", map[string]string{"cidr": "مو عنوان", "label": "غلط"}, "عنوان غلط")
	net := e.Must(O, 201, "POST", "/api/v1/attendance/networks", map[string]string{"cidr": "192.0.2.0/24", "label": "المكتب الرئيسي"})["id"].(string) // عنوان httptest
	e.Expect(O, 400, "POST", "/api/v1/attendance/networks", map[string]string{"cidr": "192.0.2.0/24", "label": "مكررة"}, "مكررة")
	r := e.Must(omarTok, 200, "POST", "/api/v1/me/attendance/check-in", nil)
	if r["checkedIn"] != true || r["source"] != "network" {
		t.Fatalf("على الشبكة: %v", r)
	}
	first := r["at"]
	now = now.Add(time.Hour)
	if r := e.Must(omarTok, 200, "POST", "/api/v1/me/attendance/check-in", nil); r["at"] != first {
		t.Error("أول اتصال باليوم بس — التسجيل الثاني غيّر الوقت")
	}

	// ٢.٥ الميداني: أول شغلة بيومه (من تطبيق الشغل)
	if err := svc.MarkField(context.Background(), e.DB, zaid, "booking:1"); err != nil {
		t.Fatal(err)
	}
	if r := e.Must(zaidTok, 200, "POST", "/api/v1/me/attendance/check-in", nil); r["source"] != "field" {
		t.Errorf("زيد سجّل من الميدان: %v", r)
	}

	// ── الجداول: المدير بوحدته بس، ومن اليوم وطالع ──
	sched := func(tok string, want int, acc string, body map[string]any, why string) {
		t.Helper()
		e.Expect(tok, want, "POST", "/api/v1/attendance/accounts/"+acc+"/schedules", body, why)
	}
	fixed := map[string]any{"kind": "fixed", "shift": "morning", "start": "08:00", "end": "16:00", "from": today, "reason": "دوام الصيانة"}
	sched(aliTok, 404, zaid, fixed, "علي على موظف برّا وحدته")
	sched(zaidTok, 404, omar, fixed, "زيد بلا صلاحية")
	sched(aliTok, 400, omar, map[string]any{"kind": "fixed", "shift": "morning", "start": "08:00", "end": "16:00", "from": clock.Format(clock.Day(now).AddDate(0, 0, -1)), "reason": "للماضي"}, "جدول للماضي")
	sched(aliTok, 400, omar, map[string]any{"kind": "fixed", "shift": "morning", "start": "8", "end": "16:00", "from": today, "reason": "غلط"}, "ساعة غلط")
	sched(aliTok, 400, omar, map[string]any{"kind": "fixed", "shift": "night", "start": "08:00", "end": "16:00", "from": today, "reason": "غلط"}, "شفت غلط")
	sched(aliTok, 400, omar, map[string]any{"kind": "fixed", "shift": "morning", "start": "08:00", "end": "16:00", "from": today}, "بلا سبب")
	sched(aliTok, 400, ali, fixed, "TestRule_Att_SelfSchedule (مراجعة 12-04: جدوله يحطه مسؤوله)")
	sched(aliTok, 201, omar, fixed, "علي يحط جدول عمر")
	sched(aliTok, 400, omar, fixed, "جدول ثاني من نفس اليوم")

	// ── «دوامي» (٣.٣): حضر 10:00 ودوامه 8:00 = تأخير 120 دقيقة ──
	mv := e.Must(omarTok, 200, "GET", "/api/v1/me/attendance", nil)
	var todayRow map[string]any
	for _, x := range mv["days"].([]any) {
		if x.(map[string]any)["date"] == today {
			todayRow = x.(map[string]any)
		}
	}
	if todayRow == nil || todayRow["status"] != "late" || todayRow["lateMin"].(float64) != 120 {
		t.Errorf("اليوم: %v", todayRow)
	}
	sum := mv["summary"].(map[string]any)
	if sum["late"].(float64) != 1 || sum["lateMin"].(float64) != 120 || sum["absent"].(float64) != 0 {
		t.Errorf("ملخص عمر: %v", sum)
	}
	if mv["schedule"].(map[string]any)["shift"] != "morning" {
		t.Errorf("جدوله اليوم: %v", mv["schedule"])
	}
	e.Expect(omarTok, 400, "GET", "/api/v1/me/attendance?month=12-2026", nil, "شهر بصيغة غلط")

	// ── نفس الرقم للكل: الموظف والمدير يشوفون نفس الملخص ──
	am := e.Must(aliTok, 200, "GET", "/api/v1/attendance/accounts/"+omar, nil)
	if am["summary"].(map[string]any)["lateMin"] != sum["lateMin"] {
		t.Error("المدير يشوف رقم غير رقم الموظف")
	}
	e.Expect(aliTok, 404, "GET", "/api/v1/attendance/accounts/"+zaid, nil, "علي يشوف دوام زيد")
	e.Expect(omarTok, 404, "GET", "/api/v1/attendance/accounts/"+ali, nil, "عمر يشوف دوام غيره")
	team := e.Must(aliTok, 200, "GET", "/api/v1/attendance/team", nil)["list"].([]any)
	names := map[string]bool{}
	for _, x := range team {
		names[x.(map[string]any)["name"].(string)] = true
	}
	if !names["عمر"] || !names["علي"] || names["زيد"] {
		t.Errorf("فريق علي = وحدته بس: %v", names)
	}
	if all := e.Must(O, 200, "GET", "/api/v1/attendance/team", nil)["list"].([]any); len(all) != 3 {
		t.Errorf("المالك يشوف كل الموظفين (بلا المالك): %d", len(all))
	}

	// ── ١.٤ تغيير الشفت ليوم بموافقة: حضوره بوقت الشفت الجديد مو تأخير ──
	shift := func(tok string, want int, body map[string]any, why string) {
		t.Helper()
		e.Expect(tok, want, "POST", "/api/v1/me/attendance/shift-changes", body, why)
	}
	yesterday := clock.Format(clock.Day(now).AddDate(0, 0, -1))
	shift(omarTok, 400, map[string]any{"day": yesterday, "shift": "morning", "start": "10:00", "end": "18:00", "reason": "موعد"}, "للماضي")
	shift(zaidTok, 400, map[string]any{"day": today, "shift": "morning", "start": "10:00", "end": "18:00", "reason": "موعد"}, "بلا جدول ثابت")
	shift(omarTok, 400, map[string]any{"day": today, "shift": "morning", "start": "10:00", "end": "18:00"}, "بلا سبب")
	shift(omarTok, 201, map[string]any{"day": today, "shift": "morning", "start": "10:00", "end": "18:00", "reason": "موعد طبيب الصبح"}, "عمر يطلب")
	shift(omarTok, 400, map[string]any{"day": today, "shift": "evening", "start": "14:00", "end": "22:00", "reason": "مرة ثانية"}, "طلبين لنفس اليوم")
	tasks := e.Must(aliTok, 200, "GET", "/api/v1/me/approvals/tasks", nil)["list"].([]any)
	if len(tasks) != 1 {
		t.Fatalf("الطلب لازم يوصل لعلي (فوگ كرسي عمر): %v", tasks)
	}
	e.Must(aliTok, 200, "POST", "/api/v1/me/approvals/tasks/"+tasks[0].(map[string]any)["id"].(string)+"/decide", map[string]string{"decision": "approve"})
	if sc := e.Must(omarTok, 200, "GET", "/api/v1/me/attendance/shift-changes", nil)["list"].([]any); len(sc) != 1 || sc[0].(map[string]any)["status"] != "approved" {
		t.Errorf("طلبات تغيير الشفت: %v", sc)
	}
	for _, x := range e.Must(omarTok, 200, "GET", "/api/v1/me/attendance", nil)["days"].([]any) {
		if d := x.(map[string]any); d["date"] == today && (d["status"] != "present" || d["lateMin"].(float64) != 0) {
			t.Errorf("بعد تغيير الشفت لـ10:00 حضوره 10:00 بوقته: %v", d)
		}
	}

	// ── الإكسل (٩.٢): بنطاقه بس، وبيه نفس الأرقام ──
	code, _ := e.Call(aliTok, "GET", "/api/v1/attendance/export", nil)
	if code != 200 {
		t.Errorf("إكسل علي: %d", code)
	}
	e.Expect(aliTok, 404, "GET", "/api/v1/attendance/export?account="+zaid, nil, "إكسل موظف برّا وحدته")
	e.Expect(zaidTok, 404, "GET", "/api/v1/attendance/export", nil, "زيد بلا صلاحية")
	sheets, err := svc.Export(context.Background(), core.Actor{Kind: core.Staff, ID: ali}, core.Scope{Units: map[string]bool{u["cam"]: true}}, "", omar)
	if err != nil || len(sheets) != 2 || len(sheets[0].Rows) != 1 || sheets[0].Rows[0][5] != 0 { // بعد تغيير الشفت
		t.Errorf("ورقة الملخص لعمر: %v %v", sheets, err)
	}

	// ── جدول جديد من باچر يسكّر القديم باليوم ──
	sched(aliTok, 201, omar, map[string]any{"kind": "flexible", "from": tomorrow, "reason": "صار مرن"}, "مرن من باچر")
	list := e.Must(aliTok, 200, "GET", "/api/v1/attendance/accounts/"+omar+"/schedules", nil)["list"].([]any)
	if len(list) != 2 || list[1].(map[string]any)["to"] != today || list[0].(map[string]any)["to"] != nil {
		t.Errorf("الجداول: %v", list)
	}

	// ── العطل الرسمية (١.٥) ──
	e.Expect(aliTok, 404, "POST", "/api/v1/attendance/holidays", map[string]string{"day": tomorrow, "nameAr": "عطلة"}, "علي يحط عطلة")
	h := e.Must(O, 201, "POST", "/api/v1/attendance/holidays", map[string]string{"day": tomorrow, "nameAr": "عطلة رسمية"})["id"].(string)
	e.Expect(O, 400, "POST", "/api/v1/attendance/holidays", map[string]string{"day": tomorrow, "nameAr": "ثانية"}, "عطلتين بنفس اليوم")
	e.Expect(O, 400, "POST", "/api/v1/attendance/holidays", map[string]string{"day": "25-12", "nameAr": "غلط"}, "تاريخ غلط")
	month := clock.Day(now).AddDate(0, 0, 1).Format("2006-01")
	for _, x := range e.Must(omarTok, 200, "GET", "/api/v1/me/attendance?month="+month, nil)["days"].([]any) {
		if row := x.(map[string]any); row["date"] == tomorrow && (row["status"] != "holiday" || row["holiday"] != "عطلة رسمية") {
			t.Errorf("باچر عطلة: %v", row)
		}
	}
	e.Expect(O, 400, "POST", "/api/v1/attendance/holidays/"+h+"/stop", map[string]string{}, "إيقاف بلا سبب")
	e.Must(O, 200, "POST", "/api/v1/attendance/holidays/"+h+"/stop", map[string]string{"reason": "انلغت"})
	e.Must(O, 200, "POST", "/api/v1/attendance/networks/"+net+"/stop", map[string]string{"reason": "غيرنا الإنترنت"})
	e.Expect(O, 404, "POST", "/api/v1/attendance/networks/"+net+"/stop", map[string]string{"reason": "مرة ثانية"}, "إيقاف الموقوفة")

	// ── القاعدة تحمي نفسها ──
	for _, q := range []string{
		`DELETE FROM attendance_checkins`,
		`DELETE FROM attendance_shift_changes`,
		`UPDATE attendance_shift_changes SET start_min = 0`,
		`UPDATE attendance_checkins SET at = now()`,
		`DELETE FROM attendance_schedules`,
		`UPDATE attendance_schedules SET start_min = 0 WHERE kind = 'fixed'`,
		`DELETE FROM attendance_holidays`,
		`UPDATE attendance_holidays SET name_ar = 'تغيير'`,
		`UPDATE attendance_networks SET active = true`,
		`INSERT INTO attendance_schedules (account_id, kind, valid_from, reason) VALUES ('` + omar + `', 'flexible', '2099-01-01', 'تداخل؟')`,
	} {
		if _, err := e.DB.Exec(q); err == nil {
			t.Errorf("القاعدة قبلت: %s", q)
		}
	}
	var n int
	e.DB.QueryRow(`SELECT count(*) FROM audit_log WHERE action LIKE 'attendance.%' AND outcome = 'ok'`).Scan(&n)
	if n != 7 { // جدولين، عطلة وإيقافها، شبكة وإيقافها، طلب تغيير شفت
		t.Errorf("سجل الدوام %d (المتوقع 7)", n)
	}
}
