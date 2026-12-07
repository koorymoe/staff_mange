package migexport

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
)

// (ل) 12-07 مراجعة الأمان: خلية نص تبدي بـ= + - @ Tab CR ما تنقرا معادلة بالإكسل.
func TestCSVSafe(t *testing.T) {
	cases := map[string]string{
		"=cmd|' /C calc'!A0": "'=cmd|' /C calc'!A0",
		"+9647801110013":     "'+9647801110013",
		"-1+1":               "'-1+1",
		"@SUM(A1)":           "'@SUM(A1)",
		"\t=1":               "'\t=1",
		"'=already":          "''=already", // قابل للعكس: المستورد يشيل وحدة بس
		"'normal":            "'normal",
		"احمد":               "احمد",
		"07701234567":        "07701234567",
		"":                   "",
		"'":                  "'",
		"a=b":                "a=b",
		`{"a":1}`:            `{"a":1}`,
	}
	for in, want := range cases {
		if got := csvSafe(in); got != want {
			t.Errorf("csvSafe(%q) = %q، المطلوب %q", in, got, want)
		}
	}
}

// الحزمة الحقيقية: اسم زبون/ملاحظة بمعادلة يطلع بـ' قبله، والهاتف +964 (13 رقم) يتطابق ويا الزبون.
func TestExportNeutralisesFormulas_Live(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL (avgtest_mig)")
	}
	db := sqlx.MustConnect("postgres", url)
	defer db.Close()
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	clean := func() {
		db.MustExec(`DELETE FROM "Customer" WHERE id = 'mxsafe-c1'`)
	}
	clean()
	defer clean()
	db.MustExec(`INSERT INTO "Customer"(id, name, phone) VALUES ('mxsafe-c1', '=HYPERLINK("http://x","y")', '07801110013')`)
	e := &Exporter{DB: db}
	var buf bytes.Buffer
	if _, err := e.WriteCSV(context.Background(), &buf, "15_customers.csv", Options{Salaries: true}); err != nil {
		t.Fatal(err)
	}
	rd := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(buf.Bytes(), bom)))
	rd.FieldsPerRecord = -1
	recs, err := rd.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range recs[1:] {
		if r[0] == "mxsafe-c1" {
			found = true
			for i, v := range r {
				if strings.HasPrefix(v, "=") || strings.HasPrefix(v, "@") || strings.HasPrefix(v, "+") {
					t.Errorf("عمود %s يبدي بمعادلة: %q", recs[0][i], v)
				}
			}
			if !strings.Contains(strings.Join(r, ","), `'=HYPERLINK("http://x","y")`) {
				t.Errorf("الاسم ما انحفظ بـ' قبله: %v", r)
			}
		}
	}
	if !found {
		t.Fatal("الزبون ما طلع بالملف")
	}

	// np: ‎+964 7801110013 (13 رقم بعد التنظيف) = 07801110013 — نفس العقد ٥.١ والمستورد
	var got string
	if err := db.Get(&got, `SELECT `+np(`'+964 780 111 0013'`)); err != nil || got != "07801110013" {
		t.Errorf("np(+964…) = %q %v", got, err)
	}
	if err := db.Get(&got, `SELECT `+np(`'00964-780-111-0013'`)); err != nil || got != "07801110013" {
		t.Errorf("np(00964…) = %q %v", got, err)
	}

	// الـZIP كله: ولا خلية نص تبدي بـ= (فحص عام على كل الملفات)
	var zb bytes.Buffer
	if _, err := e.WriteZip(context.Background(), &zb, Options{Salaries: true}); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(zb.Bytes()), int64(zb.Len()))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if !strings.HasSuffix(f.Name, ".csv") {
			continue
		}
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		cr := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(b, bom)))
		cr.FieldsPerRecord = -1
		all, err := cr.ReadAll()
		if err != nil {
			t.Fatalf("%s: %v", f.Name, err)
		}
		for _, r := range all {
			for _, v := range r {
				if strings.HasPrefix(v, "=") || strings.HasPrefix(v, "@") {
					t.Errorf("%s: خلية تبدي بمعادلة %q", f.Name, v)
				}
			}
		}
	}
}

