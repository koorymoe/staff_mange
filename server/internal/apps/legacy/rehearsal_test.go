package legacy_test

import (
	"strings"
	"testing"

	"alamani/internal/apps/bookings"
	"alamani/internal/apps/files"
	"alamani/internal/apps/finance"
	"alamani/internal/apps/legacy"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// بروفة النقل ١ (12-07): الفروق اللي طلعت بالمطابقة — كل وحدة باختبار.
func rehearsalPkg() pkgB {
	ts := func(d, hm string) string { return "2026-12-" + d + "T" + hm + ":00+03:00" }
	bk := []string{"old_id", "scope", "code", "customer_old_id", "booking_type", "urgent", "status_old", "holder_hint", "service_old_ids", "waiting_since",
		"scheduled_at", "scheduled_end_at", "quoted_price", "amount_collected", "invoice_net_total", "invoice_status", "external_invoice_no", "started_at", "completed_at", "created_by_old_id", "created_at"}
	b := func(id, code, cust, typ, st, wait, sched, q, coll, net, inv, invNo, started, done string) []string {
		end := ""
		if sched != "" {
			end = strings.Replace(sched, ":00:00+", ":59:00+", 1)
		}
		return []string{id, "live", code, cust, typ, "false", st, "bookings", "s1", wait, sched, end, q, coll, net, inv, invNo, started, done, "e1", ts("01", "09:00")}
	}
	crew := func(id, booking string) []string {
		return []string{id, booking, "e1", "TECH_1", "true", ts("01", "09:30")}
	}
	stg := func(id, booking, stage, at string) []string { return []string{id, booking, stage, "e1", at, at} }
	rep := func(id, booking, status, stop, at string) []string {
		return []string{id, booking, "e1", status, "تم الشغل", "true", "true", stop, at}
	}
	return pkgB{
		man: map[string]any{"checks": map[string]any{
			"bookings_open_by_status": map[string]any{"PENDING": 1, "WAITING": 2, "CONFIRMED": 1, "IN_PROGRESS": 0, "PARTIAL": 1, "COMPLETED_UNAUDITED": 4},
			"stock_qty":               map[string]any{"CAM-1": 5}, "complaints_open": 1, "gps_active_subscriptions": 1, "credits_open_count": 1, "credits_open_remaining": 200000,
		}},
		csvs: map[string][][]string{
			"03_employees.csv": {{"old_id", "name", "username", "status"}, {"e1", "علي حسين كاظم", "ali1", "ACTIVE"}},
			"12_services.csv":  {{"old_id", "name", "v2_service_code"}, {"s1", "تنصيب جهاز GPS", "gps_install"}},
			"15_customers.csv": {
				{"old_id", "customer_code", "kind", "name", "contact_name", "phone", "vip"},
				{"c1", "201", "", "محمد علي حسن جاسم", "", "07711111111", "false"},
				{"c2", "202", "", "شركة النخيل للنقل العام", "", "07722222222", "false"}, // 4 كلمات بس جهة
				{"c3", "203", "", "مطعم الضيافة", "أبو حسن", "07733333333", "false"},
			},
			"16_gps_customers.csv": {
				{"old_id", "full_name", "father_name", "grandfather_name", "phone"},
				{"g1", "حسن جاسم محمد علي", "محمد", "علي", "07744444444"}, // الاسم الكامل بـfull_name ← ما يتكرر
				{"g2", "شركة دجلة للنقل", "علي", "كاظم", "07755555555"},   // جهة ← بلا أب وجد
				{"g3", "كريم", "عباس", "ناصر", "07766666666"},             // ينجمع: كريم عباس ناصر (ثلاثي) ← جهة بتنبيه
			},
			"40_bookings.csv": {bk,
				b("W1", "B1105", "c1", "REGULAR", "WAITING", ts("04", "10:00"), "", "", "", "", "", "", "", ""),
				b("W2", "B1106", "c1", "REGULAR", "WAITING", "", "", "", "", "", "", "", "", ""),
				b("PA", "B1118", "c3", "REGULAR", "PARTIAL", "", ts("06", "10:00"), "", "", "", "", "", ts("06", "10:45"), ""),
				b("SO", "B1107", "c2", "SOLAR", "PENDING", "", "", "", "", "", "", "", "", ""),
				b("SU", "B1108", "c2", "SURVEY", "CONFIRMED", "", ts("08", "12:00"), "", "", "", "", "", "", ""),
				b("C1", "B1123", "c1", "MAINTENANCE", "COMPLETED", "", ts("05", "09:00"), "", "", "", "", "", ts("05", "09:10"), ts("05", "09:50")),
				b("C2", "B1124", "c2", "REGULAR", "COMPLETED", "", ts("02", "10:00"), "300000", "0", "300000", "APPROVED", "INV-1124", ts("02", "10:10"), ts("02", "10:50")),
				b("C3", "B1127", "c1", "REGULAR", "COMPLETED", "", ts("03", "10:00"), "760000", "760000", "760000", "APPROVED", "INV-1127", ts("03", "10:10"), ts("03", "10:50")),
				b("C4", "B1119", "c3", "REGULAR", "COMPLETED", "", ts("05", "11:00"), "450000", "470000", "475000", "PENDING", "", ts("05", "11:10"), ts("05", "11:50")),
				b("PE", "B1101", "c1", "REGULAR", "PENDING", "", "", "350000", "", "", "", "", "", ""),
			},
			"41_booking_crew.csv": {{"old_id", "booking_old_id", "employee_old_id", "role", "is_leader_flag", "created_at"},
				crew("k1", "PA"), crew("k2", "SU"), crew("k3", "C1"), crew("k4", "C2"), crew("k5", "C3"), crew("k6", "C4")},
			"42_booking_stages.csv": {{"old_id", "booking_old_id", "stage", "employee_old_id", "pressed_at", "received_at"},
				stg("t1", "PA", "STARTED", ts("06", "10:45")),
				stg("t2", "C1", "STARTED", ts("05", "09:10")), stg("t3", "C1", "COMPLETED", ts("05", "09:50")),
				stg("t4", "C2", "STARTED", ts("02", "10:10")), stg("t5", "C2", "COMPLETED", ts("02", "10:50")),
				stg("t6", "C3", "STARTED", ts("03", "10:10")), stg("t7", "C3", "COMPLETED", ts("03", "10:50")),
				stg("t8", "C4", "STARTED", ts("05", "11:10")), stg("t9", "C4", "COMPLETED", ts("05", "11:50"))},
			"43_booking_reports.csv": {{"old_id", "booking_old_id", "employee_old_id", "work_status", "events", "cleaned_site", "gave_info", "stop_reason", "created_at"},
				rep("r1", "PA", "STOPPED", "نقص مواد — نكمل باچر", ts("06", "12:00")),
				rep("r2", "C2", "COMPLETED", "", ts("02", "10:45")), rep("r3", "C3", "COMPLETED", "", ts("03", "10:45")), rep("r4", "C4", "COMPLETED", "", ts("05", "11:45"))},
			"45_booking_audits.csv": {{"old_id", "scope", "booking_old_id", "leader_old_id", "accounting_code", "status", "net_total", "audit_verdict", "audited_amount", "audited_at", "approved_at", "external_invoice_no"},
				{"a2", "live", "C2", "e1", "AC-1124", "APPROVED", "300000", "OK", "300000", ts("02", "15:00"), ts("02", "15:00"), "INV-1124"},
				{"a3", "live", "C3", "e1", "AC-1127", "APPROVED", "760000", "OK", "760000", ts("03", "15:00"), ts("03", "15:00"), "INV-1127"},
				{"a4", "live", "C4", "e1", "AC-1119", "PENDING", "475000", "", "", "", "", ""}},
			"46_credits.csv": {{"old_id", "scope", "kind", "booking_old_id", "project_old_id", "customer_name", "title", "amount", "paid_total", "due_date", "note", "created_by_old_id", "created_at"},
				{"cr1", "live", "BOOKING", "C2", "", "شركة النخيل", "حجز B1124", "300000", "100000", "2026-12-27", "آجل لآخر الشهر", "e1", ts("02", "15:00")},
				{"cr2", "live", "OTHER", "", "", "حيدر عباس", "بيع كاميرتين", "180000", "80000", "", "", "e1", ts("03", "10:00")}},
			"47_credit_payments.csv": {{"old_id", "scope", "credit_old_id", "amount", "paid_at", "note", "by_old_id", "created_at"},
				{"p1", "live", "cr1", "100000", "2026-12-04", "دفعة نقد", "e1", ts("04", "11:00")},
				{"p2", "live", "cr2", "80000", "2026-12-05", "", "e1", ts("05", "11:00")}},
			"19_stock_products.csv": {{"old_id", "code", "name"}, {"Material:m1", "CAM-1", "كاميرا"}},
			"20_stock_balances.csv": {{"old_id", "product_old_id", "qty"}, {"Material:m1", "Material:m1", "5"}},
			"60_complaints.csv": {{"old_id", "scope", "customer_old_id", "type", "description", "status", "created_at"},
				{"q1", "live", "c1", "DELAY", "الكادر تأخر ساعتين", "NEW", ts("05", "09:00")}},
			"33_gps_devices.csv": {{"old_id", "scope", "customer_old_id", "sold_by_old_id", "purchase_type", "subscription_type", "status", "gps_number", "subscription_start", "subscription_end", "subscription_status"},
				{"d1", "live", "g1", "e1", "DEVICE_ONLY", "YEARLY", "DELIVERED", "TK-1", "2026-06-01T00:00:00+03:00", "2099-06-01T00:00:00+03:00", "ACTIVE"}},
		},
	}
}

func TestLegacyRehearsal1(t *testing.T) {
	dir := t.TempDir()
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		fs := files.New(e.DB, dir)
		legacy.Mount(rt, legacy.New(e.DB, fs))
		bookings.Mount(rt, bookings.New(e.DB, workflow.New(e.DB), fs))
		finance.Mount(rt, finance.New(e.DB, nil, nil))
	})
	O := e.Owner
	if _, err := e.DB.Exec(`INSERT INTO settings_items (kind, code, name_ar) VALUES ('booking_kinds','install','تنصيب'), ('booking_kinds','maint','صيانة'), ('booking_kinds','solar','طاقة شمسية')`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.DB.Exec(`INSERT INTO services (code, name_ar, category) VALUES ('gps_install', 'تنصيب جهاز GPS', 'gps')`); err != nil {
		t.Fatal(err)
	}
	rep := upload(t, e, O, 201, map[string][]byte{"all.zip": rehearsalPkg().zip(t)})
	bid := rep["id"].(string)
	cs := codes(e, bid)
	for _, c := range []string{"W_PARTIAL", "E_SETUP", "W_CUSTOMER_AS_ORG", "W_STATE_DOWNGRADED", "W_CREDIT_NO_BOOKING"} {
		if cs[c] == 0 {
			t.Errorf("TestRehearsal_Codes: %s ما طلع (%v)", c, cs)
		}
	}
	for _, c := range []string{"E_SCOPE_MISMATCH", "E_ENUM", "E_NAME_4", "E_REQUIRED"} {
		if cs[c] != 0 {
			t.Errorf("TestRehearsal_NoCode: %s طلع %d (%v)", c, cs[c], cs)
		}
	}
	e.Must(O, 200, "POST", "/api/v1/legacy/batches/"+bid+"/apply", nil)
	bk := func(old string) (id, status string) {
		e.DB.QueryRow(`SELECT b.id, b.status FROM legacy_map m JOIN bookings b ON b.id::text = m.new_id WHERE m.entity = 'bookings' AND m.old_id = $1`, old).Scan(&id, &status)
		return
	}

	// ── WAITING ← «بانتظار الزبون» بوقت الملف؛ بلا وقت ← جديد ──
	if id, st := bk("W1"); st != "waiting" || count(t, e, `SELECT count(*) FROM bookings WHERE id = $1 AND waiting_since = '2026-12-04T10:00:00+03:00'`, id) != 1 {
		t.Errorf("TestRehearsal_Waiting: %q", st)
	}
	if _, st := bk("W2"); st != "new" {
		t.Errorf("TestRehearsal_WaitingNoSince: %q", st)
	}

	// ── PARTIAL ← «بالشغل» ويا تقرير التوقف، الكادر والمرحلة ويا، وبلا «إنجاز» ──
	pa, st := bk("PA")
	if st != "in_progress" {
		t.Errorf("TestRehearsal_Partial: %q", st)
	}
	if count(t, e, `SELECT count(*) FROM booking_reports WHERE booking_id = $1 AND outcome = 'stopped' AND stop_reason LIKE 'نقص مواد%'`, pa) != 1 ||
		count(t, e, `SELECT count(*) FROM booking_crew WHERE booking_id = $1 AND role = 'leader'`, pa) != 1 ||
		count(t, e, `SELECT count(*) FROM booking_stages WHERE booking_id = $1 AND stage = 'finished'`, pa) != 0 {
		t.Error("TestRehearsal_Partial_Children")
	}

	// ── أنواع الحجز: SOLAR برمز solar؛ SURVEY ماكو بالجديد ← E_SETUP والحجز وكادره بالأرشيف (ما يختفي) ──
	if so, _ := bk("SO"); count(t, e, `SELECT count(*) FROM bookings b JOIN settings_items k ON k.id = b.kind_id AND k.code = 'solar' WHERE b.id = $1`, so) != 1 {
		t.Error("TestRehearsal_KindSolar")
	}
	if count(t, e, `SELECT count(*) FROM legacy_records WHERE (entity, old_id) IN (('bookings','SU'), ('booking_crew','k2'))`) != 2 {
		t.Error("TestRehearsal_RejectedKindArchived")
	}
	if recs := e.Must(O, 200, "GET", "/api/v1/legacy/records?q=B1108", nil)["list"].([]any); len(recs) == 0 {
		t.Error("TestRehearsal_RejectedSearchable")
	}

	// ── المنجز بلا تقرير ← «بالشغل» بلا «إنجاز» (الليدر يقدر يكمّله) ──
	c1, st := bk("C1")
	if st != "in_progress" || count(t, e, `SELECT count(*) FROM booking_stages WHERE booking_id = $1 AND stage = 'finished'`, c1) != 0 ||
		count(t, e, `SELECT count(*) FROM booking_stages WHERE booking_id = $1 AND stage = 'started'`, c1) != 1 {
		t.Errorf("TestRehearsal_DoneNoReport_NoFinish: %q", st)
	}

	// ── معتمد بالقديم + آجل ← تدقيق معتمد «آجل» والحجز مسكّر؛ الآجل حي ويا دفعاته ──
	c2, st := bk("C2")
	if st != "closed" || count(t, e, `SELECT count(*) FROM booking_audits WHERE booking_id = $1 AND status = 'approved' AND kind = 'credit' AND expected = 300000 AND received = 0`, c2) != 1 {
		t.Errorf("TestRehearsal_ApprovedCredit_Closed: %q", st)
	}
	if count(t, e, `SELECT count(*) FROM credits c WHERE c.booking_id = $1 AND c.amount = 300000 AND c.status = 'open' AND c.reason LIKE '%2026-12-27%'
		AND (SELECT sum(amount) FROM credit_payments p WHERE p.credit_id = c.id) = 100000`, c2) != 1 {
		t.Error("TestRehearsal_CreditLive")
	}
	if c3, st := bk("C3"); st != "closed" || count(t, e, `SELECT count(*) FROM bookings b JOIN booking_audits a ON a.booking_id = b.id AND a.status = 'approved' AND a.kind = 'normal'
		WHERE b.id = $1 AND b.invoice_no = 'INV-1127'`, c3) != 1 {
		t.Errorf("TestRehearsal_ApprovedNormal_Closed: %q", st)
	}
	todo := e.Must(O, 200, "GET", "/api/v1/finance/audits?list=todo", nil)
	list, _ := todo["list"].([]any)
	if list == nil {
		list, _ = todo["rows"].([]any)
	}
	for _, x := range list {
		if code := x.(map[string]any)["code"]; code == "B1124" || code == "B1127" {
			t.Errorf("TestRehearsal_ApprovedNotInAuditQueue: %v", code)
		}
	}
	// الآجل اليدوي (بلا حجز) ← أرشيف بعنوان مقروء وبقائمة المحاسب، ودفعته ويا
	if count(t, e, `SELECT count(*) FROM legacy_records WHERE entity = 'credits' AND old_id = 'cr2' AND title_ar LIKE '%حيدر عباس%' AND title_ar LIKE '%180,000%'`) != 1 ||
		count(t, e, `SELECT count(*) FROM legacy_records WHERE entity = 'credit_payments' AND old_id = 'p2'`) != 1 {
		t.Error("TestRehearsal_ManualCreditArchived")
	}

	// ── المنجز غير المدقق: المتوقع = total (صافي الفاتورة)، والمستلم القديم اقتراح ──
	c4, st := bk("C4")
	if st != "done" {
		t.Fatalf("TestRehearsal_DoneUnaudited: %q", st)
	}
	au := e.Must(O, 200, "GET", "/api/v1/finance/audits/"+c4, nil)
	if au["expected"] != 475000.0 || au["oldCollected"] != 470000.0 || au["status"] != nil {
		t.Errorf("TestRehearsal_AuditExpectedFromTotal: %v %v %v", au["expected"], au["oldCollected"], au["status"])
	}

	// ── الزبائن: جهة بالكلمة لو مو رباعي؛ GPS بلا تكرار الأب والجد ──
	if count(t, e, `SELECT count(*) FROM customers WHERE phone = '07722222222' AND kind = 'org' AND contact_name = 'المسؤول'`) != 1 ||
		count(t, e, `SELECT count(*) FROM customers WHERE phone = '07733333333' AND kind = 'org' AND contact_name = 'أبو حسن'`) != 1 {
		t.Error("TestRehearsal_CustomersOrg")
	}
	if count(t, e, `SELECT count(*) FROM customers WHERE phone = '07744444444' AND kind = 'person' AND name = 'حسن جاسم محمد علي'`) != 1 ||
		count(t, e, `SELECT count(*) FROM customers WHERE phone = '07755555555' AND kind = 'org' AND name = 'شركة دجلة للنقل'`) != 1 ||
		count(t, e, `SELECT count(*) FROM customers WHERE phone = '07766666666' AND kind = 'org' AND name = 'كريم عباس ناصر'`) != 1 {
		t.Error("TestRehearsal_GpsNames")
	}

	// ── المطابقة من الجداول الحية ──
	rc := e.Must(O, 200, "GET", "/api/v1/legacy/reconcile", nil)
	got := map[string]map[string]any{}
	for _, c := range rc["checks"].([]any) {
		m := c.(map[string]any)
		got[m["key"].(string)] = m
	}
	for _, k := range []string{"stock_qty", "complaints_open", "gps_active_subscriptions", "credits_open_count", "credits_open_remaining"} {
		if got[k]["ok"] != true {
			t.Errorf("TestRehearsal_Reconcile %s: %v", k, got[k])
		}
	}
	// الحجوزات: C1 نزل حالة ← COMPLETED_UNAUDITED يختلف (3 من 4)، والباقي يطابق
	if b := got["bookings_open_by_status"]["new"].(map[string]any); b["WAITING"] != 1.0 || b["PARTIAL"] != 1.0 || b["COMPLETED_UNAUDITED"] != 3.0 || b["PENDING"] != 2.0 {
		t.Errorf("TestRehearsal_Reconcile_Bookings: %v", b)
	}

	// ── البحث بالرقم القديم يلگى الحجز الحي ──
	recs := e.Must(O, 200, "GET", "/api/v1/legacy/records?q=B1124", nil)["list"].([]any)
	live := false
	for _, r := range recs {
		if m := r.(map[string]any); m["live"] == true && m["entity"] == "bookings" {
			live = true
		}
	}
	if !live {
		t.Errorf("TestRehearsal_SearchLiveByOldCode: %v", recs)
	}

	// ── التكرار آمن: نفس الحزمة مرة ثانية ما تكرر الآجل ولا التدقيق ──
	snap := func() string {
		var s string
		e.DB.QueryRow(`SELECT concat_ws('/', (SELECT count(*) FROM bookings), (SELECT count(*) FROM booking_audits), (SELECT count(*) FROM credits), (SELECT count(*) FROM credit_payments),
			(SELECT count(*) FROM booking_reports), (SELECT count(*) FROM booking_stages), (SELECT count(*) FROM legacy_records), (SELECT count(*) FROM customers))`).Scan(&s)
		return s
	}
	before := snap()
	r2 := upload(t, e, O, 201, map[string][]byte{"all.zip": rehearsalPkg().zip(t)})
	e.Must(O, 200, "POST", "/api/v1/legacy/batches/"+r2["id"].(string)+"/apply", nil)
	if after := snap(); after != before {
		t.Errorf("TestRehearsal_Idempotent: %s → %s", before, after)
	}

	// ── النوع الناقص ينضاف بالجديد ← الرفع الثاني ينقله حي، وصف الأرشيف يگول «انتقل للجديد» ──
	if _, err := e.DB.Exec(`INSERT INTO settings_items (kind, code, name_ar) VALUES ('booking_kinds','survey','كشف')`); err != nil {
		t.Fatal(err)
	}
	r3 := upload(t, e, O, 201, map[string][]byte{"all.zip": rehearsalPkg().zip(t)})
	e.Must(O, 200, "POST", "/api/v1/legacy/batches/"+r3["id"].(string)+"/apply", nil)
	if _, st := bk("SU"); st != "confirmed" {
		t.Errorf("TestRehearsal_SurveyAfterSetup: %q", st)
	}
	if count(t, e, `SELECT count(*) FROM legacy_records WHERE entity = 'bookings' AND old_id = 'SU' AND title_ar LIKE '↪️%'`) != 1 {
		t.Error("TestRehearsal_ArchiveMarkedMoved")
	}
}
