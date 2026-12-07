package payroll_test

import (
	"testing"
	"time"

	"alamani/internal/apps/payroll"
	"alamani/internal/apptest"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
)

// lockingRun يقلّد اعتماد شغال: يمسك كشف الشهر FOR UPDATE، وبعد ما يخلص الطلب الثاني (أو ينتظر) يقفله.
// المتوقع: الطلب الثاني يستنى ويرفض «مقفول» — مو يعبر قبل القفل.
func lockingRun(t *testing.T, e *apptest.Env, month time.Time, call func() int) (code int) {
	t.Helper()
	var owner string
	e.DB.QueryRow(`SELECT id FROM accounts WHERE is_owner`).Scan(&owner)
	tx, err := e.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`SELECT id FROM payroll_runs WHERE month = $1 FOR UPDATE`, month); err != nil {
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() { done <- call() }()
	select {
	case code = <-done: // عبر وهو الاعتماد بالنص = الخلل
	case <-time.After(700 * time.Millisecond):
	}
	if _, err := tx.Exec(`UPDATE payroll_runs SET status = 'locked', locked_by = $2, locked_at = now() WHERE month = $1`, month, owner); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if code == 0 {
		code = <-done
	}
	return code
}

// مراجعة الهجوم C51: إلغاء إضافة أو راتب جديد بنفس لحظة الاعتماد ما يعبر — يستنى ويرفض «مقفول».
func TestFix_C51_LockRace(t *testing.T) {
	y, mo, _ := time.Now().In(clock.Baghdad).Date()
	m := time.Date(y, mo, 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 0)
	M := m.Format("2006-01")
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		svc := payroll.New(e.DB, nil)
		svc.Now = func() time.Time { return time.Date(y, mo, 2, 10, 0, 0, 0, clock.Baghdad) }
		payroll.Mount(rt, svc)
	})
	O := e.Owner
	ali, _ := e.Staff("ali", "علي")
	sara, _ := e.Staff("sara", "سارة")
	e.Must(O, 201, "POST", "/api/v1/payroll/salaries/"+ali, map[string]any{"amount": 1000000, "from": M, "reason": "تعيين"})
	adj := e.Must(O, 201, "POST", "/api/v1/payroll/adjustments", map[string]any{"accountId": ali, "month": M, "kind": "bonus", "amount": 50000, "reason": "مكافأة الشهر"})["id"].(string)
	e.Must(O, 200, "POST", "/api/v1/payroll/runs/"+M+"/draft", nil)

	code := lockingRun(t, e, m, func() int {
		c, _ := e.Call(O, "POST", "/api/v1/payroll/adjustments/"+adj+"/void", map[string]any{"reason": "إلغاء المكافأة"})
		return c
	})
	var voided bool
	e.DB.QueryRow(`SELECT voided_at IS NOT NULL FROM payroll_adjustments WHERE id = $1`, adj).Scan(&voided)
	if code != 400 || voided {
		t.Errorf("TestFix_C51_VoidDuringLock: %d، انلغت=%v (الكشف المقفول بيه المكافأة)", code, voided)
	}

	// نفس الشي للراتب: راتب من شهر ينقفل هسه
	m2 := m.AddDate(0, 1, 0)
	e.DB.Exec(`INSERT INTO payroll_runs (month) VALUES ($1)`, m2)
	code = lockingRun(t, e, m2, func() int {
		c, _ := e.Call(O, "POST", "/api/v1/payroll/salaries/"+sara, map[string]any{"amount": 700000, "from": m2.Format("2006-01"), "reason": "تعيين"})
		return c
	})
	var n int
	e.DB.QueryRow(`SELECT count(*) FROM payroll_salaries WHERE account_id = $1`, sara).Scan(&n)
	if code != 400 || n != 0 {
		t.Errorf("TestFix_C51_SalaryDuringLock: %d، رواتب=%d", code, n)
	}
}

