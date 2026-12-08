package payroll_test

import (
	"math"
	"testing"
	"time"

	"alamani/internal/apps/payroll"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

func TestPayrollPhaseB(t *testing.T) {
	y, mo, _ := time.Now().In(clock.Baghdad).Date()
	t0 := time.Date(y, mo, 1, 0, 0, 0, 0, time.UTC)
	m, prev := t0.AddDate(0, -1, 0), t0.AddDate(0, -2, 0) // الشهر اللي فات، واللي قبله (مصاريفه بالهدف)
	M := m.Format("2006-01")
	bg := func(d time.Time, day, hour int) time.Time {
		return time.Date(d.Year(), d.Month(), day, hour, 0, 0, 0, clock.Baghdad)
	}
	now := bg(t0, 10, 12)
	var svc *payroll.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		svc = payroll.New(e.DB, nil)
		svc.Now = func() time.Time { return now }
		payroll.Mount(rt, svc)
	})
	O, me := e.Owner, e.OwnerActor().ID
	u := e.Unit("field")
	tp := e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": u["field"], "kindCode": "technician", "code": "tech", "nameAr": "فني", "authorityRank": 10, "allowsMultiple": true})["id"].(string)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	lead, _ := e.Staff("lead", "ليدر")
	tech1, tech1Tok := e.Staff("tech1", "فني ١")
	tech2, _ := e.Staff("tech2", "فني ٢")
	adm, admTok := e.Staff("adm", "إداري")
	badm, _ := e.Staff("badm", "إداري حجوزات")
	eadm, _ := e.Staff("eadm", "إداري المسائي")
	acc, accTok := e.Staff("acc", "محاسب")
	for id, amount := range map[string]int{lead: 600000, tech1: 600000, tech2: 600000, adm: 300000, badm: 200000, eadm: 150000} {
		e.Must(O, 201, "POST", "/api/v1/payroll/salaries/"+id, map[string]any{"amount": amount, "from": M, "reason": "تعيين"})
	}
	profile := func(id, kind, shift string, daily int, want int, why string) {
		t.Helper()
		e.Expect(O, want, "PUT", "/api/v1/payroll/profiles/"+id, map[string]any{"kind": kind, "shift": shift, "hoursPerDay": 8, "daysPerMonth": 26, "dailyTarget": daily}, why)
	}
	profile(lead, "earner", "morning", 0, 200, "ليدر")
	profile(tech1, "earner", "morning", 0, 200, "فني")
	profile(adm, "admin", "", 0, 200, "إداري")
	profile(badm, "booking_admin", "morning", 0, 200, "إداري حجوزات")
	profile(eadm, "booking_admin", "evening", 0, 200, "إداري حجوزات لشفت ماكو بيه أحد يدخّل")
	profile(adm, "boss", "", 0, 400, "نوع غلط")
	e.Must(O, 200, "PUT", "/api/v1/payroll/margin", map[string]any{"marginPct": 10})
	e.Must(O, 201, "POST", "/api/v1/payroll/fixed-costs", map[string]any{"nameAr": "إيجار", "amount": 210000, "from": M, "reason": "عقد الإيجار"})

	// ── المصادر: حجوزات معتمدة ودفعة آجل، وسندات ──
	tx, _ := e.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	var cust, kind string
	if _, err := tx.Exec(`INSERT INTO org_position_assignments (account_id, position_id, start_date, single_holder) VALUES ($1, $2, $3, false)`, tech2, tp, m); err != nil {
		t.Fatal(err) // الفني من أول الشهر (الهيكل ما يقبل تاريخ قبل تفعيله)
	}
	if err := tx.QueryRow(`INSERT INTO customers (kind, name, phone) VALUES ('person', 'علي حسن كاظم جواد', '07701234567') RETURNING id`).Scan(&cust); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(`INSERT INTO settings_items (kind, code, name_ar) VALUES ('booking_kinds', 'pay_test', 'تجربة') RETURNING id`).Scan(&kind); err != nil {
		t.Fatal(err)
	}
	booking := func(received int, approved time.Time, crew map[string]string) string {
		var b string
		if err := tx.QueryRow(`INSERT INTO bookings (customer_id, kind_id, status, appointment, shift, start_min, duration_minutes, done_at) VALUES ($1, $2, 'done', current_date, 'morning', 600, 60, now()) RETURNING id`, cust, kind).Scan(&b); err != nil {
			t.Fatal(err)
		}
		if received > 0 {
			if _, err := tx.Exec(`INSERT INTO booking_audits (booking_id, verdict, kind, expected, received, status, invoice_no, audited_by, approved_by, approved_at) VALUES ($1, 'match', 'normal', $2, $2, 'approved', $3, $4, $4, $5)`,
				b, received, "INV-"+b[:8], me, approved); err != nil {
				t.Fatal(err)
			}
		}
		for who, role := range crew {
			if _, err := tx.Exec(`INSERT INTO booking_crew (booking_id, account_id, role, assigned_by) VALUES ($1, $2, $3, $4)`, b, who, role, me); err != nil {
				t.Fatal(err)
			}
		}
		return b
	}
	booking(1000000, bg(m, 5, 12), map[string]string{lead: "leader", tech1: "helper"}) // ليدر 50٪ · الفني 50٪
	booking(600000, bg(m, 6, 12), map[string]string{tech1: "helper", tech2: "helper"}) // بلا ليدر: 30٪ يتقاسموها
	booking(900000, bg(prev, 20, 12), map[string]string{lead: "leader"})               // الشهر اللي قبله — ما ينحسب
	// مراجعة الهجوم C38: معتمد هالشهر بس الحجز انعاد فتحه (جولة جديدة) — ما ينحسب لحد ما ينعاد تدقيقه
	reopened := booking(700000, bg(m, 7, 12), map[string]string{lead: "leader", tech1: "helper"})
	if _, err := tx.Exec(`UPDATE bookings SET status = 'in_progress', round = 2, done_at = NULL WHERE id = $1`, reopened); err != nil {
		t.Fatal(err)
	}
	b3 := booking(0, time.Time{}, map[string]string{lead: "leader", tech1: "helper", tech2: "helper"})
	tx.Exec(`INSERT INTO booking_crew (booking_id, account_id, role, assigned_by, removed_at, removed_by, remove_reason) VALUES ($1, $2, 'helper', $3, now(), $3, 'انشال')`, b3, adm, me)
	var credit string
	tx.QueryRow(`INSERT INTO credits (booking_id, customer_id, amount, opened_by) VALUES ($1, $2, 500000, $3) RETURNING id`, b3, cust, me).Scan(&credit)
	tx.Exec(`INSERT INTO credit_payments (credit_id, amount, paid_on, by_id) VALUES ($1, 200000, $2, $3)`, credit, m.AddDate(0, 0, 9), me)
	tx.Exec(`INSERT INTO credit_payments (credit_id, amount, paid_on, by_id, status, reason) VALUES ($1, 999000, $2, $3, 'cancelled', 'غلط')`, credit, m.AddDate(0, 0, 9), me)
	voucher := func(code string, amount int, at time.Time, project bool) {
		target, pid, ext := "external", any(nil), any("مكتب")
		if project {
			target, pid, ext = "project", cust, nil // أي رقم — المفاتيح الخارجية مطفية
		}
		if _, err := tx.Exec(`INSERT INTO vouchers (code, target, project_id, external_name, amount, recipient, paid_at, status, created_by, issued_at) VALUES ($1, $2, $3, $4, $5, 'مستلم', $6, 'issued', $7, $6)`,
			code, target, pid, ext, amount, at, me); err != nil {
			t.Fatal(err)
		}
	}
	voucher("PV-1", 90000, bg(prev, 15, 12), false) // ٧.١٤ مصاريف الشهر اللي فات
	voucher("PV-2", 70000, bg(prev, 16, 12), true)  // سند مشروع — ما يدخل بالهدف
	voucher("PV-3", 50000, bg(m, 16, 12), true)     // بصافي ربح الشهر
	tx.Commit()

	// ── ٧.١ للمالك بس، والمحاسب المجموع ──
	e.Expect(tech1Tok, 404, "GET", "/api/v1/payroll/targets?month="+M, nil, "TestRule_7_1_OwnerOnly (الأهداف)")
	e.Expect(tech1Tok, 404, "GET", "/api/v1/payroll/totals?month="+M, nil, "المجموع بصلاحية")
	role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "totals", "nameAr": "مجموع الرواتب", "actions": []string{"payroll.totals"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": acc, "roleId": role, "scope": "global", "startDate": apptest.Day(0), "reason": "محاسب"})

	// ── ٧.١٠ الأهداف ──
	tg := e.Must(O, 200, "GET", "/api/v1/payroll/targets?month="+M, nil)
	rows := map[string]map[string]any{}
	for _, x := range tg["earners"].([]any) {
		rows[x.(map[string]any)["accountId"].(string)] = x.(map[string]any)
	}
	check := func(x map[string]any, k string, want float64, rule string) {
		t.Helper()
		if x == nil || x[k].(float64) != want {
			t.Errorf("%s: %s = %v (المتوقع %v)", rule, k, x[k], want)
		}
	}
	if len(rows) != 3 || rows[tech2] == nil || rows[tech2]["suggested"] != true {
		t.Fatalf("TestRule_7_13_SuggestedFromPosition (الفني بلا تصنيف يدخّل): %v", tg["earners"])
	}
	check(tg, "finance", 90000, "TestRule_7_14_FinanceCostsPrevMonth (بلا سندات المشاريع)")
	check(tg, "pool", 750000, "TestRule_7_10_Pool (مصاريف + ثابتة + الإداري + إداري شفت فاضي)")
	check(rows[lead], "overhead", 250000, "TestRule_7_10_Overhead")
	check(rows[lead], "shiftShare", 100000, "TestRule_7_10_ShiftShare")
	check(rows[lead], "target", 1045000, "TestRule_7_10_Target")
	check(rows[tech2], "target", 935000, "TestRule_7_10_Target (بلا شفت)")
	check(rows[lead], "daily", math.Round(1045000.0/26), "TestRule_7_10_Daily")

	// ── ٧.١١ اللي دخّله ──
	check(rows[lead], "brought", 600000, "TestRule_7_11_LeaderPct (500,000 + 100,000 من الآجل)")
	check(rows[tech1], "brought", 640000, "TestRule_7_11_TechShare")
	check(rows[tech2], "brought", 140000, "TestRule_7_11_NoLeaderPct (90,000 + 50,000)")
	check(rows[tech1], "jobs", 3, "الحجوزات")
	e.Expect(O, 400, "PUT", "/api/v1/payroll/split", map[string]any{"leaderPct": 70, "techPct": 40, "noLeaderPct": 30}, "الليدر + الفنيين فوگ 100")
	e.Must(O, 200, "PUT", "/api/v1/payroll/split", map[string]any{"leaderPct": 60, "techPct": 40, "noLeaderPct": 30})
	for _, x := range e.Must(O, 200, "GET", "/api/v1/payroll/targets?month="+M, nil)["earners"].([]any) {
		if x := x.(map[string]any); x["accountId"] == lead {
			check(x, "brought", 720000, "TestRule_7_11_SplitEditable")
		}
	}
	e.Must(O, 200, "PUT", "/api/v1/payroll/split", map[string]any{"leaderPct": 50, "techPct": 50, "noLeaderPct": 30})

	// ── ٧.١٥ «هدفي والفريق» بلا أسماء ──
	my := e.Must(tech1Tok, 200, "GET", "/api/v1/me/target?month="+M, nil)
	mine := my["mine"].(map[string]any)
	if my["rank"].(float64) != 1 || my["of"].(float64) != 3 || len(my["pcts"].([]any)) != 3 || mine["salary"] != nil || mine["overhead"] != nil || mine["shiftShare"] != nil || mine["target"] == nil { // TestFix_L1: المخفي null مو صفر
		t.Errorf("TestRule_7_15_TeamNoNames: %v", my)
	}
	if v := e.Must(admTok, 200, "GET", "/api/v1/me/target?month="+M, nil); v["earner"] != false || v["mine"] != nil {
		t.Errorf("الإداري ما إله هدف: %v", v)
	}

	// اليدوي يغلب، والإجازات والتوقف تنقص أيام الشغل
	profile(tech1, "earner", "morning", 40000, 200, "هدف يومي يدوي")
	e.Must(O, 201, "POST", "/api/v1/payroll/downtime", map[string]any{"from": m.Format("2006-01-02"), "to": m.AddDate(0, 0, 9).Format("2006-01-02"), "reason": "توقف الشغل"})
	st := e.Must(O, 201, "POST", "/api/v1/payroll/downtime", map[string]any{"from": m.AddDate(0, 0, 19).Format("2006-01-02"), "to": m.AddDate(0, 0, 24).Format("2006-01-02"), "reason": "انسجلت غلط"})["id"].(string)
	e.Must(O, 200, "POST", "/api/v1/payroll/downtime/"+st+"/stop", map[string]any{"reason": "ما صار توقف"})
	e.Expect(O, 400, "POST", "/api/v1/payroll/downtime", map[string]any{"from": M + "-10", "to": M + "-01", "reason": "غلط"}, "فترة مقلوبة")
	tg = e.Must(O, 200, "GET", "/api/v1/payroll/targets?month="+M, nil)
	wd := math.Round((26-10*26/float64(t0.AddDate(0, 0, -1).Day()))*10) / 10
	for _, x := range tg["earners"].([]any) {
		x := x.(map[string]any)
		check(x, "workDays", wd, "TestRule_7_10_Downtime (الموقوفة ما تنحسب)")
		if x["accountId"] == tech1 {
			check(x, "target", math.Round(40000*wd), "TestRule_7_10_ManualDaily")
		}
	}
	if _, err := e.DB.Exec(`DELETE FROM payroll_downtime`); err == nil {
		t.Error("التوقف ما ينحذف")
	}

	// ── ٧.١٢ صافي الربح ──
	pr := e.Must(O, 200, "GET", "/api/v1/payroll/profit?month="+M, nil)
	check(pr, "revenue", 1800000, "TestRule_7_12_Revenue (نفس دالة الأموال)")
	check(pr, "salaries", 2450000, "TestRule_7_12_Salaries (تقدير)")
	check(pr, "projectVouchers", 50000, "سندات المشاريع")
	check(pr, "fixed", 210000, "الثابتة")
	check(pr, "net", 1800000-2450000-50000-210000, "TestRule_7_12_Net")
	if pr["salaryStatus"] != "estimate" {
		t.Errorf("بلا كشف = تقدير: %v", pr["salaryStatus"])
	}

	// ── ٧.١ مجموع الرواتب للمحاسب ──
	// قبول النظام (finance ٧.١٥): قبل سحب الكشف المحاسب يشوف نفس «تقدير» المالك بصافي الربح — مو «ماكو»
	est := e.Must(accTok, 200, "GET", "/api/v1/payroll/totals?month="+M, nil)
	if est["status"] != "estimate" || len(est) != 5 {
		t.Errorf("TestAccept_Finance_TotalsEstimate: %v", est)
	}
	check(est, "gross", 2450000, "TestAccept_Finance_TotalsEstimate (نفس رقم صافي الربح)")
	check(est, "people", 6, "TestAccept_Finance_TotalsEstimate (العدد)")
	// TestFix_L1: شهر ما بيه رواتب ولا كشف = null مو صفر
	if v := e.Must(accTok, 200, "GET", "/api/v1/payroll/totals?month=2001-01", nil); v["status"] != "none" || v["people"] != nil || v["gross"] != nil || v["net"] != nil {
		t.Errorf("TestFix_L1 شهر فاضي: %v", v)
	}
	e.Must(O, 200, "POST", "/api/v1/payroll/runs/"+M+"/draft", nil)
	e.Must(O, 200, "POST", "/api/v1/payroll/runs/"+M+"/lock", nil)
	tot := e.Must(accTok, 200, "GET", "/api/v1/payroll/totals?month="+M, nil)
	check(tot, "gross", 2450000, "TestRule_7_1_TotalsNoNames")
	check(tot, "people", 6, "العدد")
	if len(tot) != 5 {
		t.Errorf("المجموع بس — بلا أسماء: %v", tot)
	}
	if e.Must(O, 200, "GET", "/api/v1/payroll/profit?month="+M, nil)["salaryStatus"] != "locked" {
		t.Error("بعد القفل من الكشف")
	}
	_ = acc
}
