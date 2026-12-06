package migexport

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
	"staffmange-api/internal/storage"
)

// الاختبارات الحية تحتاج TEST_DATABASE_URL = قاعدة avgtest_mig (خاصة بهالشغل).

func TestHeadersMatchContract(t *testing.T) {
	seen := map[string]bool{"00_files.csv": true}
	if got := strings.Join(header(filesIndexCols), ","); got != contractHeaders["00_files.csv"] {
		t.Errorf("00_files.csv: %s", got)
	}
	for i, s := range specs {
		if s.Num != i+1 {
			t.Errorf("%s: الترقيم لازم متسلسل (%d)", s.Name(), i+1)
		}
		want, ok := contractHeaders[s.Name()]
		if !ok {
			t.Errorf("%s مو بالعقد", s.Name())
			continue
		}
		if got := strings.Join(header(s.Cols), ","); got != want {
			t.Errorf("%s:\n got  %s\n want %s", s.Name(), got, want)
		}
		keys := map[string]bool{}
		for _, c := range s.Cols {
			if keys[c.Key] {
				t.Errorf("%s: العمود %s مكرر", s.Name(), c.Key)
			}
			keys[c.Key] = true
		}
		if s.Cols[0].Key != "old_id" {
			t.Errorf("%s: أول عمود لازم old_id", s.Name())
		}
		seen[s.Name()] = true
	}
	for name := range contractHeaders {
		if !seen[name] {
			t.Errorf("%s بالعقد بس ما يطلع", name)
		}
	}
	// ٠.٢: ماكو كلمة سر بأي ملف
	for _, s := range specs {
		if strings.Contains(strings.ToLower(s.SQL), "password") {
			t.Errorf("%s يقرا كلمة سر", s.Name())
		}
	}
	// ٠.٣: ملفات الرواتب بالضبط 05 06 07 08 11
	var sal []int
	for _, s := range specs {
		if s.Salary {
			sal = append(sal, s.Num)
		}
	}
	if fmt.Sprint(sal) != "[5 6 7 8 11]" {
		t.Errorf("ملفات الرواتب %v", sal)
	}
}

func TestFormatValue(t *testing.T) {
	ts := time.Date(2026, 12, 6, 18, 30, 0, 0, time.UTC)
	cases := []struct {
		k    kind
		v    any
		want string
		rnd  bool
	}{
		{kMoney, 750000.5, "750001", true},
		{kMoney, []byte("249999.49"), "249999", true},
		{kMoney, -0.5, "-1", true},
		{kMoney, int64(250000), "250000", false},
		{kTS, ts, "2026-12-06T21:30:00+03:00", false},
		{kDate, time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC), "2026-01-02", false},
		{kBool, true, "true", false},
		{kInt, []byte("12"), "12", false},
		{kNum, []byte("8.50"), "8.5", false},
		{kJSON, []byte(`{"a": 1,  "b": [1, 2]}`), `{"a":1,"b":[1,2]}`, false},
		{kText, []byte("07701234567"), "07701234567", false},
		{kText, nil, "", false},
	}
	for _, c := range cases {
		got, rnd, err := formatValue(c.k, c.v)
		if err != nil || got != c.want || rnd != c.rnd {
			t.Errorf("%v %v: %q %v %v (المطلوب %q %v)", c.k, c.v, got, rnd, err, c.want, c.rnd)
		}
	}
}

func TestParams(t *testing.T) {
	// 23:30 بغداد بآخر يوم من الشهر = 20:30 UTC — اليوم والشهر حسب بغداد
	p := newParams(time.Date(2026, 11, 30, 21, 30, 0, 0, time.UTC))
	if got := p.today.Format("2006-01-02"); got != "2026-12-01" {
		t.Errorf("today %s", got)
	}
	if got := p.attFrom.Format("2006-01-02"); got != "2026-10-01" {
		t.Errorf("attendance_from %s", got)
	}
	if got := p.evalNext.Format("2006-01-02"); got != "2027-01-01" {
		t.Errorf("eval_next %s", got)
	}
}

// ── حي ──

func liveDB(t *testing.T) *sqlx.DB {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL (avgtest_mig)")
	}
	db := sqlx.MustConnect("postgres", url)
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	return db
}

// tinyPNG صورة 1×1.
var tinyPNG, _ = base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==")

// ArabicName اسم بيه فارزة واقتباس وسطر جديد — يفحص RFC4180 والـBOM.
const arabicName = "أحمد، \"أبو علي\" الفني\nسطر ثاني"