// مراجعة الهجوم C52: الإضافة بلا سقف چانت تفيض (صافي بالسالب و500) — 400، والقاعدة ترفض هم.
func TestFix_C52_AdjustmentCap(t *testing.T) {
	y, mo, _ := time.Now().In(clock.Baghdad).Date()
	M := time.Date(y, mo, 1, 0, 0, 0, 0, time.UTC).Format("2006-01")
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) { payroll.Mount(rt, payroll.New(e.DB, nil)) })
	O := e.Owner
	ali, _ := e.Staff("ali", "علي")
	e.Expect(O, 400, "POST", "/api/v1/payroll/adjustments", map[string]any{"accountId": ali, "month": M, "kind": "bonus", "amount": int64(9223372036854775000), "reason": "مكافأة تجربة"}, "TestFix_C52_Huge")
	e.Expect(O, 400, "POST", "/api/v1/payroll/adjustments", map[string]any{"accountId": ali, "month": M, "kind": "bonus", "amount": 1_000_000_001, "reason": "مكافأة تجربة"}, "TestFix_C52_OverCap")
	e.Must(O, 201, "POST", "/api/v1/payroll/adjustments", map[string]any{"accountId": ali, "month": M, "kind": "bonus", "amount": 1_000_000_000, "reason": "مكافأة كبيرة"})
	if _, err := e.DB.Exec(`INSERT INTO payroll_adjustments (account_id, month, kind, amount, reason, created_by) SELECT $1, date_trunc('month', now())::date, 'bonus', 5000000000, 'مباشر', id FROM accounts WHERE is_owner`, ali); err == nil {
		t.Error("TestFix_C52_DBCap: القاعدة قبلت 5 مليار")
	}
	e.Expect(O, 400, "POST", "/api/v1/payroll/fixed-costs", map[string]any{"nameAr": "إيجار", "amount": int64(9223372036854775000), "from": M, "reason": "تجربة"}, "TestFix_C52_FixedCostCap")
}

// waitBlocked ينتظر لحد ما طلب بالقاعدة يستنى قفل واستعلامه بيه like.
func waitBlocked(t *testing.T, e *apptest.Env, like string) {
	t.Helper()
	for i := 0; i < 200; i++ {
		var n int
		e.DB.QueryRow(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock' AND query LIKE $1`, like).Scan(&n)
		if n > 0 {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("ما وصل للانتظار: %s", like)
}

// مراجعة الهجوم C51 (جولة ٣): الراتب چان يمسك الحساب FOR UPDATE وبعدين يستنى الكشف، والاعتماد ماسك الكشف
// ويحتاج الحساب (إشعار الكشف) = deadlock و500. هسه الكل يمسك الكشوف أول وبعدين الحساب.
func TestFix_C51_SetSalaryDuringLockNoDeadlock(t *testing.T) {
	y, mo, _ := time.Now().In(clock.Baghdad).Date()
	m := time.Date(y, mo, 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 0)
	M, prev := m.Format("2006-01"), m.AddDate(0, -1, 0).Format("2006-01")
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		svc := payroll.New(e.DB, nil)
		svc.Now = func() time.Time { return time.Date(y, mo, 2, 10, 0, 0, 0, clock.Baghdad) }
		payroll.Mount(rt, svc)
	})
	O := e.Owner
	a, _ := e.Staff("alif", "أحمد")  // أول كشف بالترتيب
	b, _ := e.Staff("yasir", "ياسر") // بعده
	for _, id := range []string{a, b} {
		e.Must(O, 201, "POST", "/api/v1/payroll/salaries/"+id, map[string]any{"amount": 900000, "from": prev, "reason": "تعيين"})
	}
	e.Must(O, 200, "POST", "/api/v1/payroll/runs/"+M+"/draft", nil)

	// يوقّف الاعتماد عند إشعار أول كشف (بعد ما مسك الكشف FOR UPDATE)
	hold, err := e.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := hold.Exec(`INSERT INTO notifications (account_id, category, title, event_key) VALUES ($1, 'payroll', 'hold', $2)`, a, "payslip:"+M); err != nil {
		t.Fatal(err)
	}
	lockDone, salDone := make(chan int, 1), make(chan int, 1)
	go func() { c, _ := e.Call(O, "POST", "/api/v1/payroll/runs/"+M+"/lock", nil); lockDone <- c }()
	waitBlocked(t, e, "%INSERT INTO notifications%")
	go func() {
		c, _ := e.Call(O, "POST", "/api/v1/payroll/salaries/"+b, map[string]any{"amount": 950000, "from": M, "reason": "زيادة"})
		salDone <- c
	}()
	waitBlocked(t, e, "%FROM payroll_runs WHERE month >= $1 FOR SHARE%")
	hold.Rollback()
	lc, sc := <-lockDone, <-salDone
	var st string
	e.DB.QueryRow(`SELECT status FROM payroll_runs WHERE month = $1`, m).Scan(&st)
	if lc != 200 || sc != 400 || st != "locked" {
		t.Errorf("TestFix_C51_NoDeadlock: الاعتماد=%d الراتب=%d الكشف=%s (المتوقع 200 و400 «مقفول»)", lc, sc, st)
	}
}
