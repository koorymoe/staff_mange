package legacy_test

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"alamani/internal/apps/bookings"
	_ "alamani/internal/apps/customers"
	_ "alamani/internal/apps/employment"
	_ "alamani/internal/apps/evaluation"
	"alamani/internal/apps/files"
	_ "alamani/internal/apps/fleet"
	_ "alamani/internal/apps/gps"
	"alamani/internal/apps/legacy"
	_ "alamani/internal/apps/payroll"
	_ "alamani/internal/apps/profile"
	_ "alamani/internal/apps/purchasing"
	_ "alamani/internal/apps/quality"
	_ "alamani/internal/apps/remotehours"
	_ "alamani/internal/apps/stock"
	_ "alamani/internal/apps/training"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// ── بناء الحزمة مثل المصدّر (العقد ١–٢): UTF-8 ويا BOM، RFC4180، old_id بكل صف ──

type pkgB struct {
	csvs  map[string][][]string
	bins  map[string][]byte
	man   map[string]any
	noMan bool
}

func csvBytes(rows [][]string) []byte {
	var b bytes.Buffer
	b.Write([]byte{0xEF, 0xBB, 0xBF})
	w := csv.NewWriter(&b)
	w.UseCRLF = true
	w.WriteAll(rows)
	return b.Bytes()
}

