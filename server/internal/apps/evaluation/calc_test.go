package evaluation_test

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"alamani/internal/apps/attendance"
	"alamani/internal/apps/evaluation"
	"alamani/internal/apps/payroll"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

func TestRule_4_MoneyEffect(t *testing.T) {
	for _, c := range []struct {
		brought       int64
		factor, bonus float64
	}{{0, 0.5, 0}, {500, 0.75, 0}, {1000, 1, 0}, {1250, 1, 2}, {1099, 1, 0}, {3000, 1, 10}} {
		f, b := evaluation.MoneyEffect(1000, c.brought)
		if math.Abs(f-c.factor) > 1e-9 || b != c.bonus {
			t.Errorf("اللي دخّله %d من 1000: × %v + %v (المتوقع × %v + %v)", c.brought, f, b, c.factor, c.bonus)
		}
	}
}

func TestEvaluationCompute(t *testing.T) {
	y, mo, _ := time.Now().In(clock.Baghdad).Date()
	m := time.Date(y, mo, 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 0) // الشهر اللي فات (كامل)
	M, dim := m.Format("2006-01"), m.AddDate(0, 1, -1).Day()
	day := func(d int) time.Time { return m.AddDate(0, 0, d-1) }
	at := func(d, h, min int) time.Time {
		return time.Date(m.Year(), m.Month(), d, h, min, 0, 0, clock.Baghdad)
	}
	var svc *evaluation.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		svc = evaluation.New(e.DB, e.Eng)
		svc.Att = attendance.New(e.DB, nil)
		evaluation.Mount(rt, svc)
	})
	O, me := e.Owner, e.OwnerActor().ID
	u := e.Unit("field", "office")
	pos := func(unit, kind, code string, rank int) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": unit, "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": rank, "allowsMultiple": true})["id"].(string)
	}
	techPos, mgrPos, empPos := pos(u["field"], "technician", "tech", 10), pos(u["field"], "unit_manager", "boss", 60), pos(u["office"], "employee", "clerk", 10)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "view", "nameAr": "تقييمات الوحدة", "actions": []string{"evaluation.view"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": mgrPos, "roleId": role, "scope": "unit"})
	assign := func(acc, p string) {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": acc, "positionId": p, "startDate": apptest.Day(0)})
	}
	tech, techTok := e.Staff("tech", "فني")
	lead, _ := e.Staff("lead", "ليدر")
	boss, bossTok := e.Staff("chief", "مسؤول")
	clerk, clerkTok := e.Staff("clerk", "موظف المكتب")
	assign(tech, techPos)
	assign(boss, mgrPos)
	assign(clerk, empPos)

	tx, _ := e.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	must := func(_ any, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// الدوام: كل أيام الشهر 8:00–16:00. الفني: 3 غياب، تأخيرين (واحد بعذر مقبول). موظف المكتب: 40٪ بس
	for _, a := range []string{tech, clerk} {
		must(tx.Exec(`INSERT INTO attendance_schedules (account_id, kind, shift, start_min, end_min, days, valid_from, reason, created_by) VALUES ($1, 'fixed', 'morning', 480, 960, 127, $2, 'دوام', $3)`, a, m, me))
	}
	for d := 1; d <= dim; d++ {
		if d <= 3 {
			continue
		}
		h, mi := 7, 55
		if d == 4 || d == 5 {
			h, mi = 9, 30 // تأخير
		}
		must(tx.Exec(`INSERT INTO attendance_checkins (account_id, day, at, source, ip) VALUES ($1, $2, $3, 'network', '10.0.0.1')`, tech, day(d), at(d, h, mi)))
	}
	presentClerk := int(math.Round(float64(dim) * 0.4))
	for d := 1; d <= presentClerk; d++ {
		must(tx.Exec(`INSERT INTO attendance_checkins (account_id, day, at, source, ip) VALUES ($1, $2, $3, 'network', '10.0.0.1')`, clerk, day(d), at(d, 7, 50)))
	}
	must(tx.Exec(`INSERT INTO eval_late_excuses (account_id, day, reason, status, decided_by, decided_at) VALUES ($1, $2, 'زحمة', 'accepted', $3, now())`, tech, day(4), boss))
	// النجوم: 4 و5 تنحسب، و1 معلّق ما ينحسب
	for _, x := range []struct {
		stars  int
		status string
	}{{4, "counted"}, {5, "counted"}, {1, "pending"}} {
		var b string
		must(nil, tx.QueryRow(`INSERT INTO bookings (customer_id, kind_id, status, appointment, shift, start_min, duration_minutes, done_at) VALUES (gen_random_uuid(), gen_random_uuid(), 'done', $1, 'morning', 600, 60, $2) RETURNING id`, day(10), at(10, 12, 0)).Scan(&b))
		must(tx.Exec(`INSERT INTO eval_ratings (subject_id, rater_id, source, booking_id, stars, reason, status, created_at) VALUES ($1, $2, 'crew', $3, $4, 'سبب', $5, $6)`, tech, lead, b, x.stars, x.status, at(10, 13, 0)))
	}
	var ob string // تقييم بالشهر اللي قبله — ما ينحسب
	must(nil, tx.QueryRow(`INSERT INTO bookings (customer_id, kind_id, status, appointment, shift, start_min, duration_minutes, done_at) VALUES (gen_random_uuid(), gen_random_uuid(), 'done', $1, 'morning', 600, 60, $2) RETURNING id`, day(1), at(1, 9, 0).AddDate(0, 0, -2)).Scan(&ob))
	must(tx.Exec(`INSERT INTO eval_ratings (subject_id, rater_id, source, booking_id, stars, status, created_at) VALUES ($1, $2, 'crew', $3, 5, 'counted', $4)`, tech, lead, ob, at(1, 9, 0).AddDate(0, 0, -2)))
	// المهام: وحدة بموعدها (1) ووحدة فات موعدها ومفتوحة (0)
	must(tx.Exec(`INSERT INTO eval_tasks (assignee_id, assigned_by, title, due_on, status, claimed_at, done_by, done_at) VALUES ($1, $2, 'جرد', $3, 'done', $4, $2, $4)`, tech, boss, day(12), at(12, 10, 0)))
	must(tx.Exec(`INSERT INTO eval_tasks (assignee_id, assigned_by, title, due_on) VALUES ($1, $2, 'تنظيف', $3)`, tech, boss, day(15)))
	// مشكلة ثبت غلطه بيها
	must(tx.Exec(`INSERT INTO eval_problems (party_a, party_b, reported_by, description, status, at_fault, decided_by, decided_at, note) VALUES ($1, $2, $2, 'خلاف على الشغل بالموقع', 'decided', $1, $3, $4, 'هو الغلطان')`, tech, lead, boss, at(20, 10, 0)))
	// الجرد: 10 أيام وعدّته كاملة
	var tool string
	must(nil, tx.QueryRow(`INSERT INTO tool_items (code, name_ar) VALUES ('drill', 'دريل') RETURNING id`).Scan(&tool))
	for d := 6; d < 16; d++ {
		var c string
		must(nil, tx.QueryRow(`INSERT INTO tool_checks (account_id, day) VALUES ($1, $2) RETURNING id`, tech, day(d)).Scan(&c))
		must(tx.Exec(`INSERT INTO tool_check_lines (check_id, tool_id, expected, present) VALUES ($1, $2, 1, 1)`, c, tool))
	}
	must(tx.Exec(`INSERT INTO eval_extra_work (account_id, month, points, reason, granted_by) VALUES ($1, $2, 2, 'ساعد بالجرد', $3)`, tech, m, boss))
	// تقرير موظف المكتب: 5 نجوم
	var rep string
	must(nil, tx.QueryRow(`INSERT INTO eval_reports (account_id, day, body) VALUES ($1, $2, 'رتبت الملفات وردّيت على البريد') RETURNING id`, clerk, day(5)).Scan(&rep))
	must(tx.Exec(`INSERT INTO eval_ratings (subject_id, rater_id, source, report_id, stars, status, created_at) VALUES ($1, $2, 'report', $3, 5, 'counted', $4)`, clerk, boss, rep, at(5, 18, 0)))
	tx.Commit()

	// ── الحسبة ──
	res := map[string]map[string]any{}
	for _, x := range e.Must(O, 200, "GET", "/api/v1/evaluation/results?month="+M, nil)["list"].([]any) {
		res[x.(map[string]any)["accountId"].(string)] = x.(map[string]any)
	}
	if res[me] != nil {
		t.Error("TestRule_0_OwnerNeverEvaluated")
	}
	r := res[tech]
	if r == nil || r["group"] != "tech" || r["suggested"] != true {
		t.Fatalf("TestRule_0_3_SuggestedGroup (الفني ← مجموعة الفني): %v", r)
	}
	items := map[string]any{}
	for _, it := range r["items"].([]any) {
		items[it.(map[string]any)["code"].(string)] = it.(map[string]any)["score"]
	}
	r1 := func(v float64) float64 { return math.Round(v*10) / 10 }
	present := float64(dim - 3)
	want := map[string]float64{
		"rating_leader": 90,                                       // ت١ (4+5)/2 × 20 — المعلّق والشهر اللي قبله ما ينحسبون
		"attendance":    r1((present - 0.5) * 100 / float64(dim)), // ت٢ تأخير واحد بلا عذر
		"tools":         r1(10 / present * 100),                   // ت٣
		"tasks":         50,                                       // ت٤
		"colleagues":    r1(75 * present / float64(dim)),          // ٠.١٢ × الحضور (ت٢٣)
	}
	for k, v := range want {
		if got, ok := items[k].(float64); !ok || got != v {
			t.Errorf("TestRule_2_Item %s = %v (المتوقع %v)", k, items[k], v)
		}
	}
	weights := map[string]float64{"rating_leader": 30, "attendance": 20, "tools": 15, "tasks": 10, "colleagues": 5}
	var sum float64
	for k, w := range weights {
		sum += want[k] * w
	}
	itemsScore := r1(sum / 80)
	notesScore := 100.0
	if want["attendance"] < 90 {
		notesScore -= 30
	}
	notesScore -= 20 + 20 // المهام تحت 80 والعدّة تحت 90
	if r["itemsScore"].(float64) != itemsScore || r["notesScore"].(float64) != notesScore {
		t.Errorf("TestRule_0_1_80_20: البنود %v (%v) الملاحظات %v (%v)", r["itemsScore"], itemsScore, r["notesScore"], notesScore)
	}
	if f := r["final"].(float64); math.Abs(f-r1(itemsScore*0.8+notesScore*0.2+2)) > 0.11 {
		t.Errorf("TestRule_0_11_FinalWithExtra: %v", f)
	}
	if r["attendanceFactor"].(float64) != 1 {
		t.Errorf("الحضور فوگ 80٪ ← بلا عامل: %v", r["attendanceFactor"])
	}

	c := res[clerk]
	if c == nil || c["group"] != "support" {
		t.Fatalf("موظف ← الدعم: %v", c)
	}
	attPct := r1(float64(presentClerk) * 100 / float64(dim))
	if f := c["attendanceFactor"].(float64); math.Abs(f-attPct/80) > 0.001 {
		t.Errorf("TestRule_0_7_AttendanceFactor: %v (المتوقع %v)", f, attPct/80)
	}
	if b, f := c["base"].(float64), c["final"].(float64); math.Abs(f-r1(b*attPct/80)) > 0.11 {
		t.Errorf("TestRule_0_7_FinalTimesFactor: %v × %v ≠ %v", b, attPct/80, f)
	}
	if res[lead]["final"] != nil {
		t.Errorf("TestRule_0_10_NoData (الليدر بلا أي بيانات): %v", res[lead]["final"])
	}

	// ── ٠.٨ منو يشوف ──
	if rs := e.Must(bossTok, 200, "GET", "/api/v1/evaluation/results?month="+M, nil)["list"].([]any); len(rs) != 2 {
		t.Errorf("TestRule_0_8_ManagerSeesUnit (الفني والمسؤول بس، مو المكتب): %d", len(rs))
	}
	e.Expect(clerkTok, 404, "GET", "/api/v1/evaluation/results?month="+M, nil, "الموظف ما يشوف غيره")
	my := e.Must(techTok, 200, "GET", "/api/v1/me/evaluation/score?month="+M, nil)
	if my["final"] != r["final"] {
		t.Errorf("TestRule_0_13_OneNumber (تقييمي = اللي يشوفه المدير): %v ≠ %v", my["final"], r["final"])
	}

	// ── ٠.٣ الأوزان والمجموعات ──
	next := time.Date(y, mo, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1, 0).Format("2006-01")
	ws := map[string]int{"rating_leader": 40, "attendance": 20, "tools": 10, "tasks": 5, "colleagues": 5}
	e.Expect(bossTok, 404, "POST", "/api/v1/evaluation/weights/tech", map[string]any{"from": next, "weights": ws}, "للمالك")
	e.Expect(O, 400, "POST", "/api/v1/evaluation/weights/tech", map[string]any{"from": M, "weights": ws}, "TestRule_0_3_NoPastWeights")
	ws["tools"] = 15
	e.Expect(O, 400, "POST", "/api/v1/evaluation/weights/tech", map[string]any{"from": next, "weights": ws}, "TestRule_0_3_Sum80")
	ws["tools"] = 10
	e.Must(O, 201, "POST", "/api/v1/evaluation/weights/tech", map[string]any{"from": next, "weights": ws})
	if again := e.Must(O, 200, "GET", "/api/v1/evaluation/results?month="+M, nil)["list"].([]any); len(again) == 0 {
		t.Fatal("النتائج")
	} else {
		for _, x := range again {
			if x := x.(map[string]any); x["accountId"] == tech && x["final"] != r["final"] {
				t.Errorf("TestRule_0_3_WeightsFromMonth (الأوزان الجديدة ما تغيّر الشهر اللي فات): %v ≠ %v", x["final"], r["final"])
			}
		}
	}
	// مراجعة 12-04: الهدف مشتق من الراتب — المدير يشوف النسبة بس، والمالك المبالغ
	svc.Pay = payroll.New(e.DB, nil)
	if _, err := e.DB.Exec(`INSERT INTO payroll_salaries (account_id, amount, valid_from, reason, created_by) VALUES ($1, 900000, $2, 'تعيين', $3)`, tech, m, me); err != nil {
		t.Fatal(err)
	}
	if _, err := e.DB.Exec(`INSERT INTO payroll_profiles (account_id, kind, updated_by) VALUES ($1, 'earner', $2)`, tech, me); err != nil {
		t.Fatal(err)
	}
	money := func(tok string) map[string]any {
		for _, x := range e.Must(tok, 200, "GET", "/api/v1/evaluation/results?month="+M, nil)["list"].([]any) {
			if x := x.(map[string]any); x["accountId"] == tech {
				mo, _ := x["money"].(map[string]any)
				return mo
			}
		}
		return nil
	}
	if mo := money(O); mo == nil || mo["target"].(float64) <= 0 {
		t.Fatalf("المالك يشوف الهدف: %v", mo)
	}
	if mo := money(bossTok); mo == nil || mo["target"] != nil || mo["brought"] != nil { // TestFix_L1: المخفي null مو صفر
		t.Errorf("TestRule_7_1_NoSalaryToManager (المدير ما يشوف مبلغ الهدف): %v", mo)
	}
	// مراجعة الهجوم C38: البيّاع — حجز سجّله وانعاد فتحه بعد الاعتماد ما ينحسب «دخّله» لحد ما ينعاد تدقيقه ويتعتمد
	e.Must(O, 200, "PUT", "/api/v1/evaluation/members/"+clerk, map[string]any{"group": "sales"})
	must(e.DB.Exec(`INSERT INTO payroll_salaries (account_id, amount, valid_from, reason, created_by) VALUES ($1, 900000, $2, 'تعيين', $3)`, clerk, m, me))
	must(e.DB.Exec(`INSERT INTO payroll_profiles (account_id, kind, updated_by) VALUES ($1, 'earner', $2)`, clerk, me))
	tx3, _ := e.DB.Begin()
	tx3.Exec(`SET LOCAL session_replication_role = replica`)
	for _, x := range []struct {
		round    int
		received int
	}{{1, 300000}, {2, 400000}} {
		var b string
		must(nil, tx3.QueryRow(`INSERT INTO bookings (customer_id, kind_id, status, appointment, shift, start_min, duration_minutes, created_by, round, done_at) VALUES (gen_random_uuid(), gen_random_uuid(), CASE $3::int WHEN 1 THEN 'done' ELSE 'in_progress' END, $1, 'morning', 600, 60, $2, $3, CASE $3::int WHEN 1 THEN now() END) RETURNING id`, day(9), clerk, x.round).Scan(&b))
		must(tx3.Exec(`INSERT INTO booking_audits (booking_id, verdict, kind, expected, received, status, invoice_no, audited_by, approved_by, approved_at) VALUES ($1, 'match', 'normal', $2, $2, 'approved', $3, $4, $4, $5)`, b, x.received, "S-"+b[:8], me, at(10, 12, 0)))
	}
	tx3.Commit()
	var sold any
	for _, x := range e.Must(O, 200, "GET", "/api/v1/evaluation/results?month="+M, nil)["list"].([]any) {
		if x := x.(map[string]any); x["accountId"] == clerk {
			if mo, _ := x["money"].(map[string]any); mo != nil {
				sold = mo["brought"]
			}
		}
	}
	if sold != float64(300000) {
		t.Errorf("TestFix_C38_ReopenedNotSalesBrought (300,000 الحالي بس، مو 400,000 المنعاد فتحه): %v", sold)
	}
	svc.Pay = nil
	if _, err := e.DB.Exec(`UPDATE eval_weights SET weight = 1`); err == nil {
		t.Error("الأوزان ما تتعدل")
	}
	e.Expect(O, 400, "PUT", "/api/v1/evaluation/members/"+clerk, map[string]any{"group": "boss"}, "مجموعة مو معروفة")
	e.Must(O, 200, "PUT", "/api/v1/evaluation/members/"+clerk, map[string]any{"group": "accountant"})
	for _, x := range e.Must(O, 200, "GET", "/api/v1/evaluation/members", nil)["list"].([]any) {
		if x := x.(map[string]any); x["accountId"] == clerk && (x["group"] != "accountant" || x["suggested"] != false) {
			t.Errorf("TestRule_0_3_OwnerSetsGroup: %v", x)
		}
	}

	// ت٣٥ «السيارات والصيانة» للمخازن: الأيام اللي انقيّمت بيها كل السيارات الفعّالة ÷ أيام دوامه
	e.Must(O, 200, "PUT", "/api/v1/evaluation/members/"+clerk, map[string]any{"group": "stores"})
	cars := func() map[string]any {
		for _, x := range e.Must(O, 200, "GET", "/api/v1/evaluation/results?month="+M, nil)["list"].([]any) {
			if x := x.(map[string]any); x["accountId"] == clerk {
				for _, it := range x["items"].([]any) {
					if it := it.(map[string]any); it["code"] == "cars" {
						return it
					}
				}
			}
		}
		return nil
	}
	if it := cars(); it == nil || it["score"] != nil {
		t.Errorf("TestRule_ت35_NoFleetNoData (ماكو سيارات ← الوزن يتوزع): %v", it)
	}
	var v1, v2, v3 string
	e.DB.QueryRow(`INSERT INTO fleet_vehicles (name, plate, created_by, created_at) VALUES ('هايلوكس', '111', $1, $2) RETURNING id`, me, m).Scan(&v1)
	e.DB.QueryRow(`INSERT INTO fleet_vehicles (name, plate, created_by, created_at) VALUES ('كيا', '222', $1, $2) RETURNING id`, me, m).Scan(&v2)
	// مراجعة 12-04 (ثانية): سيارة انضافت باليوم 5 ما تخرّب الأيام اللي قبلها، ويوم ما داوم بيه ما ينحسب حتى لو كلها انقيّمت
	e.DB.QueryRow(`INSERT INTO fleet_vehicles (name, plate, created_by, created_at) VALUES ('تويوتا', '333', $1, $2) RETURNING id`, me, m.AddDate(0, 0, 4)).Scan(&v3)
	absent := m.AddDate(0, 0, presentClerk+2)
	for _, v := range []string{v1, v2, v3} {
		if _, err := e.DB.Exec(`INSERT INTO fleet_ratings (vehicle_id, day, scores, score, by_id) VALUES ($1, $2, '{"technical":4}', 100, $3)`, v, absent, me); err != nil {
			t.Fatal(err)
		}
	}
	for d := 1; d <= 4; d++ {
		for _, v := range []string{v1, v2} {
			if d == 4 && v == v2 {
				continue // اليوم الرابع وحدة بس ← ما ينحسب
			}
			if _, err := e.DB.Exec(`INSERT INTO fleet_ratings (vehicle_id, day, scores, score, by_id) VALUES ($1, $2, '{"technical":4}', 100, $3)`, v, m.AddDate(0, 0, d), me); err != nil {
				t.Fatal(err)
			}
		}
	}
	if it := cars(); it == nil || it["score"] == nil || !strings.Contains(it["evidence"].(string), "بـ3 يوم") {
		t.Errorf("TestRule_ت35_CarsAllRatedDays (أيام دوامه بس، والسيارة من يوم إضافتها): %v", it)
	}

	// ت٥٩ «الأقسام بموعدها» (DESIGN-WORK ٣): معتمد وآخر إرسال قبل نهاية يوم الموعد ÷ تخصصاته اللي موعدها بالشهر
	e.Must(O, 200, "PUT", "/api/v1/evaluation/members/"+clerk, map[string]any{"group": "design"})
	var live, gone string
	e.DB.QueryRow(`INSERT INTO design_sets (title, created_by) VALUES ('بيت', $1) RETURNING id`, me).Scan(&live)
	e.DB.QueryRow(`INSERT INTO design_sets (title, created_by, archived_at) VALUES ('ملغي', $1, now()) RETURNING id`, me).Scan(&gone)
	for _, x := range []struct {
		set, disc, who string
		due            time.Time
		status         string
		sent           any
	}{
		{live, "arch", clerk, day(5), "approved", at(5, 23, 50)},         // بموعده
		{live, "struct", clerk, day(10), "approved", at(11, 0, 10)},      // بعد نص الليل = متأخر
		{live, "electrical", clerk, day(12), "in_progress", nil},         // فات وما انرسل = متأخر
		{live, "ceramic", clerk, day(13), "review", at(13, 9, 0)},        // انرسل بموعده وبعده بالمراجعة = بموعده (تأخير المراجع مو عليه)
		{live, "cameras", tech, day(15), "approved", at(14, 9, 0)},       // مو إله
		{live, "network", clerk, day(dim).AddDate(0, 0, 1), "todo", nil}, // موعده الشهر الجاي
		{gone, "arch", clerk, day(8), "todo", nil},                       // صيت مؤرشف
	} {
		if _, err := e.DB.Exec(`INSERT INTO design_sections (set_id, discipline, assignee_id, due_date, status, submitted_at) VALUES ($1, $2, $3, $4, $5, $6)`,
			x.set, x.disc, x.who, x.due.Format("2006-01-02"), x.status, x.sent); err != nil {
			t.Fatal(err)
		}
	}
	for _, x := range e.Must(O, 200, "GET", "/api/v1/evaluation/results?month="+M, nil)["list"].([]any) {
		if x := x.(map[string]any); x["accountId"] == clerk {
			found := false
			for _, it := range x["items"].([]any) {
				if it := it.(map[string]any); it["code"] == "sections" {
					found = true
					if sc, _ := it["score"].(float64); math.Abs(sc-50) > 0.1 || !strings.Contains(it["evidence"].(string), "2 من 4") {
						t.Errorf("TestRule_ت59_SectionsOnTime: %v", it)
					}
				}
			}
			if !found {
				t.Error("بند الأقسام ما طلع لمجموعة التصميم")
			}
		}
	}

	// ت٦٠ التقنيين: محطات التقني (الفريق كله) · المعالجة (اللي سكّره بالتلفون وما رجع) · التنسيق (اللي ثبّته)
	e.Must(O, 200, "PUT", "/api/v1/evaluation/members/"+clerk, map[string]any{"group": "technicians"})
	tx2, _ := e.DB.Begin()
	tx2.Exec(`SET LOCAL session_replication_role = replica`)
	bk := func(status string, created time.Time, extra string, args ...any) string {
		t.Helper()
		var id string
		q := `INSERT INTO bookings (customer_id, kind_id, status, appointment, shift, start_min, duration_minutes, created_at` + extra + `) VALUES (gen_random_uuid(), gen_random_uuid(), $1, $2, 'morning', 600, 60, $3`
		for i := range args {
			q += fmt.Sprintf(", $%d", i+4)
		}
		if err := tx2.QueryRow(q+`) RETURNING id`, append([]any{status, day(20).Format("2006-01-02"), created}, args...)...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	ev := func(b, kind, to, data string, at time.Time, by string) {
		t.Helper()
		if _, err := tx2.Exec(`INSERT INTO booking_events (booking_id, kind, to_status, data, by_id, at) VALUES ($1, $2, NULLIF($3, ''), $4, $5, $6)`, b, kind, to, data, by, at); err != nil {
			t.Fatal(err)
		}
	}
	transfer := `{"to":"technicians"}`
	b1, b2, b3, b4, b5 := bk("new", at(3, 9, 0), ""), bk("closed", at(3, 9, 0), ", resolution, closed_by, done_at", "phone", clerk, at(3, 13, 0).AddDate(0, 0, -30)), bk("new", at(4, 9, 0), ""), bk("new", at(6, 9, 0), ""), bk("new", at(1, 9, 0).AddDate(0, 0, -5), "")
	ev(b1, "transfer", "", transfer, at(3, 10, 0), me)
	ev(b1, "tech_visit", "", `{}`, at(3, 11, 30), tech) // ساعة ونص ✓
	ev(b2, "transfer", "", transfer, at(3, 10, 0), me)
	ev(b2, "status", "closed", `{"resolution":"phone"}`, at(3, 13, 0), clerk) // 3 ساعات ✗
	ev(b3, "transfer", "", transfer, at(4, 20, 0), me)
	ev(b3, "tech_crew", "", `{}`, at(5, 9, 30), tech)                   // برا الدوام ← لحد 10 الصبح ✓
	ev(b4, "transfer", "", transfer, at(6, 10, 0), me)                  // ما انقرر ✗
	ev(b5, "transfer", "", transfer, at(1, 9, 0).AddDate(0, 0, -5), me) // الشهر اللي قبله — ما ينحسب
	b8, b9 := bk("new", at(7, 9, 0), ""), bk("cancelled", at(9, 9, 0), ", cancel_reason", "الزبون ما يريد")
	ev(b8, "transfer", "", transfer, at(7, 15, 0), me)
	ev(b8, "tech_visit", "", `{}`, at(8, 8, 30), tech) // 3 العصر: ساعة اليوم وساعة باچر ← لحد 9 الصبح ✓
	ev(b9, "transfer", "", transfer, at(9, 10, 0), me) // انلغى وهو عندهم بلا قرار ← ما ينحسب
	// المعالجة: b2 رجع عليه خلال 30 يوم ✗، b6 ما رجع ✓، b7 رجع بعد 40 يوم ✓
	b6 := bk("closed", at(7, 9, 0), ", resolution, closed_by, done_at", "phone", clerk, at(7, 10, 0).AddDate(0, 0, -30))
	b7 := bk("closed", at(8, 9, 0), ", resolution, closed_by, done_at", "phone", clerk, at(8, 10, 0).AddDate(0, 0, -30))
	bk("closed", at(9, 9, 0), ", resolution, closed_by, done_at", "phone", clerk, at(9, 10, 0)) // تسكّر بالشهر نفسه ← ينحسب الشهر الجاي
	bk("new", at(12, 9, 0).AddDate(0, 0, -30), ", return_of", b2)
	bk("new", at(8, 9, 0).AddDate(0, 0, 10), ", return_of", b7) // 40 يوم بعد ما تسكّر
	_ = b6
	bk("closed", at(9, 9, 0), ", resolution, closed_by, done_at", "phone", tech, at(9, 10, 0).AddDate(0, 0, -30)) // مو إله
	// التنسيق: c1 ✓✓ · c2 تثبيته متأخر ✗ والليدر قبل الموعد ✓ · c3 ✓✓ ← (2 تثبيت + 3 ليدر) ÷ 6
	c1, c2, c3 := bk("confirmed", at(8, 9, 0), ""), bk("confirmed", at(9, 9, 0), ""), bk("confirmed", at(10, 9, 0), "")
	ev(c1, "status", "confirmed", `{"crew":true}`, at(8, 15, 0), clerk)
	ev(c2, "status", "confirmed", `{"crew":true}`, at(11, 9, 0), clerk)
	ev(c3, "status", "confirmed", `{"crew":true}`, at(10, 15, 0), clerk)
	var c4 string // ثبّته خلال يوم وموعده الشهر الجاي بلا ليدر بعد ← شق الليدر ما ينحسب لحد الموعد
	if err := tx2.QueryRow(`INSERT INTO bookings (customer_id, kind_id, status, appointment, shift, start_min, duration_minutes, created_at) VALUES (gen_random_uuid(), gen_random_uuid(), 'confirmed', $1, 'morning', 600, 60, $2) RETURNING id`, day(dim).AddDate(0, 0, 10).Format("2006-01-02"), at(20, 9, 0)).Scan(&c4); err != nil {
		t.Fatal(err)
	}
	ev(c4, "status", "confirmed", `{"crew":true}`, at(20, 12, 0), clerk)
	if _, err := tx2.Exec(`INSERT INTO booking_crew (booking_id, account_id, role, assigned_by, assigned_at) VALUES ($1, $4, 'leader', $4, $5), ($2, $4, 'leader', $4, $6), ($3, $4, 'leader', $4, $7)`, c1, c2, c3, lead, at(8, 15, 0), at(12, 10, 0), at(15, 10, 0)); err != nil {
		t.Fatal(err)
	}
	if err := tx2.Commit(); err != nil {
		t.Fatal(err)
	}
	got := map[string]map[string]any{}
	for _, x := range e.Must(O, 200, "GET", "/api/v1/evaluation/results?month="+M, nil)["list"].([]any) {
		if x := x.(map[string]any); x["accountId"] == clerk {
			for _, it := range x["items"].([]any) {
				got[it.(map[string]any)["code"].(string)] = it.(map[string]any)
			}
		}
	}
	for code, want := range map[string]float64{"tech_stations": 60, "treatment": 66.7, "coordination": 85.7} {
		if sc, _ := got[code]["score"].(float64); math.Abs(sc-want) > 0.1 {
			t.Errorf("TestRule_ت60_%s: %v", code, got[code])
		}
	}
	e.Must(O, 200, "PUT", "/api/v1/evaluation/members/"+clerk, map[string]any{"group": "stores"})

	// مراجعة 12-04 (ثانية): حضوره ~40٪ ← العامل 0.5؛ اعتراض مقبول على «الحضور» يشيل البند والعامل سوة
	factor := func() float64 {
		for _, x := range e.Must(O, 200, "GET", "/api/v1/evaluation/results?month="+M, nil)["list"].([]any) {
			if x := x.(map[string]any); x["accountId"] == clerk {
				return x["attendanceFactor"].(float64)
			}
		}
		return -1
	}
	if f := factor(); f >= 1 {
		t.Fatalf("قبل الاعتراض العامل أقل من 1: %v", f)
	}
	if _, err := e.DB.Exec(`INSERT INTO eval_months (month, deadline) VALUES ($1, now() + interval '3 days') ON CONFLICT DO NOTHING`, m); err != nil {
		t.Fatal(err)
	}
	if _, err := e.DB.Exec(`INSERT INTO eval_objections (month, account_id, item, reason, status, decided_by, decided_at) VALUES ($1, $2, 'attendance', 'كنت بمهمة رسمية', 'accepted', $3, now())`, m, clerk, me); err != nil {
		t.Fatal(err)
	}
	if f := factor(); f != 1 {
		t.Errorf("TestRule_ت24_AcceptedAttendanceObjectionDropsFactor: %v", f)
	}
	// والزملاء ما ينضرب بالحضور (الفني: مشكلة وحدة ← 75 بلا ضرب)
	if _, err := e.DB.Exec(`INSERT INTO eval_objections (month, account_id, item, reason, status, decided_by, decided_at) VALUES ($1, $2, 'attendance', 'الشبكة عطلانة', 'accepted', $3, now())`, m, tech, me); err != nil {
		t.Fatal(err)
	}
	for _, x := range e.Must(O, 200, "GET", "/api/v1/evaluation/results?month="+M, nil)["list"].([]any) {
		if x := x.(map[string]any); x["accountId"] == tech {
			for _, it := range x["items"].([]any) {
				if it := it.(map[string]any); it["code"] == "colleagues" && it["score"] != 75.0 {
					t.Errorf("TestRule_ت24_ObjectionUnscalesColleagues: %v", it)
				}
			}
		}
	}

	// قاعدة ثابتة «مدير النظام ما ينقيّم»: المالك يأشّره من «بنود التقييم» — يطلع من الحساب ويرجع بإرجاعه
	has := func() bool {
		for _, x := range e.Must(O, 200, "GET", "/api/v1/evaluation/results?month="+M, nil)["list"].([]any) {
			if x.(map[string]any)["accountId"] == clerk {
				return true
			}
		}
		return false
	}
	e.Expect(bossTok, 404, "PUT", "/api/v1/evaluation/members/"+clerk, map[string]any{"group": "exempt"}, "الإعفاء للمالك بس")
	e.Must(O, 200, "PUT", "/api/v1/evaluation/members/"+clerk, map[string]any{"group": "exempt"})
	if has() {
		t.Error("TestRule_0_SystemAdminNotScored")
	}
	for _, x := range e.Must(bossTok, 200, "GET", "/api/v1/me/evaluation/people", nil)["list"].([]any) {
		if x.(map[string]any)["id"] == clerk {
			t.Error("TestRule_0_SystemAdminNotInPeople (ما ينقيّم ولا ينختار للتقييم)")
		}
	}
	for _, x := range e.Must(O, 200, "GET", "/api/v1/evaluation/members", nil)["list"].([]any) {
		if x := x.(map[string]any); x["accountId"] == clerk && x["groupAr"] != "ما ينقيّم (مدير النظام)" {
			t.Errorf("المعفى يبقى بالقائمة حتى يرجع: %v", x)
		}
	}
	e.Must(O, 200, "PUT", "/api/v1/evaluation/members/"+clerk, map[string]any{"group": "stores"})
	if !has() {
		t.Error("الإرجاع يرجّعه للحساب")
	}
}
