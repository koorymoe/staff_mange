package payroll_test

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"alamani/internal/apps/notifications"
	"alamani/internal/apps/payroll"
	"alamani/internal/apps/remotehours"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

func TestPayroll(t *testing.T) {
	y, mo, _ := time.Now().In(clock.Baghdad).Date()
	t0 := time.Date(y, mo, 1, 0, 0, 0, 0, time.UTC)
	m1, m2, m3 := t0.AddDate(0, -2, 0), t0.AddDate(0, -1, 0), t0
	at := func(m time.Time, day, hour int) time.Time {
		return time.Date(m.Year(), m.Month(), day, hour, 0, 0, 0, clock.Baghdad)
	}
	M1, M2 := m1.Format("2006-01"), m2.Format("2006-01")
	now := at(m1, 6, 10)
	var svc *payroll.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		rs := remotehours.New(e.DB)
		rs.Now = func() time.Time { return now }
		svc = payroll.New(e.DB, rs)
		svc.Now = func() time.Time { return now }
		notifications.Mount(rt, notifications.NewService(e.DB))
		payroll.Mount(rt, svc)
	})
	O, ctx := e.Owner, context.Background()
	u := e.Unit("ops")
	ali, aliTok := e.Staff("ali", "علي")
	sara, saraTok := e.Staff("sara", "سارة")
	emp, empTok := e.Staff("emp", "موظف بلا راتب")

	// ── ٧.١ للمالك بس ──
	e.Expect(aliTok, 404, "GET", "/api/v1/payroll/salaries", nil, "TestRule_7_1_OwnerOnly")
	e.Expect(aliTok, 404, "GET", "/api/v1/payroll/runs", nil, "TestRule_7_1_OwnerOnly (الكشوف)")
	e.Expect(O, 400, "POST", "/api/v1/authz/roles", map[string]any{"code": "pay", "nameAr": "رواتب", "actions": []string{"payroll.manage"}}, "TestRule_7_1_OwnerOnly (ما ينعطى بدور)")
	if v := e.Must(empTok, 200, "GET", "/api/v1/me/salary", nil); v["salary"] != nil || len(v["slips"].([]any)) != 0 {
		t.Errorf("TestFix_NoFakeSalary بلا راتب = null مو 0: %v", v)
	}

	bare := payroll.New(e.DB, nil) // بلا ساعات بيت: شرط «الشهر خلص» لحاله
	bare.Now = func() time.Time { return now }
	if err := bare.Draft(ctx, e.OwnerActor(), M1); err == nil {
		t.Error("TestRule_7_3_DraftAfterMonth (بلا ساعات البيت)")
	}

	// ── ٧.٢ الراتب الثابت من شهر ──
	salary := func(acc string, amount int, from string, want int, why string) {
		t.Helper()
		e.Expect(O, want, "POST", "/api/v1/payroll/salaries/"+acc, map[string]any{"amount": amount, "from": from, "reason": "تعيين"}, why)
	}
	salary(ali, 900000, M1, 201, "راتب علي")
	salary(sara, 600000, M1, 201, "راتب سارة")
	salary(e.OwnerActor().ID, 1, M1, 404, "المالك ما إله راتب بالكشف")
	salary(ali, 950000, M1, 400, "راتب ثاني لنفس الشهر")
	if v := e.Must(aliTok, 200, "GET", "/api/v1/me/salary", nil); v["salary"].(float64) != 900000 {
		t.Errorf("TestRule_7_1_SeesOwnSalary: %v", v["salary"])
	}
	if _, err := e.DB.Exec(`UPDATE payroll_salaries SET amount = 1`); err == nil {
		t.Error("TestRule_7_2_SalaryImmutable")
	}

	// ── ٧.٨ السلف ──
	adv := func(tok string, amount, n, want int, why string) map[string]any {
		t.Helper()
		code, out := e.Call(tok, "POST", "/api/v1/me/advances", map[string]any{"amount": amount, "installments": n, "note": "ظرف"})
		if code != want {
			t.Fatalf("%s: %d (المتوقع %d) %v", why, code, want, out)
		}
		return out
	}
	adv(aliTok, 600000, 1, 400, "TestRule_7_8_HalfSalary (القسط 600,000 > نص الراتب)")
	adv(aliTok, 600000, 13, 400, "TestRule_7_8_MaxInstallments")
	adv(empTok, 1000, 1, 400, "بلا راتب ما ياخذ سلفة")
	a1 := adv(aliTok, 600000, 4, 201, "سلفة علي")["id"].(string)
	adv(aliTok, 1000, 1, 400, "TestRule_7_8_OneOpen")
	e.Expect(aliTok, 404, "POST", "/api/v1/payroll/advances/"+a1+"/decide", map[string]any{"approve": true}, "الموظف ما يوافق")
	if n := len(e.Must(O, 200, "GET", "/api/v1/me/notifications", nil)["list"].([]any)); n == 0 {
		t.Error("طلب السلفة يوصل للمالك")
	}
	e.Expect(O, 400, "POST", "/api/v1/payroll/advances/"+a1+"/decide", map[string]any{"approve": true, "installments": 1}, "التعديل يلتزم بنص الراتب")
	e.Must(O, 200, "POST", "/api/v1/payroll/advances/"+a1+"/decide", map[string]any{"approve": true, "installments": 2})
	s2 := adv(saraTok, 100000, 1, 201, "سلفة سارة")["id"].(string)
	e.Expect(O, 400, "POST", "/api/v1/payroll/advances/"+s2+"/decide", map[string]any{"approve": false}, "الرفض بسبب")
	e.Must(O, 200, "POST", "/api/v1/payroll/advances/"+s2+"/decide", map[string]any{"approve": false, "reason": "مو هسه"})

	// ── المصادر: إجازات «بلا راتب» وساعات البيت ──
	tx, _ := e.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	leave := func(code string, from, to time.Time) {
		if _, err := tx.Exec(`INSERT INTO leave_requests (account_id, type_id, unit_id, start_date, end_date, amount, status, decided_at, created_by)
			SELECT $1, t.id, $2, $3, $4, ($4::date - $3::date + 1), 'approved', now(), $1 FROM leave_types t WHERE t.code = $5`, sara, u["ops"], from, to, code); err != nil {
			t.Fatal(err)
		}
	}
	leave("unpaid", m1.AddDate(0, 0, 9), m1.AddDate(0, 0, 11))  // 3 أيام بـM1
	leave("unpaid", m2.AddDate(0, 0, -1), m2.AddDate(0, 0, 1))  // يوم بـM1 ويومين بـM2
	leave("annual", m1.AddDate(0, 0, 14), m1.AddDate(0, 0, 15)) // اعتيادية — ما تنخصم
	tx.Exec(`INSERT INTO leave_types (code, name_ar, unit, unpaid) VALUES ('unpaid_hours', 'زمنية بلا راتب', 'hour', true)`)
	if _, err := tx.Exec(`INSERT INTO leave_requests (account_id, type_id, unit_id, start_date, end_date, from_min, to_min, amount, status, decided_at, created_by)
		SELECT $1, t.id, $2, $3, $3, 480, 720, 4, 'approved', now(), $1 FROM leave_types t WHERE t.code = 'unpaid_hours'`, sara, u["ops"], m1.AddDate(0, 0, 19)); err != nil {
		t.Fatal(err)
	}
	tx.Exec(`INSERT INTO remote_plans (account_id, required_hours, hourly_rate, valid_from, reason, created_by) VALUES ($1, 20, 10000, $2, 'خطة', $3)`, sara, m1, e.OwnerActor().ID)
	sess := func(start time.Time, hours int, voided bool) {
		var vr any
		var va any
		if voided {
			vr, va = "نسى العداد", start
		}
		if _, err := tx.Exec(`INSERT INTO remote_sessions (account_id, month, started_at, ended_at, voided_at, void_reason) VALUES ($1, $2, $3, $4, $5, $6)`,
			sara, m1, start, start.Add(time.Duration(hours)*time.Hour), va, vr); err != nil {
			t.Fatal(err)
		}
	}
	sess(at(m1, 3, 18), 15, false)
	sess(at(m1, 4, 18), 10, false)
	sess(at(m1, 5, 18), 5, true)
	tx.Commit()

	// ── الإضافات اليدوية ──
	add := func(acc, month, kind string, amount int, ref string, want int, why string) string {
		t.Helper()
		code, out := e.Call(O, "POST", "/api/v1/payroll/adjustments", map[string]any{"accountId": acc, "month": month, "kind": kind, "amount": amount, "refMonth": ref, "reason": "سبب واضح"})
		if code != want {
			t.Fatalf("%s: %d (المتوقع %d) %v", why, code, want, out)
		}
		id, _ := out["id"].(string)
		return id
	}
	add(ali, M1, "bonus", 50000, "", 201, "مكافأة")
	add(ali, M1, "bonus", -5000, "", 400, "TestRule_7_2_NoFines")
	add(ali, M2, "correction", -1000, M1, 400, "TestRule_7_3_CorrectionOnlyAfterLock (M1 بعده مو مقفول)")
	ot := add(sara, M1, "overtime", 30000, "", 201, "إضافي")
	e.Expect(O, 400, "POST", "/api/v1/payroll/adjustments/"+ot+"/void", map[string]any{}, "الإلغاء بسبب")
	e.Must(O, 200, "POST", "/api/v1/payroll/adjustments/"+ot+"/void", map[string]any{"reason": "انحسب غلط"})

	// ── ٧.٣ المسودة بعد ما يخلص الشهر وتنسكر ساعات البيت ──
	e.Expect(O, 400, "POST", "/api/v1/payroll/runs/"+M1+"/draft", nil, "TestRule_7_3_DraftAfterMonth")
	now = at(m2, 1, 0).Add(-time.Minute)
	e.Expect(O, 400, "POST", "/api/v1/payroll/runs/"+M1+"/draft", nil, "الشهر بعده ما خلص (دقيقة قبل)")
	now = at(m2, 2, 10)
	e.Must(O, 200, "POST", "/api/v1/payroll/runs/"+M1+"/draft", nil)
	slips := func(month string) map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, x := range e.Must(O, 200, "GET", "/api/v1/payroll/runs/"+month, nil)["slips"].([]any) {
			out[x.(map[string]any)["accountId"].(string)] = x.(map[string]any)
		}
		return out
	}
	sl := slips(M1)
	if len(sl) != 2 {
		t.Fatalf("الكشف: الموظفين اللي إلهم راتب أو خطة بس (مو المالك ولا اللي بلا شي): %v", sl)
	}
	check := func(x map[string]any, k string, want float64, rule string) {
		t.Helper()
		if x[k].(float64) != want {
			t.Errorf("%s: %s = %v (المتوقع %v)", rule, k, x[k], want)
		}
	}
	check(sl[sara], "unpaidDays", 4.5, "TestRule_7_3_UnpaidLeaveDays (4 أيام + 4 ساعات ÷ 8)")
	check(sl[sara], "unpaid", 90000, "TestRule_7_7_UnpaidDiv30")
	check(sl[sara], "remoteHours", 20, "TestRule_7_6_RemoteCapped")
	check(sl[sara], "remote", 200000, "TestRule_7_6_RemotePaid")
	check(sl[sara], "additions", 0, "الإضافة الملغية ما تنحسب")
	check(sl[sara], "net", 710000, "صافي سارة")
	check(sl[ali], "additions", 50000, "الإضافة")
	check(sl[ali], "advance", 300000, "TestRule_7_4_Installment")
	check(sl[ali], "net", 650000, "صافي علي")
	if n := len(e.Must(aliTok, 200, "GET", "/api/v1/me/salary", nil)["slips"].([]any)); n != 0 {
		t.Error("TestRule_7_3_DraftHidden: المسودة ما يشوفها الموظف")
	}

	// تغيّر مصدر بعد الحساب ← الاعتماد يرفض لحد ما تنعاد
	add(ali, M1, "bonus", 10000, "", 201, "مكافأة متأخرة")
	e.Expect(O, 400, "POST", "/api/v1/payroll/runs/"+M1+"/lock", nil, "TestRule_7_3_LockStale")
	e.Must(O, 200, "POST", "/api/v1/payroll/runs/"+M1+"/draft", nil)
	// مراجعة 12-04: كشف أقدم بعده مسودة ← ما ينقفل اللي بعده (قسط السلفة ينحسب من المقفول)
	m0 := m1.AddDate(0, -1, 0)
	if _, err := e.DB.Exec(`INSERT INTO payroll_runs (month) VALUES ($1)`, m0); err != nil {
		t.Fatal(err)
	}
	e.Expect(O, 400, "POST", "/api/v1/payroll/runs/"+M1+"/lock", nil, "TestRule_7_3_LockInOrder")
	if _, err := e.DB.Exec(`UPDATE payroll_runs SET status = 'locked', locked_at = now(), locked_by = (SELECT id FROM accounts WHERE is_owner LIMIT 1) WHERE month = $1`, m0); err != nil {
		t.Fatal(err)
	}
	e.Must(O, 200, "POST", "/api/v1/payroll/runs/"+M1+"/lock", nil)
	my := e.Must(aliTok, 200, "GET", "/api/v1/me/salary", nil)
	if s := my["slips"].([]any); len(s) != 1 || s[0].(map[string]any)["slip"].(map[string]any)["net"].(float64) != 660000 {
		t.Errorf("TestRule_7_1_SeesOwnSlip: %v", s)
	}

	// ── المقفول ما يتغير ──
	e.Expect(O, 400, "POST", "/api/v1/payroll/runs/"+M1+"/draft", nil, "TestRule_7_3_Locked (إعادة حساب)")
	add(ali, M1, "bonus", 1000, "", 400, "TestRule_7_3_Locked (إضافة لشهر مقفول)")
	salary(ali, 1000000, M1, 400, "TestRule_7_3_Locked (راتب لشهر مقفول)")
	salary(emp, 500000, M1, 400, "TestRule_7_3_Locked (أول راتب بشهر مقفول)")
	for _, q := range []string{`UPDATE payroll_slips SET net = net + 1`, `DELETE FROM payroll_slips`, `UPDATE payroll_runs SET status = 'draft'`, `DELETE FROM payroll_runs`} {
		if _, err := e.DB.Exec(q); err == nil {
			t.Errorf("TestRule_7_3_LockedGuard: %s", q)
		}
	}
	add(ali, M2, "correction", -20000, M1, 201, "TestRule_7_3_CorrectionNextMonth")

	// ── الإكسل ──
	req := httptest.NewRequest("GET", "/api/v1/payroll/runs/"+M1+"/export", nil)
	req.Header.Set("Authorization", "Bearer "+O)
	w := httptest.NewRecorder()
	e.Srv.ServeHTTP(w, req)
	if w.Code != 200 || !strings.HasPrefix(w.Body.String(), "PK") {
		t.Errorf("الإكسل: %d", w.Code)
	}

	// ── ٧.٣ الفاحص يسحب مسودة الشهر اللي فات ──
	now = at(m3, 1, 0).Add(-time.Minute)
	if made, err := svc.Sweep(ctx); err != nil || made {
		t.Errorf("قبل نهاية الشهر ما ينسحب: %v %v", made, err)
	}
	now = at(m3, 1, 9)
	if made, err := svc.Sweep(ctx); err != nil || !made {
		t.Fatalf("TestRule_7_3_AutoDraft: %v %v", made, err)
	}
	if made, _ := svc.Sweep(ctx); made {
		t.Error("مرة وحدة بس")
	}
	sl = slips(M2)
	check(sl[ali], "net", 580000, "التصحيح والقسط الثاني")
	check(sl[sara], "unpaidDays", 2, "الإجازة اللي تعبر الشهر")
	check(sl[sara], "remote", 0, "ماكو ساعات بـM2")
	// مراجعة 12-04 (٧.٣): إجازة بلا راتب بـM1 (مقفول) انوافقت بعد القفل ← تنخصم بكشف شهر الموافقة (هسه = m3)
	if _, err := e.DB.Exec(`INSERT INTO leave_requests (account_id, type_id, unit_id, start_date, end_date, amount, status, decided_at, created_by)
		SELECT $1, t.id, $2, $3, $3, 1, 'approved', now(), $1 FROM leave_types t WHERE t.code = 'unpaid'`, sara, u["ops"], m1.AddDate(0, 0, 24)); err != nil {
		t.Fatal(err)
	}
	est := e.Must(O, 200, "GET", "/api/v1/payroll/runs/"+m3.Format("2006-01"), nil)
	for _, x := range est["slips"].([]any) {
		if x := x.(map[string]any); x["accountId"] == sara && x["unpaidDays"].(float64) != 1 {
			t.Errorf("TestRule_7_3_LateUnpaidCarried: %v", x["unpaidDays"])
		}
	}
	if est["estimate"] != true {
		t.Error("الشهر بلا كشف = تقدير")
	}
	for _, x := range est["slips"].([]any) {
		if x := x.(map[string]any); x["accountId"] == ali && x["advance"].(float64) != 300000 {
			t.Errorf("TestRule_7_4_PaidFromLockedOnly (كشف M2 بعده مسودة): %v", x["advance"])
		}
	}
	e.Must(O, 200, "POST", "/api/v1/payroll/runs/"+M2+"/lock", nil)
	var st string
	e.DB.QueryRow(`SELECT status FROM payroll_advances WHERE id = $1`, a1).Scan(&st)
	if st != "settled" {
		t.Errorf("TestRule_7_4_AdvanceSettles: %s", st)
	}
	adv(aliTok, 100000, 1, 201, "بعد ما تسددت يطلب ثانية")
}
