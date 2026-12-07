package legacy_test

import (
	"testing"
	"time"

	"alamani/internal/apps/files"
	"alamani/internal/apps/legacy"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// بروفة النقل ١ (12-07) — الجولة الثانية: الملفات اللي چانت أرشيف بس وصارت حية
// (21–23 العُدد، 34–35 أسعار وتجديدات الـGPS، 38–39 العروض، 48–49 المشاريع، 52 الدوّار، 55–56 الإجازات، علاوة المنصب).
func rehearsal2Pkg(ceiling string) pkgB {
	now := time.Now().In(time.FixedZone("BGW", 3*3600))
	day := func(off int) string { return now.AddDate(0, 0, off).Format("2006-01-02") }
	ts := func(off int) string { return day(off) + "T09:00:00+03:00" }
	year := now.Format("2006")
	base := basePkg().csvs
	return pkgB{
		csvs: map[string][][]string{
			"01_org_divisions.csv": base["01_org_divisions.csv"][:2],
			"02_org_units.csv":     base["02_org_units.csv"],
			"03_employees.csv": {{"old_id", "name", "username", "status", "monthly_leaves"},
				{"e1", "علي حسين كاظم", "ali", "ACTIVE", "2"}, {"e2", "كرار سالم جبار", "karrar", "ACTIVE", "1"}},
			"04_org_assignments.csv": {base["04_org_assignments.csv"][0], base["04_org_assignments.csv"][1]},
			"05_employee_salaries.csv": {{"old_id", "employee_old_id", "salary", "cost_salary", "position_allowance"},
				{"e1", "e1", "750000", "750000", "250000"}},
			"15_customers.csv": {{"old_id", "customer_code", "kind", "name", "contact_name", "phone", "vip"},
				{"c1", "101", "", "محمد علي حسن جاسم", "", "07711111111", "false"}},
			"16_gps_customers.csv": {{"old_id", "full_name", "phone"}, {"g1", "حسن جاسم محمد علي", "07744444444"}},
			"33_gps_devices.csv": {{"old_id", "scope", "customer_old_id", "sold_by_old_id", "purchase_type", "subscription_type", "status", "gps_number", "subscription_start", "subscription_end", "subscription_status"},
				{"GPS-00011", "live", "g1", "e1", "DEVICE_ONLY", "SIX_MONTHS", "DELIVERED", "TK-11", "2026-06-01T00:00:00+03:00", "2099-06-01T00:00:00+03:00", "ACTIVE"}},
			"34_gps_prices.csv": {{"old_id", "scope", "subscription_type", "price", "created_at"},
				{"gp1", "live", "SIX_MONTHS", "60000", ts(-90)}, {"gp2", "live", "YEARLY", "100000", ts(-90)}},
			"35_gps_renewals.csv": {{"old_id", "scope", "device_old_id", "requested_by_old_id", "subscription_type", "price", "new_end_date", "status", "created_at"},
				{"rn1", "live", "GPS-00011", "e1", "SIX_MONTHS", "60000", "", "PENDING", ts(-1)}},
			"21_tool_items.csv": {{"old_id", "also_old_ids", "name", "in_template", "store_total", "store_available", "barcode"},
				{"OnDemandTool:t1", "PersonalToolTemplateItem:t1", "دريل", "true", "5", "3", ""},
				{"OnDemandTool:t2", "", "سلم ألمنيوم", "false", "7", "6", ""}},
			"22_tool_personal.csv": {{"old_id", "employee_old_id", "tool_old_id", "qty", "statuses", "barcodes"},
				{"e1:دريل", "e1", "PersonalToolTemplateItem:t1", "1", "AVAILABLE", ""}},
			"23_tool_custody.csv": {{"old_id", "scope", "employee_old_id", "tool_old_id", "taken_at", "status_old"},
				{"tc1", "live", "e1", "OnDemandTool:t1", ts(-2), "APPROVED"}, {"tc2", "live", "e2", "OnDemandTool:t1", ts(-1), "APPROVED"},
				{"tc3", "live", "e2", "OnDemandTool:t2", ts(-1), "APPROVED"}},
			"38_quotations.csv": {{"old_id", "scope", "quotation_number", "customer_old_id", "customer_name", "customer_phone", "status", "grand_total", "discount_value", "net_total", "valid_until", "created_by_old_id", "created_at", "project_old_id"},
				{"q1", "live", "AM-2026-q1", "c1", "محمد علي", "", "NEW", "300000", "", "300000", day(10), "e1", ts(-3), ""},
				{"q2", "live", "AM-2026-q2", "", "محمد علي", "0771 111 1111", "SENT", "500000", "50000", "450000", day(12), "e1", ts(-2), ""}},
			"39_quotation_items.csv": {{"old_id", "scope", "quotation_old_id", "sort", "product_name", "unit", "quantity", "unit_price", "total_price"},
				{"qi1", "live", "q1", "1", "كاميرا 4 ميگا", "قطعة", "2", "150000", "300000"},
				{"qi2", "live", "q2", "1", "منظومة إنذار", "منظومة", "1", "500000", "500000"}},
			"48_projects.csv": {{"old_id", "scope", "code", "name", "customer_old_id", "stage", "responsible_old_id", "contract_value", "created_by_old_id", "created_at"},
				{"pr1", "live", "P-1", "كاميرات مدرسة النور", "c1", "2. مرحلة الكشف", "e1", "", "e1", ts(-30)},
				{"pr2", "live", "P-2", "منظومة معمل الثلج", "c1", "4. العقد", "e1", "12500000", "e1", ts(-20)},
				{"pr3", "live", "P-3", "شبكة فندق بابل", "c1", "6. البدء بالتنفيذ", "e1", "4800000", "e1", ts(-10)}},
			"49_project_payments.csv": {{"old_id", "scope", "project_old_id", "amount", "paid_at", "method", "created_by_old_id", "verified_by_old_id", "verified_at"},
				{"pp1", "live", "pr2", "5000000", day(-15), "نقد", "e1", "e2", ts(-15)},
				{"pp2", "live", "pr3", "2500000", day(-5), "", "e1", "e2", ts(-5)}},
			"52_petty_boxes.csv": {{"old_id", "name", "balance", "active", "holder_old_id", "ceiling", "outstanding_with_employees"},
				{"pb1", "الصندوق الدوّار", "720000", "true", "e1", ceiling, `{"e2": 30000, "yousif.r": 100000}`}},
			"55_leave_balances.csv": {{"old_id", "employee_old_id", "year", "monthly_leaves", "approved_days", "pending_days"},
				{"e1:" + year, "e1", year, "2", "3", "1"}},
			"56_leave_requests.csv": {{"old_id", "scope", "employee_old_id", "kind", "start_date", "end_date", "reason", "status", "created_at"},
				{"lr1", "live", "e1", "REGULAR", day(20), day(20), "شغل عائلي", "PENDING", ts(-1)},
				{"lr2", "live", "e1", "URGENT", day(5), day(5), "", "APPROVED", ts(-4)}},
		},
	}
}

func TestLegacyRehearsal2(t *testing.T) {
	dir := t.TempDir()
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		legacy.Mount(rt, legacy.New(e.DB, files.New(e.DB, dir)))
	})
	O := e.Owner
	bp := e.Must(O, 201, "POST", "/api/v1/org/versions/blueprint", map[string]string{"name": "الهيكل الجديد"})
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+bp["version"].(map[string]any)["id"].(string)+"/activate", nil)
	if _, err := e.DB.Exec(`UPDATE leave_types SET has_balance = true WHERE code = 'annual'`); err != nil {
		t.Fatal(err)
	}

	// ── الدوّار بلا سقف ← خطأ بالسطر (ما نخمّن سقف) ──
	rep := upload(t, e, O, 201, map[string][]byte{"all.zip": rehearsal2Pkg("").zip(t)})
	if cs := codes(e, rep["id"].(string)); cs["E_PETTY_CEILING"] == 0 {
		t.Errorf("TestRehearsal2_PettyNeedsCeiling: %v", cs)
	}

	rep = upload(t, e, O, 201, map[string][]byte{"all.zip": rehearsal2Pkg("1000000").zip(t)})
	bid := rep["id"].(string)
	cs := codes(e, bid)
	for _, c := range []string{"W_ALLOWANCE_MONTHLY", "W_PETTY_OUTSTANDING", "W_CONTRACT_NO_FILE", "W_DEFAULT_DUE"} {
		if cs[c] == 0 {
			t.Errorf("TestRehearsal2_Codes: %s ما طلع (%v)", c, cs)
		}
	}
	var msgs []string
	rows, _ := e.DB.Query(`SELECT file || ':' || code || ' ' || message_ar FROM legacy_issues WHERE batch_id = $1 AND (code LIKE 'E%' OR code LIKE 'B%')`, bid)
	for rows != nil && rows.Next() {
		var m string
		rows.Scan(&m)
		msgs = append(msgs, m)
	}
	if rows != nil {
		rows.Close()
	}
	if len(msgs) > 0 {
		t.Errorf("TestRehearsal2_Errors: %v", msgs)
	}
	for _, c := range []string{"E_SCOPE_MISMATCH", "E_ENUM", "E_REQUIRED", "E_SERVICE_REJECTED", "E_LEAVE_NO_UNIT", "W_ALLOWANCE_NO_HOME"} {
		if cs[c] != 0 {
			t.Errorf("TestRehearsal2_NoCode: %s طلع %d (%v)", c, cs[c], cs)
		}
	}
	e.Must(O, 200, "POST", "/api/v1/legacy/batches/"+bid+"/apply", nil)

	// ── علاوة المنصب ← إضافة لشهر النقل 🔒 ──
	if count(t, e, `SELECT count(*) FROM payroll_adjustments WHERE kind = 'bonus' AND amount = 250000 AND reason LIKE 'علاوة منصب%'`) != 1 {
		t.Error("TestRehearsal2_Allowance")
	}
	// ── العروض: NEW ← مسودة، SENT ← مُصدر ويا تاريخ الصلاحية والبنود؛ الزبون بالهاتف لو بلا old_id ──
	if count(t, e, `SELECT count(*) FROM quotations q JOIN quotation_versions v ON v.quotation_id = q.id WHERE q.status = 'draft' AND v.total = 300000
		AND (SELECT count(*) FROM quotation_lines l WHERE l.version_id = v.id) = 1`) != 1 {
		t.Error("TestRehearsal2_QuoteDraft")
	}
	if count(t, e, `SELECT count(*) FROM quotations q JOIN quotation_versions v ON v.quotation_id = q.id WHERE q.status = 'issued' AND v.state = 'issued'
		AND v.total = 450000 AND v.discount = 50000 AND v.valid_until = $1::date`, rehearsal2Day(12)) != 1 {
		t.Error("TestRehearsal2_QuoteIssued")
	}
	// ── المشاريع: المرحلة، قيمة العقد بالملاحظات (بلا عقد موقّع)، والدفعات المؤكدة ──
	if count(t, e, `SELECT count(*) FROM projects WHERE status = 'active' AND stage IN (2,4,6)`) != 3 ||
		count(t, e, `SELECT count(*) FROM projects WHERE stage = 4 AND notes LIKE '%12,500,000%'`) != 1 {
		t.Error("TestRehearsal2_Projects")
	}
	if count(t, e, `SELECT COALESCE(sum(amount),0) FROM project_payments WHERE status = 'confirmed'`) != 7500000 {
		t.Error("TestRehearsal2_ProjectPayments")
	}
	// ── العُدد: المخزن 3+6، العهدة 3 عند الموظفين، والشخصية ──
	if count(t, e, `SELECT COALESCE(sum(delta),0) FROM tool_moves`) != 9 || count(t, e, `SELECT count(*) FROM tool_custody WHERE status = 'out'`) != 3 ||
		count(t, e, `SELECT count(*) FROM tool_personal`) != 1 {
		t.Error("TestRehearsal2_Tools")
	}
	// ── الدوّار: رصيد افتتاحي 720,000 ──
	if count(t, e, `SELECT COALESCE(sum(m.amount),0) FROM petty_boxes b JOIN petty_moves m ON m.box_id = b.id WHERE b.ceiling = 1000000`) != 720000 {
		t.Error("TestRehearsal2_Petty")
	}
	// ── الـGPS: الأسعار والتجديد المعلّق ──
	if count(t, e, `SELECT count(*) FROM gps_prices WHERE valid_to IS NULL`) != 2 || count(t, e, `SELECT count(*) FROM gps_renewals WHERE status = 'pending' AND plan = 'm6'`) != 1 {
		t.Error("TestRehearsal2_Gps")
	}
	// ── الإجازات: 24 افتتاحي − 3 مستهلك − 1 محجوز للمعلّق؛ المعلّق بمحرك الموافقات، والمعتمد معتمد ──
	if count(t, e, `SELECT sum(amount)::int FROM leave_balance_entries`) != 20 {
		t.Errorf("TestRehearsal2_LeaveBalance: %d", count(t, e, `SELECT sum(amount)::int FROM leave_balance_entries`))
	}
	if count(t, e, `SELECT count(*) FROM leave_requests WHERE status = 'pending' AND workflow_id IS NOT NULL`) != 1 ||
		count(t, e, `SELECT count(*) FROM leave_requests WHERE status = 'approved' AND reason LIKE '(مستعجلة)%'`) != 1 {
		t.Error("TestRehearsal2_LeaveRequests")
	}

	// ── المطابقة ──
	rc := e.Must(O, 200, "GET", "/api/v1/legacy/reconcile", nil)
	got := map[string]any{}
	for _, c := range rc["checks"].([]any) {
		m := c.(map[string]any)
		got[m["key"].(string)] = m["new"]
	}
	want := map[string]float64{"quotations_open": 2, "petty_balance": 720000, "leaves_pending": 1, "tools_out": 3, "tools_store": 9, "project_payments_total": 7500000}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("TestRehearsal2_Reconcile %s: %v (المتوقع %v)", k, got[k], v)
		}
	}

	// ── التكرار آمن ──
	snap := func() string {
		var s string
		e.DB.QueryRow(`SELECT concat_ws('/', (SELECT count(*) FROM quotations), (SELECT count(*) FROM quotation_lines), (SELECT count(*) FROM projects), (SELECT count(*) FROM project_payments),
			(SELECT count(*) FROM tool_custody), (SELECT sum(delta) FROM tool_moves), (SELECT count(*) FROM petty_moves), (SELECT count(*) FROM gps_renewals),
			(SELECT sum(amount) FROM leave_balance_entries), (SELECT count(*) FROM leave_requests), (SELECT count(*) FROM payroll_adjustments))`).Scan(&s)
		return s
	}
	before := snap()
	r2 := upload(t, e, O, 201, map[string][]byte{"all.zip": rehearsal2Pkg("1000000").zip(t)})
	e.Must(O, 200, "POST", "/api/v1/legacy/batches/"+r2["id"].(string)+"/apply", nil)
	if after := snap(); after != before {
		t.Errorf("TestRehearsal2_Idempotent: %s → %s", before, after)
	}
}

func rehearsal2Day(off int) string {
	return time.Now().In(time.FixedZone("BGW", 3*3600)).AddDate(0, 0, off).Format("2006-01-02")
}