// (ل) 12-07 بروفة النقل ١: تعريفات المطابقة = تعريفات الجديد، وresolved_at بالشكاوي، وماكو صف 06 فاضي.
func TestRehearsalExportFixes_Live(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL (avgtest_mig)")
	}
	db := sqlx.MustConnect("postgres", url)
	defer db.Close()
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	const p = "mxrh-"
	clean := func() {
		db.MustExec(`DELETE FROM "Complaint" WHERE id LIKE 'mxrh-%'`)
		db.MustExec(`DELETE FROM "GpsDeviceRequest" WHERE id LIKE 'mxrh-%'`)
		db.MustExec(`DELETE FROM "GpsCustomer" WHERE id LIKE 'mxrh-%'`)
		db.MustExec(`DELETE FROM "OrgAssignment" WHERE id LIKE 'mxrh-%'`)
		db.MustExec(`DELETE FROM "OrgDivision" WHERE id LIKE 'mxrh-%'`)
		db.MustExec(`DELETE FROM "Customer" WHERE id LIKE 'mxrh-%'`)
		db.MustExec(`DELETE FROM "Employee" WHERE id LIKE 'mxrh-%'`)
	}
	clean()
	defer clean()
	e := &Exporter{DB: db}
	checks := func() map[string]any {
		t.Helper()
		m, err := e.Preview(context.Background(), Options{Salaries: true})
		if err != nil {
			t.Fatal(err)
		}
		return m.Checks
	}
	num := func(m map[string]any, k string) int64 {
		t.Helper()
		n, err := m[k].(interface{ Int64() (int64, error) }).Int64()
		if err != nil {
			t.Fatalf("%s: %v", k, err)
		}
		return n
	}
	before := checks()
	db.MustExec(`INSERT INTO "Employee"(id, name, username, status, role) VALUES ('mxrh-own', 'مالك تجربة', 'mxrh_own', 'ACTIVE', 'OWNER')`)
	db.MustExec(`INSERT INTO "Employee"(id, name, username, status) VALUES ('mxrh-act', 'شغال تجربة', 'mxrh_act', 'ACTIVE')`)
	db.MustExec(`INSERT INTO "Employee"(id, name, username, status, "suspendedAt") VALUES ('mxrh-sus', 'موقوف تجربة', 'mxrh_sus', 'SUSPENDED', now())`)
	db.MustExec(`INSERT INTO "OrgDivision"(id, name) VALUES ('mxrh-div', 'إدارة mxrh')`)
	for _, emp := range []string{"act", "sus"} {
		db.MustExec(`INSERT INTO "OrgAssignment"(id, "employeeId", "divisionId", position) VALUES ($1, $2, 'mxrh-div', 'MEMBER')`, p+"as-"+emp, p+emp)
	}
	db.MustExec(`INSERT INTO "GpsCustomer"(id, "fullName", phone) VALUES ('mxrh-gc', 'زبون جي بي اس', '07801119999')`)
	// معلّق بلا تواريخ (subscriptionStatus الافتراضي ACTIVE) + مسلّم فعال + مسلّم خالص
	db.MustExec(`INSERT INTO "GpsDeviceRequest"(id, "customerId", "employeeId", "purchaseType", "subscriptionType", status) VALUES ('mxrh-g1', 'mxrh-gc', 'mxrh-act', 'DEVICE_SIM', 'YEARLY', 'PENDING')`)
	db.MustExec(`INSERT INTO "GpsDeviceRequest"(id, "customerId", "employeeId", "purchaseType", "subscriptionType", status, "subscriptionStart", "subscriptionEnd") VALUES ('mxrh-g2', 'mxrh-gc', 'mxrh-act', 'DEVICE_SIM', 'YEARLY', 'DELIVERED', now() - interval '10 days', now() + interval '300 days')`)
	db.MustExec(`INSERT INTO "GpsDeviceRequest"(id, "customerId", "employeeId", "purchaseType", "subscriptionType", status, "subscriptionStart", "subscriptionEnd") VALUES ('mxrh-g3', 'mxrh-gc', 'mxrh-act', 'DEVICE_SIM', 'YEARLY', 'DELIVERED', now() - interval '400 days', now() - interval '35 days')`)
	db.MustExec(`INSERT INTO "Customer"(id, name, phone) VALUES ('mxrh-c', 'زبون شكوى تجربة رباعي', '07801118888')`)
	db.MustExec(`INSERT INTO "Complaint"(id, "customerId", description, "createdByEmployeeId", status, "resolvedAt") VALUES ('mxrh-k1', 'mxrh-c', 'شكوى محلولة تجربة', 'mxrh-act', 'RESOLVED', '2026-12-05 10:00:00')`)
	after := checks()
	for k, want := range map[string]int64{"employees_active": 1, "employees_with_position": 1, "gps_active_subscriptions": 1} {
		if d := num(after, k) - num(before, k); d != want {
			t.Errorf("%s زاد %d (المطلوب %d)", k, d, want)
		}
	}

	var buf bytes.Buffer
	if _, err := e.WriteCSV(context.Background(), &buf, "60_complaints.csv", Options{Salaries: true}); err != nil {
		t.Fatal(err)
	}
	cr := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(buf.Bytes(), bom)))
	all, err := cr.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	col := map[string]int{}
	for i, h := range all[0] {
		col[h] = i
	}
	got := ""
	for _, r := range all[1:] {
		if r[0] == "mxrh-k1" {
			got = r[col["resolved_at"]] + " " + r[col["scope"]]
		}
	}
	if got != "2026-12-05T13:00:00+03:00 live" {
		t.Errorf("الشكوى المحلولة بلا تدقيق: %q", got)
	}

	// 06 بلا CostConfig ولا MoneySplitConfig = ماكو صف (مو صف فاضي)
	var nCfg int
	db.Get(&nCfg, `SELECT (SELECT count(*) FROM "CostConfig" WHERE id = 1) + (SELECT count(*) FROM "MoneySplitConfig" WHERE id = 1)`)
	buf.Reset()
	fe, err := e.WriteCSV(context.Background(), &buf, "06_payroll_config.csv", Options{Salaries: true})
	if err != nil {
		t.Fatal(err)
	}
	if (nCfg == 0 && fe.Rows != 0) || (nCfg > 0 && fe.Rows != 1) {
		t.Errorf("06: %d صف والإعدادات %d", fe.Rows, nCfg)
	}
}