func shaHex(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

func (p pkgB) zip(t *testing.T) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	var list []map[string]any
	for name, rows := range p.csvs {
		b := csvBytes(rows)
		w, _ := zw.Create(name)
		w.Write(b)
		list = append(list, map[string]any{"name": name, "rows": len(rows) - 1, "sha256": shaHex(b)})
	}
	for name, b := range p.bins {
		w, _ := zw.Create(name)
		w.Write(b)
	}
	if !p.noMan {
		man := map[string]any{"format": "avg-csv-export", "format_version": 1, "exported_at": "2026-12-06T23:10:00+03:00",
			"source": map[string]any{"system": "avg", "git_commit": "test"}, "cutover": map[string]any{"as_of": time.Now().Format(time.RFC3339)},
			"includes_salaries": true, "files": list, "checks": map[string]any{"employees_active": 1, "customers": 2}}
		for k, v := range p.man {
			man[k] = v
		}
		mb, _ := json.Marshal(man)
		w, _ := zw.Create("manifest.json")
		w.Write(mb)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func upload(t *testing.T, e *apptest.Env, tok string, want int, parts map[string][]byte) map[string]any {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for name, b := range parts {
		fw, _ := mw.CreateFormFile("files", name)
		fw.Write(b)
	}
	mw.Close()
	req := httptest.NewRequest("POST", "/api/v1/legacy/check", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	e.Srv.ServeHTTP(w, req)
	var out map[string]any
	json.Unmarshal(w.Body.Bytes(), &out)
	if w.Code != want {
		t.Fatalf("الرفع: %d (المتوقع %d) %v", w.Code, want, out)
	}
	return out
}

var jpeg = append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte("x"), 64)...)
var jpeg2 = append([]byte{0xFF, 0xD8, 0xFF, 0xE1}, bytes.Repeat([]byte("y"), 64)...)
var gif = []byte("GIF89a-not-allowed-in-v2")

func basePkg() pkgB {
	day := time.Now().In(time.FixedZone("BGW", 3*3600)).Format("2006-01-02")
	at := func(hm string) string { return day + "T" + hm + ":00+03:00" }
	return pkgB{
		bins: map[string][]byte{"files/employees/e1.jpg": jpeg, "files/bookings/p1.jpg": jpeg2, "files/bookings/p2.gif": gif},
		csvs: map[string][][]string{
			"00_files.csv": {
				{"old_id", "owner_table", "owner_old_id", "folder", "zip_path", "original_name", "content_type", "size_bytes", "sha256", "taken_at", "by_old_id", "source", "missing"},
				{"Employee:e1:photo", "Employee", "e1", "employees", "files/employees/e1.jpg", "e1.jpg", "image/jpeg", fmt.Sprint(len(jpeg)), shaHex(jpeg), "", "", "r2", "false"},
				{"WorkPhoto:p1", "WorkPhoto", "p1", "bookings", "files/bookings/p1.jpg", "p1.jpg", "image/jpeg", fmt.Sprint(len(jpeg2)), shaHex(jpeg2), "", "e1", "r2", "false"},
				{"WorkPhoto:p2", "WorkPhoto", "p2", "bookings", "files/bookings/p2.gif", "p2.gif", "image/gif", fmt.Sprint(len(gif)), shaHex(gif), "", "e1", "r2", "false"},
			},
			"01_org_divisions.csv": {{"old_id", "name", "parent_old_id", "sort", "summary", "v2_unit_code"}, {"ops", "العمليات", "", "1", "", "ops"}, {"xdiv", "إدارة قديمة", "", "2", "", ""}},
			"02_org_units.csv":     {{"old_id", "division_old_id", "name", "sort", "v2_unit_code"}, {"ops.staff", "ops", "إدارة الكوادر", "1", "ops_staff"}},
			"03_employees.csv": {
				{"old_id", "name", "username", "phone", "email", "status", "suspended_reason", "suspended_at", "photo_file_old_id", "hire_date", "contract_end_date", "is_trainee", "training_from", "training_to", "shift", "shift_start", "shift_end", "flexible_hours", "monthly_leaves", "created_at", "old_role", "old_secondary_roles", "old_job_title", "old_department", "old_division", "is_leader", "has_driving_license"},
				{"e1", "علي حسين كاظم", "ali", "7701234567", "Ali@Example.com", "ACTIVE", "", "", "Employee:e1:photo", "2025-01-15", "", "false", "", "", "MORNING", "09:00", "17:00", "false", "2", "2025-01-15T09:00:00+03:00", "TECHNICIAN", "LEADER | DRIVER", "فني", "", "", "true", "true"},
				{"e2", "حيدر سالم", "haider", "07709998887", "", "INACTIVE", "ترك العمل", "2026-03-01T10:00:00+03:00", "", "", "", "false", "", "", "", "", "", "false", "", "", "", "", "", "", "", "false", "false"},
				{"e3", "اسم غلط", "Bad User", "", "", "ACTIVE", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", ""},
				{"e4", "المالك", "boss", "", "", "ACTIVE", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", ""},
			},
			"04_org_assignments.csv": {
				{"old_id", "scope", "employee_old_id", "division_old_id", "unit_old_id", "position", "acting", "acting_until", "started_at", "ended_at", "end_reason", "note", "created_by_old_id"},
				{"a1", "live", "e1", "ops", "ops.staff", "MEMBER", "false", "", "2025-02-01T09:00:00+03:00", "", "", "", ""},
				{"a2", "live", "e2", "ops", "", "MEMBER", "false", "", "2025-02-01T09:00:00+03:00", "", "", "", ""},
				{"a3", "history", "e1", "ops", "", "DIRECTOR", "false", "", "2024-02-01T09:00:00+03:00", "2024-12-01T09:00:00+03:00", "نقل", "", ""},
				{"a4", "live", "e1", "xdiv", "", "DIRECTOR", "false", "", "2025-02-01T09:00:00+03:00", "", "", "", ""},
			},
			"05_employee_salaries.csv": {{"old_id", "employee_old_id", "salary", "cost_salary", "base_salary", "cost_kind", "cost_shift", "hours_per_day", "days_per_month", "daily_target", "leave_days", "position_allowance"},
				{"e1", "e1", "750,000", "800000", "", "EARNER", "MORNING", "8", "26", "0", "", "50000"}},
			"12_services.csv": {{"old_id", "name", "category", "division", "service_kind", "sla_hours", "min_photos", "requires_device_info", "v2_service_code"},
				{"s1", "تنصيب جهاز GPS", "", "", "", "", "", "", ""}, {"s2", "خدمة منقرضة", "", "", "", "", "", "", ""}},
			"13_service_prices_old.csv": {{"old_id", "table", "service_old_id", "label", "unit", "mode", "price", "included_qty", "extra_per_unit", "details", "active"},
				{"ServiceInvoiceOption:o1", "ServiceInvoiceOption", "s1", "جهاز تتبع (تجربة)", "جهاز", "", "25000", "", "", "", ""},
				{"SystemPriceCatalog:k1", "SystemPriceCatalog", "", "كيبل كهرباء", "", "wiring", "1", "", "", `{"systemName":"تنصيب جهاز  GPS","category":"wiring"}`, ""},
				{"SystemPriceCatalog:k2", "SystemPriceCatalog", "", "تثبيت حساس", "", "install", "14000", "", "", `{"systemName":"انذار حريق","category":"install"}`, ""},
				{"StandardPrice:p1", "StandardPrice", "", "كيبل", "", "", "300", "", "", "", ""}},
			"15_customers.csv": {
				{"old_id", "customer_code", "kind", "name", "contact_name", "phone", "phone2", "location", "location_url", "lat", "lng", "position", "vip", "vip_title", "vip_note", "false_claim_count", "created_at"},
				{"c1", "101", "", "محمد علي حسن جاسم", "", "+964 770 111 1111", "", "بغداد — الكرادة", "https://maps.example/1", "", "", "", "false", "", "", "0", "2025-05-01T10:00:00+03:00"},
				{"c2", "102", "", "زبون ثلاثي الاسم", "", "07702222222", "", "", "", "", "", "", "false", "", "", "", ""},
				{"c3", "103", "org", "شركة النور", "أبو أحمد", "07703333333", "", "", "", "", "", "", "true", "مدير عام", "", "", ""},
				{"c4", "104", "", "محمد علي حسن جاسم الثاني", "", "07701111111", "", "", "", "", "", "", "false", "", "", "", ""},
				{"c5", "105", "person", "علي حسين كاظم", "", "07705555555", "", "", "", "", "", "", "false", "", "", "", ""},
			},
			"40_bookings.csv": {
				{"old_id", "scope", "code", "customer_old_id", "booking_type", "urgent", "status_old", "holder_hint", "service_old_ids", "scheduled_at", "scheduled_end_at", "shift", "address", "notes", "quoted_price", "invoice_net_total", "external_invoice_no", "started_at", "completed_at", "created_by_old_id", "created_at"},
				{"b1", "live", "RS1G", "c1", "REGULAR", "false", "COMPLETED", "bookings", "s1 | s2", at("10:00"), at("12:00"), "MORNING", "الكرادة", "زبون مستعجل", "150000", "140000", "INV-77", "", "", "e1", "2026-11-30T09:00:00+03:00"},
				{"b2", "live", "RS2G", "c1", "MAINTENANCE", "true", "PENDING", "bookings", "s1", "", "", "", "", "", "50000", "", "", "", "", "", "2026-12-01T09:00:00+03:00"},
				{"b3", "history", "RS3G", "c1", "REGULAR", "false", "COMPLETED", "bookings", "s1", "", "", "", "", "", "90000", "90000", "", "", "", "e1", "2025-06-01T09:00:00+03:00"},
				{"b4", "live", "RS4G", "c3", "REGULAR", "false", "CONFIRMED", "bookings", "s1", at("15:00"), "", "", "", "", "70000", "", "", "", "", "", "2026-12-02T09:00:00+03:00"},
				{"b5", "live", "RS5G", "c2", "REGULAR", "false", "PENDING", "bookings", "s1", "", "", "", "", "", "", "", "", "", "", "", "2026-12-02T09:00:00+03:00"},
				{"b6", "live", "RS6G", "c5", "REGULAR", "", "PENDING", // تجربة 12-09: urgent فاضي (urgency NULL بالقديم) = مو مستعجل، مو خطأ
					"bookings", "s1", "", "", "", "", "", "", "", "", "", "", "", "2026-12-02T09:00:00+03:00"},
			},
			"41_booking_crew.csv": {{"old_id", "booking_old_id", "employee_old_id", "role", "is_leader_flag", "assigned_by_old_id", "created_at"},
				{"cr1", "b1", "e1", "TECH_1", "true", "", "2026-11-30T09:30:00+03:00"}, {"cr3", "b3", "e1", "TECH_1", "true", "", "2025-06-01T09:30:00+03:00"}},
			"42_booking_stages.csv": {{"old_id", "booking_old_id", "stage", "employee_old_id", "pressed_at", "received_at", "offline", "lat", "lng", "accuracy_m", "distance_m", "verdict"},
				{"st0", "b1", "DEPARTED", "e1", at("09:40"), at("09:40"), "false", "", "", "", "", ""},
				{"st1", "b1", "STARTED", "e1", at("10:05"), at("10:05"), "false", "33.3", "44.4", "12.6", "30", "ok"},
				{"st2", "b1", "COMPLETED", "e1", at("11:30"), at("11:31"), "false", "", "", "", "", ""}},
			"43_booking_reports.csv": {{"old_id", "booking_old_id", "employee_old_id", "work_status", "events", "extra_requests", "cleaned_site", "gave_info", "stop_reason", "notes", "sheet", "created_at"},
				{"rp1", "b1", "e1", "COMPLETED", "كلشي تمام", "", "true", "true", "", "", "", at("11:29")}},
			"44_booking_photos.csv": {{"old_id", "booking_old_id", "phase", "file_old_id", "employee_old_id", "created_at"},
				{"ph1", "b1", "AFTER", "WorkPhoto:p1", "e1", at("11:28")}, {"ph2", "b1", "BEFORE", "WorkPhoto:p2", "e1", at("10:06")}},
			"60_complaints.csv": {{"old_id", "scope", "customer_old_id", "booking_old_id", "type", "description", "status", "assigned_to_old_id", "created_at"},
				{"k1", "live", "c1", "b1", "LATE", "تأخروا ساعتين", "IN_PROGRESS", "e1", "2026-12-01T09:00:00+03:00"},
				{"k2", "history", "c1", "", "LATE", "قديمة ومحلولة", "RESOLVED", "", "2025-12-01T09:00:00+03:00"}},
			"61_complaint_events.csv": {{"old_id", "complaint_old_id", "kind", "detail", "by_old_id", "by_name", "created_at"},
				{"ke1", "k1", "CONTACTED", "اتصلنا بيه", "e1", "", "2026-12-01T10:00:00+03:00"}, {"ke2", "k2", "RESOLVED", "انحلت", "", "", "2025-12-02T10:00:00+03:00"}},
			"06_payroll_config.csv": {{"old_id", "margin_pct", "leader_pct", "tech_pct", "noleader_pct", "revenue_leader_pct", "revenue_tech_pct", "revenue_tech_each", "shift_targets"},
				{"config", "25", "40", "60", "35", "", "", "", ""}},
			"07_payroll_fixed_costs.csv": {{"old_id", "scope", "month", "kind", "amount", "note"},
				{"fc1", "live", "2026-11", "إيجار المكتب", "1,500,000", ""}, {"fc0", "history", "2026-10", "إيجار المكتب", "1400000", ""}, {"fc2", "live", "2026-11", "كهرباء", "-5", ""}},
			"08_payroll_downtime.csv":       {{"old_id", "start_date", "end_date", "reason", "created_by_old_id"}, {"dt1", "2026-03-01", "2026-03-05", "عطلة العيد", ""}},
			"11_remote_plans.csv":           {{"old_id", "employee_old_id", "target_hours", "hourly_rate", "set_at"}, {"e1", "e1", "40", "5000", ""}},
			"14_service_standard_times.csv": {{"old_id", "service_old_id", "minutes", "set_by_old_id", "set_at"}, {"s1", "s1", "90", "", ""}},
			"09_skills.csv":                 {{"old_id", "name", "service_old_id", "category", "description"}, {"sk1", "تنصيب كاميرات", "", "", ""}},
			"10_employee_skills.csv":        {{"old_id", "employee_old_id", "skill_old_id", "can_perform", "created_at"}, {"es1", "e1", "sk1", "true", ""}},
			"17_suppliers.csv": {{"old_id", "kind", "name", "owner_name", "phone", "address", "is_competitor", "notes"},
				{"Supplier:1", "company", "شركة الأمان للتجهيزات", "أبو علي", "0770 555 6666", "بغداد", "false", "مواد كاميرات"},
				{"Supplier:2", "company", "منافس السوق", "", "", "", "true", ""}},
			"19_stock_products.csv": {{"old_id", "code", "name", "model", "unit", "sell_price"}, {"Material:m1", "CAM-01", "كاميرا 4 ميگا", "", "", "45000"}},
			"20_stock_balances.csv": {{"old_id", "product_old_id", "qty", "counted_at", "counted_by_old_id", "unit_cost"}, {"Material:m1", "Material:m1", "12", "2026-11-30", "", "30000"}},
			"24_vehicles.csv":       {{"old_id", "name", "plate", "model", "year", "fuel", "odometer", "active", "color"}, {"v1", "كيا بونگو", "12345 بغداد", "Bongo", "2019", "ديزل", "150000", "true", "أبيض"}},
			"32_gps_sims.csv":       {{"old_id", "sim_number", "iccid", "operator", "status"}, {"sim1", "07801234567", "8996412345678901", "ZAIN", "IN_USE"}},
			"33_gps_devices.csv": {{"old_id", "scope", "customer_old_id", "sold_by_old_id", "purchase_type", "subscription_type", "status", "gps_number", "sim_old_id", "subscription_start", "subscription_end", "subscription_status"},
				{"g1", "live", "c1", "e1", "DEVICE_SIM", "YEARLY", "DELIVERED", "TK-9001", "sim1", "2026-01-01T00:00:00+03:00", "2027-01-01T00:00:00+03:00", "ACTIVE"}},
			"46_credits.csv": {{"old_id", "scope", "kind", "booking_old_id", "project_old_id", "customer_name", "title", "amount", "paid_total"},
				{"cs1", "live", "BOOKING", "b1", "", "محمد علي", "", "100000", "40000"}, {"cs2", "live", "PROJECT", "", "pr1", "شركة النور", "باقي المشروع", "500000", "100000"}},
			"51_expenses.csv": {{"old_id", "employee_old_id", "amount", "description", "status", "booking_old_id", "created_at", "details"},
				{"x1", "e1", "25000", "بنزين", "PENDING", "", "2026-12-01T09:00:00+03:00", ""}},
		},
	}
}

func count(t *testing.T, e *apptest.Env, q string, args ...any) int {
	t.Helper()
	var n int
	if err := e.DB.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(q, err)
	}
	return n
}

func fileRow(rep map[string]any, name string) map[string]any {
	for _, f := range rep["files"].([]any) {
		if m := f.(map[string]any); m["file"] == name {
			return m
		}
	}
	return nil
}

func codes(e *apptest.Env, batch string) map[string]int {
	out := map[string]int{}
	rows, _ := e.DB.Query(`SELECT code, count(*) FROM legacy_issues WHERE batch_id = $1 AND phase = 'check' GROUP BY code`, batch)
	defer rows.Close()
	for rows.Next() {
		var c string
		var n int
		rows.Scan(&c, &n)
		out[c] = n
	}
	return out
}

func TestLegacyImport(t *testing.T) {
	dir := t.TempDir()
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		fs := files.New(e.DB, dir)
		legacy.Mount(rt, legacy.New(e.DB, fs))
		bookings.Mount(rt, bookings.New(e.DB, workflow.New(e.DB), fs))
	})
	O := e.Owner
	_, staffTok := e.Staff("someone", "موظف عادي")
	// الهيكل الجديد مفعّل، وأنواع الحجز، وخدمة
	bp := e.Must(O, 201, "POST", "/api/v1/org/versions/blueprint", map[string]string{"name": "الهيكل الجديد"})
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+bp["version"].(map[string]any)["id"].(string)+"/activate", nil)
	if _, err := e.DB.Exec(`INSERT INTO settings_items (kind, code, name_ar) VALUES ('booking_kinds','install','تنصيب'), ('booking_kinds','maint','صيانة')`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.DB.Exec(`INSERT INTO services (code, name_ar, category) VALUES ('gps_install', 'تنصيب جهاز GPS', 'gps')`); err != nil {
		t.Fatal(err)
	}
	staffBefore := count(t, e, `SELECT count(*) FROM accounts WHERE kind = 'staff'`)
	z := basePkg().zip(t)

	// ── ٧.١ للمالك بس: غيره 404 ──
	upload(t, e, staffTok, 404, map[string][]byte{"all.zip": z})
	e.Expect(staffTok, 404, "GET", "/api/v1/legacy/batches", nil, "TestLegacy_OwnerOnly_List")
	e.Expect(staffTok, 404, "GET", "/api/v1/legacy/reconcile", nil, "TestLegacy_OwnerOnly_Reconcile")

	// ── ٧.٣ الفحص: «راح ناخذ» بلا كتابة ──
	rep := upload(t, e, O, 201, map[string][]byte{"avg-export.zip": z})
	bid := rep["id"].(string)
	if rep["status"] != "checked" || rep["blocked"] == true || rep["canApply"] != true {
		t.Fatalf("TestLegacy_Check: %v %v %v", rep["status"], rep["blocked"], rep["error"])
	}
	if n := count(t, e, `SELECT count(*) FROM accounts WHERE kind = 'staff'`); n != staffBefore {
		t.Errorf("TestLegacy_CheckWritesNothing: الحسابات %d → %d", staffBefore, n)
	}
	for _, tb := range []string{"customers", "bookings", "legacy_map", "legacy_records", "payroll_salaries", "files"} {
		if n := count(t, e, `SELECT count(*) FROM `+tb); n != 0 {
			t.Errorf("TestLegacy_CheckWritesNothing: %s = %d", tb, n)
		}
	}
	emp := fileRow(rep, "03_employees.csv")
	if emp["create"] != 3.0 || emp["link"] != 1.0 || emp["rejected"] != 0.0 { // e3 «Bad User» ← bad.user (W_USERNAME_CHANGED)
		t.Errorf("TestLegacy_Check_Employees: %v", emp)
	}
	cs := codes(e, bid)
	if n := count(t, e, `SELECT count(*) FROM legacy_issues WHERE batch_id = $1 AND code = 'W_COMPETITOR'`, bid); n != 1 {
		t.Error("TestLegacy_Supplier_Competitor")
	}
	for _, c := range []string{"W_USERNAME_CHANGED", "W_LINKED_EXISTING", "E_ORG_UNMAPPED", "E_ORG_NO_POSITION", "E_REF_REJECTED", "E_NAME_4", "E_SERVICE_UNMAPPED",
		"W_DUPLICATE_PHONE", "W_STATE_DOWNGRADED", "W_CUSTOMER_AS_ORG", "W_ORG_NO_CONTACT", "W_PROJECT_CREDIT", "W_CREDIT_NOT_AUDITED", "W_DEFAULT_DURATION", "W_SALARY_TWO_VALUES", "W_ALLOWANCE_MONTHLY", "E_FILE_TYPE", "W_DEPARTED_SKIPPED", "E_MONEY_NEGATIVE"} {
		if cs[c] == 0 {
			t.Errorf("TestLegacy_Check_Codes: %s ما طلع (%v)", c, cs)
		}
	}
	if bk := fileRow(rep, "40_bookings.csv"); bk["create"] != 4.0 || bk["archive"] != 1.0 || bk["rejected"] != 1.0 {
		t.Errorf("TestLegacy_Check_Bookings: %v", bk)
	}
	if cr := fileRow(rep, "41_booking_crew.csv"); cr["create"] != 1.0 || cr["archive"] != 1.0 {
		t.Errorf("TestLegacy_Check_Crew: %v", cr)
	}
	todos := rep["todos"].(map[string]any)
	for _, k := range []string{"bookings_need_lines", "bookings_downgraded", "expenses_pending", "staff_no_password", "credits_open_old", "staff_access"} {
		if todos[k] == nil {
			t.Errorf("TestLegacy_Todos: %s فاضي (%v)", k, todos)
		}
	}
	// مقارنة الصلاحيات (12-10): دوره بالقديم ← شنو ياخذ بـv2، والإداري بلا ولا صلاحية = تنبيه
	if acc, _ := todos["staff_access"].([]any); len(acc) == 0 || !strings.Contains(fmt.Sprint(acc), "بالقديم: TECHNICIAN + LEADER | DRIVER") {
		t.Errorf("TestLegacy_AccessCompare: %v", acc)
	}
	if !strings.Contains(fmt.Sprint(rep["issues"]), "W_ACCESS_LOST") {
		t.Error("TestLegacy_AccessLost")
	}
	// الأخطاء كإكسل
	req := httptest.NewRequest("GET", "/api/v1/legacy/batches/"+bid+"/issues.csv", nil)
	req.Header.Set("Authorization", "Bearer "+O)
	w := httptest.NewRecorder()
	e.Srv.ServeHTTP(w, req)
	if w.Code != 200 || !bytes.HasPrefix(w.Body.Bytes(), []byte{0xEF, 0xBB, 0xBF}) || !strings.Contains(w.Body.String(), "E_NAME_4") {
		t.Errorf("TestLegacy_IssuesCSV: %d %q", w.Code, w.Body.String()[:min(200, w.Body.Len())])
	}

	// ── التطبيق ──
	e.Expect(staffTok, 404, "POST", "/api/v1/legacy/batches/"+bid+"/apply", nil, "TestLegacy_OwnerOnly_Apply")
	ap := e.Must(O, 200, "POST", "/api/v1/legacy/batches/"+bid+"/apply", nil)
	// ١٣ أسعار القديم ← بنود الخدمات (قرار دازاي 12-10): البند بخدمته وسعره، والسعر الوهمي (1) ما ينضاف
	var amt int64
	var mode string
	if err := e.DB.QueryRow(`SELECT i.mode, (p.params->>'amount')::bigint FROM service_price_items i JOIN service_prices p ON p.item_id = i.id
		JOIN services s ON s.id = i.service_id WHERE s.code = 'gps_install' AND i.name_ar = 'جهاز تتبع (تجربة)'`).Scan(&mode, &amt); err != nil || mode != "per_unit" || amt != 25000 {
		t.Errorf("TestLegacy_OldPricesToItems: %v %s %d", err, mode, amt)
	}
	if n := count(t, e, `SELECT count(*) FROM service_price_items WHERE name_ar IN ('كيبل كهرباء', 'كيبل')`); n != 0 {
		t.Errorf("TestLegacy_NoPlaceholderPrice (سعر 1 أو سعر شراء ما يصير بند): %d", n)
	}
	if count(t, e, `SELECT count(*) FROM legacy_issues WHERE batch_id = $1 AND phase = 'apply' AND code = 'W_PRICE_PLACEHOLDER'`, bid) != 0 ||
		count(t, e, `SELECT count(*) FROM legacy_issues WHERE batch_id = $1 AND phase = 'apply' AND code = 'E_SERVICE_UNMAPPED' AND old_id = 'SystemPriceCatalog:k2'`, bid) != 1 {
		t.Error("TestLegacy_OldPrices_Issues: معامل التسليك مو سعر وهمي، ورفض المنظومة بلا خدمة")
	}
	if count(t, e, `SELECT count(*) FROM legacy_records WHERE entity = 'service_prices_old' AND old_id = 'SystemPriceCatalog:k1'`) != 1 {
		t.Error("TestLegacy_WiringMultiplierArchived: معامل التسليك بالأرشيف (فاتورة الليدر تقراه)")
	}
	if ap["status"] != "applied" || ap["phase"] != "apply" {
		t.Fatalf("TestLegacy_Apply: %v", ap)
	}
	e.Expect(O, 400, "POST", "/api/v1/legacy/batches/"+bid+"/apply", nil, "TestLegacy_ApplyOnce")
	var ali, hash string
	var active bool
	e.DB.QueryRow(`SELECT id, password_hash, active FROM accounts WHERE username = 'ali'`).Scan(&ali, &hash, &active)
	if ali == "" || hash != legacy.NoPassword || !active {
		t.Fatalf("TestRule_0_2_NoPassword: %q %v", hash, active)
	}
	if e.Login("ali", legacy.NoPassword) != "" {
		t.Error("TestRule_0_2_NoPassword: دخل بلا كلمة سر")
	}
	var phone, email string
	e.DB.QueryRow(`SELECT phone, email FROM accounts WHERE id = $1`, ali).Scan(&phone, &email)
	if phone != "07701234567" || email != "ali@example.com" {
		t.Errorf("TestRule_5_1_Phone: %q %q", phone, email)
	}
	if count(t, e, `SELECT count(*) FROM accounts WHERE username = 'haider' AND NOT active AND deactivation_reason = 'ترك العمل'`) != 1 {
		t.Error("TestLegacy_Employee_Inactive")
	}
	if count(t, e, `SELECT count(*) FROM profile_photos p JOIN files f ON f.id = p.file_id AND f.app = 'profile' WHERE p.account_id = $1`, ali) != 1 {
		t.Error("TestLegacy_Employee_Photo")
	}
	if count(t, e, `SELECT count(*) FROM attendance_schedules WHERE account_id = $1 AND kind = 'fixed' AND start_min = 540 AND end_min = 1020 AND shift = 'morning'`, ali) != 1 {
		t.Error("TestLegacy_Employee_Schedule")
	}
	if count(t, e, `SELECT count(*) FROM employment_contracts WHERE account_id = $1 AND kind = 'open' AND starts_on = '2025-01-15'`, ali) != 1 {
		t.Error("TestLegacy_Employee_Contract")
	}
	if count(t, e, `SELECT count(*) FROM org_position_assignments a JOIN org_positions p ON p.id = a.position_id WHERE a.account_id = $1 AND p.code = 'ops_staff_member' AND a.active`, ali) != 1 {
		t.Error("TestLegacy_Assignment")
	}
	if count(t, e, `SELECT count(*) FROM authz_role_grants WHERE account_id = $1`, ali) != 0 {
		t.Error("TestRule_0_1_NoOldPermissions")
	}
	if count(t, e, `SELECT count(*) FROM payroll_salaries WHERE account_id = $1 AND amount = 750000 AND extract(day FROM valid_from) = 1`, ali) != 1 {
		t.Error("TestLegacy_Salary")
	}
	if count(t, e, `SELECT count(*) FROM payroll_config WHERE margin_pct = 25 AND leader_pct = 40 AND tech_pct = 60 AND noleader_pct = 35`) != 1 {
		t.Error("TestLegacy_PayrollConfig")
	}
	if count(t, e, `SELECT count(*) FROM payroll_fixed_costs WHERE name_ar = 'إيجار المكتب' AND amount = 1500000 AND extract(day FROM valid_from) = 1`) != 1 || count(t, e, `SELECT count(*) FROM payroll_fixed_costs`) != 1 {
		t.Error("TestLegacy_FixedCosts")
	}
	if count(t, e, `SELECT count(*) FROM legacy_records WHERE entity = 'payroll_fixed_costs' AND old_id = 'fc0'`) != 1 {
		t.Error("TestLegacy_FixedCosts_History")
	}
	if count(t, e, `SELECT count(*) FROM payroll_downtime WHERE start_date = '2026-03-01' AND end_date = '2026-03-05'`) != 1 {
		t.Error("TestLegacy_Downtime")
	}
	if count(t, e, `SELECT count(*) FROM remote_plans WHERE account_id = $1 AND required_hours = 40 AND hourly_rate = 5000`, ali) != 1 {
		t.Error("TestLegacy_RemotePlan")
	}
	if count(t, e, `SELECT count(*) FROM eval_standard_times st JOIN services s ON s.id = st.service_id AND s.code = 'gps_install' WHERE st.minutes = 90`) != 1 {
		t.Error("TestLegacy_StandardTime")
	}
	if count(t, e, `SELECT count(*) FROM customers WHERE phone = '07701111111' AND name = 'محمد علي حسن جاسم' AND notes LIKE '%https://maps.example/1%'`) != 1 {
		t.Error("TestLegacy_Customer")
	}
	if count(t, e, `SELECT count(*) FROM customers WHERE kind = 'org' AND vip AND vip_title = 'مدير عام'`) != 1 {
		t.Error("TestLegacy_Customer_OrgVIP")
	}
	if count(t, e, `SELECT count(*) FROM legacy_map WHERE entity = 'customers' AND old_id = 'c4' AND NOT created`) != 1 {
		t.Error("TestLegacy_Customer_DuplicatePhoneLinked")
	}
	// بروفة 12-07: الاسم المو رباعي بلا kind ← جهة باسم مسؤول «المسؤول» (چان E_NAME_4 ويجرّ حجوزاته)
	if count(t, e, `SELECT count(*) FROM customers WHERE phone = '07702222222' AND kind = 'org' AND contact_name = 'المسؤول'`) != 1 {
		t.Error("TestLegacy_Customer_NotFourPartIsOrg")
	}
	// الصف الحي المرفوض (حجز على زبون مرفوض) ينحفظ بالأرشيف — ما يختفي
	if count(t, e, `SELECT count(*) FROM legacy_records WHERE entity = 'bookings' AND old_id = 'b6'`) != 1 {
		t.Error("TestLegacy_RejectedLiveArchived")
	}
	// الآجل على حجز حي ← آجل حي بالجديد؛ آجل المشروع أرشيف بعنوان مقروء
	if count(t, e, `SELECT count(*) FROM credits c JOIN legacy_map m ON m.new_id = c.id::text AND m.old_id = 'cs1' WHERE c.amount = 100000 AND c.status = 'open'`) != 1 {
		t.Error("TestLegacy_Credit_Live")
	}
	if count(t, e, `SELECT count(*) FROM legacy_records WHERE entity = 'credits' AND old_id = 'cs2' AND title_ar LIKE '%500,000%' AND title_ar LIKE '%شركة النور%'`) != 1 {
		t.Error("TestLegacy_Credit_ProjectArchiveTitle")
	}

	// باقي الملفات الحية: المهارات، الموردين، المخزن، السيارات، الـGPS، الشكاوى
	if count(t, e, `SELECT count(*) FROM employee_skills es JOIN settings_items s ON s.id = es.skill_id AND s.name_ar = 'تنصيب كاميرات' WHERE es.account_id = $1 AND es.can_perform`, ali) != 1 {
		t.Error("TestLegacy_Skills")
	}
	if count(t, e, `SELECT count(*) FROM suppliers WHERE name_ar = 'شركة الأمان للتجهيزات' AND phone = '07705556666' AND status = 'active'`) != 1 || count(t, e, `SELECT count(*) FROM suppliers`) != 1 {
		t.Error("TestLegacy_Suppliers")
	}
	if count(t, e, `SELECT count(*) FROM stock_products p WHERE p.code = 'CAM-01' AND p.default_price = 45000 AND (SELECT sum(qty) FROM stock_moves m WHERE m.product_id = p.id) = 12`) != 1 {
		t.Error("TestLegacy_Stock")
	}
	if count(t, e, `SELECT count(*) FROM fleet_vehicles WHERE fuel = 'diesel' AND odometer = 150000 AND year = 2019`) != 1 {
		t.Error("TestLegacy_Vehicle")
	}
	if count(t, e, `SELECT count(*) FROM gps_devices d JOIN gps_sims s ON s.id = d.sim_id WHERE d.status = 'delivered' AND d.device_no = 'TK-9001' AND d.plan = 'y1' AND d.sub_end = '2027-01-01'`) != 1 {
		t.Error("TestLegacy_GPS")
	}
	if count(t, e, `SELECT count(*) FROM complaints c WHERE c.status = 'in_progress' AND c.booking_ref = 'RS1G' AND c.assignee_id = $1
		AND (SELECT count(*) FROM complaint_events ev WHERE ev.complaint_id = c.id) = 2`, ali) != 1 {
		t.Error("TestLegacy_Complaint")
	}
	if count(t, e, `SELECT count(*) FROM legacy_records WHERE entity IN ('complaints','complaint_events') AND old_id IN ('k2','ke2')`) != 2 {
		t.Error("TestLegacy_Complaint_History")
	}
	// الحجز المنجز: كادر، مراحل، تقرير، صورة — ويبين بتطبيق الحجوزات
	var b1 string
	e.DB.QueryRow(`SELECT new_id FROM legacy_map WHERE entity = 'bookings' AND old_id = 'b1'`).Scan(&b1)
	got := e.Must(O, 200, "GET", "/api/v1/bookings/"+b1, nil)
	if got["status"] != "done" || got["code"] != "RS1G" || got["total"] != 140000.0 || got["invoiceNo"] != nil || got["duration"] != 120.0 {
		t.Errorf("TestLegacy_Booking_Done: %v %v %v %v %v", got["status"], got["code"], got["total"], got["invoiceNo"], got["duration"])
	}
	if crew := got["crew"].([]any); len(crew) != 1 || crew[0].(map[string]any)["role"] != "leader" {
		t.Errorf("TestLegacy_Booking_Crew: %v", crew)
	}
	fld := got["field"].(map[string]any)
	if st := fld["stages"].([]any); len(st) != 2 || fld["report"] == nil || len(fld["photos"].([]any)) != 1 {
		t.Errorf("TestLegacy_Booking_Field: stages %d report %v photos %v", len(st), fld["report"], fld["photos"])
	}
	evs := got["events"].([]any)
	imported := false
	for _, ev := range evs {
		if ev.(map[string]any)["kind"] == "imported" {
			imported = true
		}
	}
	if !imported {
		t.Error("TestLegacy_Booking_ImportedEvent")
	}
	for old, want := range map[string]string{"b2": "new", "b4": "new"} {
		var st string
		e.DB.QueryRow(`SELECT b.status FROM legacy_map m JOIN bookings b ON b.id::text = m.new_id WHERE m.entity = 'bookings' AND m.old_id = $1`, old).Scan(&st)
		if st != want {
			t.Errorf("TestLegacy_Booking_State %s: %q", old, st)
		}
	}
	// التاريخ أرشيف ويبين بالبحث
	if recs := e.Must(O, 200, "GET", "/api/v1/legacy/records?q=RS3G", nil)["list"].([]any); len(recs) != 1 {
		t.Errorf("TestLegacy_Archive_Booking: %v", recs)
	}
	if n := count(t, e, `SELECT count(*) FROM legacy_records WHERE entity = 'booking_photos' AND old_id = 'ph2'`); n != 1 {
		t.Error("TestLegacy_Archive_BeforePhoto")
	}
	if f := e.Must(O, 200, "GET", "/api/v1/legacy/find?q=RS1G", nil)["list"].([]any); len(f) != 1 {
		t.Errorf("TestRule_5_6_OldCode: %v", f)
	}
	rc := e.Must(O, 200, "GET", "/api/v1/legacy/reconcile", nil)
	if len(rc["checks"].([]any)) == 0 {
		t.Error("TestLegacy_Reconcile")
	}
	if count(t, e, `SELECT count(*) FROM audit_log WHERE action = 'legacy.import' AND target_type = 'legacy_file'`) == 0 {
		t.Error("TestLegacy_Audit")
	}

	// ── ٧.٤ التكرار آمن: نفس الحزمة مرة ثانية ما تكرر ──
	snap := func() string {
		var s string
		e.DB.QueryRow(`SELECT concat_ws('/', (SELECT count(*) FROM accounts), (SELECT count(*) FROM customers), (SELECT count(*) FROM bookings), (SELECT count(*) FROM booking_crew),
			(SELECT count(*) FROM booking_stages), (SELECT count(*) FROM payroll_salaries), (SELECT count(*) FROM org_position_assignments), (SELECT count(*) FROM legacy_records), (SELECT count(*) FROM files),
			(SELECT count(*) FROM stock_moves), (SELECT count(*) FROM complaints), (SELECT count(*) FROM complaint_events), (SELECT count(*) FROM gps_devices), (SELECT count(*) FROM employee_skills),
			(SELECT count(*) FROM payroll_fixed_costs), (SELECT count(*) FROM payroll_downtime), (SELECT count(*) FROM remote_plans), (SELECT count(*) FROM eval_standard_times),
			(SELECT count(*) FROM credits), (SELECT count(*) FROM credit_payments), (SELECT count(*) FROM booking_audits))`).Scan(&s)
		return s
	}
	before := snap()
	rep2 := upload(t, e, O, 201, map[string][]byte{"avg-export.zip": z})
	e.Must(O, 200, "POST", "/api/v1/legacy/batches/"+rep2["id"].(string)+"/apply", nil)
	if after := snap(); after != before {
		t.Errorf("TestRule_0_10_Idempotent: %s → %s", before, after)
	}
	if emp := fileRow(rep2, "03_employees.csv"); emp["create"] != 0.0 || emp["same"].(float64) < 2 {
		t.Errorf("TestRule_0_10_Idempotent_Report: %v", emp)
	}

	// ── التحديث: الاسم بالقديم تغيّر ← يتحدث؛ والحجز (I) ما يتعدل ──
	p3 := basePkg()
	p3.csvs["03_employees.csv"][1][1] = "علي حسين كاظم الربيعي"
	p3.csvs["40_bookings.csv"][1][13] = "ملاحظة جديدة"
	rep3 := upload(t, e, O, 201, map[string][]byte{"avg-export.zip": p3.zip(t)})
	if emp := fileRow(rep3, "03_employees.csv"); emp["update"] != 1.0 {
		t.Errorf("TestLegacy_Update_Report: %v", emp)
	}
	if codes(e, rep3["id"].(string))["W_IMMUTABLE_CHANGED"] == 0 {
		t.Error("TestRule_7_4_ImmutableChanged")
	}
	e.Must(O, 200, "POST", "/api/v1/legacy/batches/"+rep3["id"].(string)+"/apply", nil)
	if count(t, e, `SELECT count(*) FROM profiles WHERE account_id = $1 AND full_name = 'علي حسين كاظم الربيعي'`, ali) != 1 {
		t.Error("TestLegacy_Update_Name")
	}

	// ── الفحص قبل التطبيق: عمود ناقص = الملف ينرفض والتطبيق ممنوع ──
	p4 := pkgB{csvs: map[string][][]string{"15_customers.csv": {{"old_id", "name", "vip"}, {"c9", "اسم رباعي كامل هنا", "false"}}}, noMan: true}
	bad := upload(t, e, O, 201, map[string][]byte{"15_customers.csv": csvBytes(p4.csvs["15_customers.csv"])})
	if bad["blocked"] != true || bad["canApply"] == true {
		t.Errorf("TestLegacy_MissingColumn_Block: %v", bad["blocked"])
	}
	if cs := codes(e, bad["id"].(string)); cs["B_HEADER"] != 2 || cs["B_NO_MANIFEST"] != 1 {
		t.Errorf("TestLegacy_MissingColumn_Codes: %v", cs)
	}
	e.Expect(O, 400, "POST", "/api/v1/legacy/batches/"+bad["id"].(string)+"/apply", nil, "TestLegacy_BlockedNoApply")

	// ── manifest بنسخة غلط = الحزمة كلها تنرفض ──
	p5 := basePkg()
	p5.man = map[string]any{"format_version": 2}
	if r5 := upload(t, e, O, 201, map[string][]byte{"x.zip": p5.zip(t)}); r5["blocked"] != true {
		t.Error("TestLegacy_FormatVersion")
	}

	// ── CSV واحد بالإكسل: فاصل ; وwindows-1256 وتاريخ غامض ──
	win := []byte("old_id;customer_code;name;phone;vip;created_at\r\nc20;120;")
	win = append(win, 0xE3, 0xCD, 0xE3, 0xCF, ' ', 0xDA, 0xE1, 0xED, ' ', 0xCD, 0xD3, 0xE4, ' ', 0xCC, 0xC7, 0xD3, 0xE3) // محمد علي حسن جاسم
	win = append(win, []byte(";7704444444;1;03/04/2026\r\n")...)
	r6 := upload(t, e, O, 201, map[string][]byte{"15_customers.csv": win})
	c6 := codes(e, r6["id"].(string))
	if c6["W_ENCODING_1256"] != 1 || c6["E_DATE_AMBIGUOUS"] != 1 {
		t.Errorf("TestRule_1_ExcelRoundTrip: %v", c6)
	}
}