type seed struct{ p, phone, custPhone string }

func seedData(t *testing.T, db *sqlx.DB, store storage.Store) seed {
	t.Helper()
	n := time.Now().UnixNano() % 1e7
	s := seed{p: fmt.Sprintf("mx%d-", n), phone: fmt.Sprintf("0770%07d", n), custPhone: fmt.Sprintf("0771 %03d %04d", n/10000, n%10000)}
	id := func(x string) string { return s.p + x }
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	jpg := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, []byte("fake-jpeg-body")...)
	if err := store.Put(context.Background(), "employees/"+id("e2")+".jpg", jpg, "image/jpeg"); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO "Employee"(id, name, username, phone, salary, "photoUrl", status) VALUES ($1, $2, $3, $5, 750000.5, $4, 'ACTIVE')`,
		id("e1"), arabicName, id("ahmed"), "/api/files/employees/"+id("missing")+".jpg", s.phone)
	exec(`INSERT INTO "Employee"(id, name, username, salary, "photoUrl", status) VALUES ($1, 'علي حسين', $2, 500000, $3, 'ACTIVE')`,
		id("e2"), id("ali"), "/api/files/employees/"+id("e2")+".jpg")
	exec(`INSERT INTO "OrgDivision"(id, name) VALUES ($1, $2)`, id("div"), "إدارة تجربة "+s.p)
	exec(`INSERT INTO "OrgUnit"(id, "divisionId", name) VALUES ($1, $2, 'وحدة تجربة')`, id("div.u"), id("div"))
	exec(`INSERT INTO "OrgAssignment"(id, "employeeId", "divisionId", "unitId", position, "allowanceIQD") VALUES ($1, $2, $3, $4, 'MEMBER', 25000)`,
		id("as1"), id("e1"), id("div"), id("div.u"))
	exec(`INSERT INTO "CostEmployee"("employeeId", salary) VALUES ($1, 760000)`, id("e1"))
	exec(`INSERT INTO "Customer"(id, name, phone) VALUES ($1, 'زبون تجربة رباعي الاسم', $2)`, id("c1"), s.custPhone)
	exec(`INSERT INTO "Booking"(id, code, "customerId", status) VALUES ($1, $2, $3, 'PENDING')`, id("b1"), id("B1"), id("c1"))
	exec(`INSERT INTO "Booking"(id, code, "customerId", status, "completedAt") VALUES ($1, $2, $3, 'COMPLETED', now() - interval '200 days')`, id("b2"), id("B2"), id("c1"))
	exec(`INSERT INTO "Booking"(id, code, "customerId", status, "completedAt") VALUES ($1, $2, $3, 'COMPLETED', now() - interval '200 days')`, id("b3"), id("B3"), id("c1"))
	exec(`INSERT INTO "BookingAssignment"(id, "bookingId", "employeeId", role) VALUES ($1, $2, $3, 'TECH_1')`, id("ba1"), id("b1"), id("e1"))
	exec(`INSERT INTO "CreditSale"(id, "bookingId", title, amount) VALUES ($1, $2, 'آجل تجربة', 100000)`, id("cr1"), id("b2"))
	exec(`INSERT INTO "CreditPayment"(id, "creditId", amount) VALUES ($1, $2, 40000)`, id("cp1"), id("cr1"))
	exec(`INSERT INTO "Product"(id, name, "imageBase64") VALUES ($1, $3, $2)`, id("p1"), "data:image/png;base64,"+base64.StdEncoding.EncodeToString(tinyPNG), "منتج تجربة "+s.p)
	return s
}

type unzipped struct {
	files map[string][]byte
	m     Manifest
}

func readZip(t *testing.T, b []byte) unzipped {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	u := unzipped{files: map[string][]byte{}}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(rc)
		rc.Close()
		u.files[f.Name] = data
	}
	if err := json.Unmarshal(u.files["manifest.json"], &u.m); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	return u
}

func readCSV(t *testing.T, name string, b []byte) [][]string {
	t.Helper()
	if !bytes.HasPrefix(b, bom) {
		t.Fatalf("%s بلا BOM", name)
	}
	r := csv.NewReader(bytes.NewReader(b[len(bom):]))
	r.FieldsPerRecord = -1
	recs, err := r.ReadAll()
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return recs
}

func rowByID(recs [][]string, oldID string) map[string]string {
	for _, r := range recs[1:] {
		if r[0] == oldID {
			m := map[string]string{}
			for i, k := range recs[0] {
				m[k] = r[i]
			}
			return m
		}
	}
	return nil
}

// countSQL عدد صفوف المصدر لكل ملف — لازم يساوي صفوف الملف.
var countSQL = map[string]string{
	"01_org_divisions.csv":          `SELECT count(*) FROM "OrgDivision"`,
	"02_org_units.csv":              `SELECT count(*) FROM "OrgUnit"`,
	"03_employees.csv":              `SELECT count(*) FROM "Employee"`,
	"04_org_assignments.csv":        `SELECT count(*) FROM "OrgAssignment"`,
	"05_employee_salaries.csv":      `SELECT count(*) FROM "Employee"`,
	"06_payroll_config.csv":         `SELECT 1`,
	"07_payroll_fixed_costs.csv":    `SELECT count(*) FROM "CostExpense"`,
	"08_payroll_downtime.csv":       `SELECT count(*) FROM "DowntimePeriod"`,
	"09_skills.csv":                 `SELECT count(*) FROM "Skill"`,
	"10_employee_skills.csv":        `SELECT count(*) FROM "EmployeeSkill"`,
	"11_remote_plans.csv":           `SELECT count(*) FROM "RemoteHoursPlan"`,
	"12_services.csv":               `SELECT count(*) FROM "Service"`,
	"13_service_prices_old.csv":     `SELECT (SELECT count(*) FROM "ServiceInvoiceOption") + (SELECT count(*) FROM "NetworkPriceItem") + (SELECT count(*) FROM "DecorRate") + (SELECT count(*) FROM "SystemPriceCatalog") + (SELECT count(*) FROM "StandardPrice") + (SELECT count(*) FROM "ServiceInvoiceRule")`,
	"14_service_standard_times.csv": `SELECT count(*) FROM "ServiceStandardTime"`,
	"15_customers.csv":              `SELECT count(*) FROM "Customer"`,
	"16_gps_customers.csv":          `SELECT count(*) FROM "GpsCustomer"`,
	"17_suppliers.csv":              `SELECT (SELECT count(*) FROM "Supplier") + (SELECT count(*) FROM "TechSupplier")`,
	"18_supplier_contacts.csv":      `SELECT (SELECT count(*) FROM "SupplierContact") + (SELECT count(*) FROM "SupplierRating")`,
	"19_stock_products.csv":         `SELECT (SELECT count(*) FROM "Material") + (SELECT count(*) FROM "Product")`,
	"20_stock_balances.csv":         `SELECT count(*) FROM "Material" WHERE "stockQty" IS NOT NULL`,
	"21_tool_items.csv": `SELECT count(DISTINCT k) FROM (SELECT lower(regexp_replace(btrim(name), '\s+', ' ', 'g')) AS k FROM "OnDemandTool"
		UNION ALL SELECT lower(regexp_replace(btrim(name), '\s+', ' ', 'g')) FROM "PersonalToolTemplateItem"
		UNION ALL SELECT lower(regexp_replace(btrim(name), '\s+', ' ', 'g')) FROM "TeamInventoryToolCatalog"
		UNION ALL SELECT lower(regexp_replace(btrim(name), '\s+', ' ', 'g')) FROM "PersonalTool") z WHERE k <> ''`,
	"22_tool_personal.csv":         `SELECT count(DISTINCT ("employeeId", lower(regexp_replace(btrim(name), '\s+', ' ', 'g')))) FROM "PersonalTool" WHERE btrim(name) <> ''`,
	"23_tool_custody.csv":          `SELECT count(*) FROM "ToolRequest" r JOIN "OnDemandTool" o ON o.id = r."toolId"`,
	"24_vehicles.csv":              `SELECT count(*) FROM "Vehicle"`,
	"25_vehicle_documents.csv":     `SELECT count(*) FROM "VehicleDocument"`,
	"26_vehicle_logs.csv":          `SELECT count(*) FROM "VehicleLog"`,
	"27_vehicle_parts.csv":         `SELECT count(*) FROM "VehiclePart"`,
	"28_vehicle_missions.csv":      `SELECT count(*) FROM "VehicleMission"`,
	"29_vehicle_incidents.csv":     `SELECT count(*) FROM "VehicleIncident"`,
	"30_vehicle_reservations.csv":  `SELECT count(*) FROM "VehicleBooking"`,
	"31_vehicle_daily.csv":         `SELECT (SELECT count(*) FROM "VehicleDailyRating") + (SELECT count(*) FROM "VehicleWashLog")`,
	"32_gps_sims.csv":              `SELECT count(*) FROM "SimCard"`,
	"33_gps_devices.csv":           `SELECT (SELECT count(*) FROM "GpsDeviceRequest") + (SELECT count(*) FROM "CustomerGpsInfo")`,
	"34_gps_prices.csv":            `SELECT count(*) FROM "GpsSubscriptionPrice"`,
	"35_gps_renewals.csv":          `SELECT count(*) FROM "GpsRenewalRequest"`,
	"36_gps_followups.csv":         `SELECT count(*) FROM "GpsRenewalFollowUp"`,
	"37_gps_maintenance.csv":       `SELECT count(*) FROM "GpsMaintenanceRequest"`,
	"38_quotations.csv":            `SELECT count(*) FROM "Quotation"`,
	"39_quotation_items.csv":       `SELECT count(*) FROM "QuotationItem" i JOIN "Quotation" q ON q.id = i."quotationId"`,
	"40_bookings.csv":              `SELECT count(*) FROM "Booking"`,
	"41_booking_crew.csv":          `SELECT (SELECT count(*) FROM "BookingAssignment") + (SELECT count(*) FROM "BookingVisitCrew" c JOIN "BookingVisit" v ON v.id = c."visitId")`,
	"42_booking_stages.csv":        `SELECT count(*) FROM "BookingStageProof"`,
	"43_booking_reports.csv":       `SELECT (SELECT count(*) FROM "WorkReport") + (SELECT count(*) FROM "BookingProgressReport") + (SELECT count(*) FROM "BookingSurveyReport")`,
	"44_booking_photos.csv":        `SELECT (SELECT count(*) FROM "WorkPhoto" WHERE btrim("fileKey") <> '') + (SELECT count(*) FROM "SurveyPhoto" WHERE "bookingId" IS NOT NULL AND btrim("fileKey") <> '') + (SELECT count(*) FROM "CustomerBookingPhoto" WHERE btrim(key) <> '')`,
	"45_booking_audits.csv":        `SELECT count(*) FROM "LeaderInvoice"`,
	"46_credits.csv":               `SELECT count(*) FROM "CreditSale"`,
	"47_credit_payments.csv":       `SELECT count(*) FROM "CreditPayment"`,
	"48_projects.csv":              `SELECT count(*) FROM "Project"`,
	"49_project_payments.csv":      `SELECT count(*) FROM "ProjectPayment"`,
	"50_project_events.csv":        `SELECT (SELECT count(*) FROM "ProjectStageLog") + (SELECT count(*) FROM "ProjectDelayReason")`,
	"51_expenses.csv":              `SELECT count(*) FROM "Expense"`,
	"52_petty_boxes.csv":           `SELECT count(*) FROM "RevolvingFund"`,
	"53_petty_moves.csv":           `SELECT count(*) FROM "RevolvingFundTxn"`,
	"54_vouchers.csv":              `SELECT count(*) FROM "PaymentVoucher"`,
	"55_leave_balances.csv":        `SELECT count(*) FROM "Employee"`,
	"56_leave_requests.csv":        `SELECT count(*) FROM "LeaveRequest"`,
	"57_late_excuses.csv":          `SELECT count(*) FROM "LateExcuse"`,
	"58_attendance.csv":            `SELECT count(*) FROM "Attendance" WHERE ("checkIn"::timestamptz AT TIME ZONE 'Asia/Baghdad')::date >= $1::date`,
	"59_remote_sessions.csv":       `SELECT count(*) FROM "RemoteWorkEntry"`,
	"60_complaints.csv":            `SELECT count(*) FROM "Complaint"`,
	"61_complaint_events.csv":      `SELECT count(*) FROM "ComplaintEvent"`,
	"62_quality_followups.csv":     `SELECT count(*) FROM "QualityFollowUp"`,
	"63_maintenance_contracts.csv": `SELECT count(*) FROM "MaintenanceContract"`,
	"64_eval_ratings.csv":          `SELECT (SELECT count(*) FROM "CrewRating") + (SELECT count(*) FROM "StaffRating")`,
	"65_eval_tasks.csv":            `SELECT count(*) FROM "ExtraTask"`,
	"66_eval_reports.csv":          `SELECT count(*) FROM "DailyWorkReport"`,
	"67_it_assets.csv":             `SELECT (SELECT count(*) FROM "ItAsset") + (SELECT count(*) FROM "ItAssetLog")`,
	"68_repair_tickets.csv":        `SELECT count(*) FROM "DeviceMaintenanceTicket"`,
}

func TestExportZip_Live(t *testing.T) {
	db := liveDB(t)
	store, err := storage.NewLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := seedData(t, db, store)
	id := func(x string) string { return s.p + x }
	e := &Exporter{DB: db, Store: store}

	var buf bytes.Buffer
	m, err := e.WriteZip(context.Background(), &buf, Options{Salaries: true, Binaries: true, ByID: id("e1")})
	if err != nil {
		t.Fatal(err)
	}
	u := readZip(t, buf.Bytes())
	if u.m.FormatVersion != 1 || u.m.Format != "avg-csv-export" || !u.m.IncludesSalaries || u.m.ExportedBy.Name != arabicName {
		t.Errorf("manifest: %+v", u.m)
	}
	if len(u.m.Files) != len(specs)+1 || len(m.Files) != len(u.m.Files) {
		t.Fatalf("عدد الملفات %d", len(u.m.Files))
	}
	if _, err := time.Parse(time.RFC3339, u.m.Cutover.AsOf); err != nil || !strings.HasSuffix(u.m.Cutover.AsOf, "+03:00") {
		t.Errorf("as_of %q", u.m.Cutover.AsOf)
	}
	recs := map[string][][]string{}
	for _, fe := range u.m.Files {
		data, ok := u.files[fe.Name]
		if !ok {
			t.Errorf("%s مو بالـZIP", fe.Name)
			continue
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != fe.SHA256 || int64(len(data)) != fe.Bytes {
			t.Errorf("%s: البصمة/الحجم ما يطابق manifest", fe.Name)
		}
		r := readCSV(t, fe.Name, data)
		if strings.Join(r[0], ",") != contractHeaders[fe.Name] {
			t.Errorf("%s: العناوين %v", fe.Name, r[0])
		}
		if len(r)-1 != fe.Rows {
			t.Errorf("%s: %d صف والـmanifest %d", fe.Name, len(r)-1, fe.Rows)
		}
		if fe.Live != nil && *fe.Live+*fe.History != fe.Rows {
			t.Errorf("%s: live+history ≠ rows", fe.Name)
		}
		if !bytes.Contains(data, []byte("\r\n")) {
			t.Errorf("%s: نهاية السطر لازم CRLF", fe.Name)
		}
		recs[fe.Name] = r
		if q, ok := countSQL[fe.Name]; ok {
			var n int
			var err error
			if strings.Contains(q, "$1") {
				err = db.Get(&n, q, u.m.Cutover.AttendanceFrom)
			} else {
				err = db.Get(&n, q)
			}
			if err != nil {
				t.Fatalf("%s: %v", fe.Name, err)
			}
			if n != fe.Rows {
				t.Errorf("%s: الملف %d صف والجدول %d", fe.Name, fe.Rows, n)
			}
		} else if fe.Name != "00_files.csv" {
			t.Errorf("%s بلا فحص عدد", fe.Name)
		}
	}

	// العربي يرجع حرفياً (فارزة + اقتباس + سطر جديد) والهاتف نص
	emp := rowByID(recs["03_employees.csv"], id("e1"))
	if emp == nil || emp["name"] != arabicName || emp["phone"] != s.phone || emp["status"] != "ACTIVE" {
		t.Errorf("الموظف: %v", emp)
	}
	if emp["photo_file_old_id"] != "Employee:"+id("e1")+":photo" {
		t.Errorf("صورة الموظف %q", emp["photo_file_old_id"])
	}
	if _, err := time.Parse(time.RFC3339, emp["created_at"]); err != nil || !strings.HasSuffix(emp["created_at"], "+03:00") {
		t.Errorf("created_at %q", emp["created_at"])
	}
	// الرواتب: دينار صحيح (النص لفوگ) والعلاوة الساري
	sal := rowByID(recs["05_employee_salaries.csv"], id("e1"))
	if sal == nil || sal["salary"] != "750001" || sal["cost_salary"] != "760000" || sal["position_allowance"] != "25000" {
		t.Errorf("الراتب: %v", sal)
	}
	for _, fe := range u.m.Files {
		if fe.Name == "05_employee_salaries.csv" && fe.RoundedMoney < 1 {
			t.Error("rounded_money لازم يعد الراتب المقرّب")
		}
	}
	// scope الحجوزات: المعلّق حي، المنجز القديم بآجل مفتوح حي، المنجز القديم بلاه أرشيف
	for code, want := range map[string]string{"b1": "live", "b2": "live", "b3": "history"} {
		if r := rowByID(recs["40_bookings.csv"], id(code)); r == nil || r["scope"] != want {
			t.Errorf("حجز %s: %v (المطلوب %s)", code, r, want)
		}
	}
	if r := rowByID(recs["41_booking_crew.csv"], id("ba1")); r == nil || r["scope"] != "live" || r["role"] != "TECH_1" {
		t.Errorf("الكادر: %v", r)
	}
	if r := rowByID(recs["46_credits.csv"], id("cr1")); r == nil || r["scope"] != "live" || r["paid_total"] != "40000" {
		t.Errorf("الآجل: %v", r)
	}
	if r := rowByID(recs["04_org_assignments.csv"], id("as1")); r == nil || r["scope"] != "live" || r["unit_old_id"] != id("div.u") {
		t.Errorf("المنصب: %v", r)
	}

	// الملفات الثنائية: الموجود بالحزمة وبصمته صح، والمفقود missing ويا سبب
	idx := recs["00_files.csv"]
	prod := rowByID(idx, "Product:"+id("p1"))
	if prod == nil || prod["missing"] != "false" || prod["source"] != "base64" || prod["content_type"] != "image/png" {
		t.Fatalf("صورة المنتج: %v", prod)
	}
	if got := u.files[prod["zip_path"]]; !bytes.Equal(got, tinyPNG) {
		t.Errorf("بايتات صورة المنتج بالـZIP (%s)", prod["zip_path"])
	}
	sum := sha256.Sum256(tinyPNG)
	if prod["sha256"] != hex.EncodeToString(sum[:]) || prod["size_bytes"] != fmt.Sprint(len(tinyPNG)) {
		t.Errorf("بصمة صورة المنتج %v", prod)
	}
	if p := rowByID(recs["19_stock_products.csv"], "Product:"+id("p1")); p == nil || p["image_file_old_id"] != "Product:"+id("p1") {
		t.Errorf("المنتج: %v", p)
	}
	ph := rowByID(idx, "Employee:"+id("e2")+":photo")
	if ph == nil || ph["missing"] != "false" || ph["source"] != "local" || ph["content_type"] != "image/jpeg" || u.files[ph["zip_path"]] == nil {
		t.Errorf("صورة الموظف الموجودة: %v", ph)
	}
	miss := rowByID(idx, "Employee:"+id("e1")+":photo")
	if miss == nil || miss["missing"] != "true" || u.files[miss["zip_path"]] != nil {
		t.Errorf("الصورة المفقودة: %v", miss)
	}
	found := false
	for _, mb := range u.m.Binaries.Missing {
		found = found || mb.FileOldID == "Employee:"+id("e1")+":photo"
	}
	if !found {
		t.Error("الصورة المفقودة لازم بـmanifest.binaries.missing")
	}
	if u.m.Checks["employees_active"] == nil || u.m.Checks["salaries_total"] == nil {
		t.Errorf("checks: %v", u.m.Checks)
	}
}

func TestExportWithoutSalaries_Live(t *testing.T) {
	db := liveDB(t)
	e := &Exporter{DB: db}
	var buf bytes.Buffer
	if _, err := e.WriteZip(context.Background(), &buf, Options{}); err != nil {
		t.Fatal(err)
	}
	u := readZip(t, buf.Bytes())
	if u.m.IncludesSalaries {
		t.Error("includes_salaries لازم false")
	}
	if _, ok := u.m.Checks["salaries_total"]; ok {
		t.Error("مجموع الرواتب طلع بلا إذن")
	}
	for _, s := range specs {
		_, in := u.files[s.Name()]
		if s.Salary && in {
			t.Errorf("%s طلع بلا إذن رواتب", s.Name())
		}
		if !s.Salary && !in {
			t.Errorf("%s ناقص", s.Name())
		}
	}
	for name := range u.files {
		if strings.HasPrefix(name, "files/") {
			t.Errorf("%s: binaries=false وطلع ملف", name)
		}
	}
	if _, err := e.WriteCSV(context.Background(), io.Discard, "05_employee_salaries.csv", Options{}); err != ErrSalaryFile {
		t.Errorf("ملف الرواتب بلا إذن: %v", err)
	}
	if _, err := e.WriteCSV(context.Background(), io.Discard, "99_nothing.csv", Options{Salaries: true}); err != ErrUnknownFile {
		t.Errorf("ملف مو معروف: %v", err)
	}
	m, err := e.Preview(context.Background(), Options{})
	if err != nil || !m.Preview || len(m.Files) != len(Files(false)) {
		t.Errorf("المعاينة: %v %d", err, len(m.Files))
	}
}
