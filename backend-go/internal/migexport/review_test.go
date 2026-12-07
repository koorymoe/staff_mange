package migexport

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"runtime/debug"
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

// (ل) 12-07 بروفة النقل: git_commit ما يطلع «unknown» إذا أكو مصدر، والشجرة المعدلة تنكتب -dirty.
func TestCommitFrom(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	rev := []debug.BuildSetting{{Key: "vcs.revision", Value: "abc123"}}
	dirty := append(rev, debug.BuildSetting{Key: "vcs.modified", Value: "true"})
	cases := []struct {
		stamped string
		set     []debug.BuildSetting
		env     map[string]string
		want    string
	}{
		{"", nil, nil, "unknown"},
		{"", nil, map[string]string{"RENDER_GIT_COMMIT": "r1"}, "r1"},
		{"", nil, map[string]string{"GIT_COMMIT": " g1 ", "RENDER_GIT_COMMIT": "r1"}, "g1"},
		{"", rev, map[string]string{"GIT_COMMIT": "g1"}, "abc123"},
		{"", dirty, nil, "abc123-dirty"},
		{"stamp9", dirty, map[string]string{"GIT_COMMIT": "g1"}, "stamp9"},
	}
	for _, c := range cases {
		if got := commitFrom(c.stamped, c.set, env(c.env)); got != c.want {
			t.Errorf("commitFrom(%q, %v, %v) = %q، المطلوب %q", c.stamped, c.set, c.env, got, c.want)
		}
	}
}

// كلمات الجهة لازم مكتوبة بالشكل الموحد (بلا «ال» وبلا أ/إ/آ/ى وبلا ه بالآخر) وإلا ما تطابق أبد.
func TestOrgWordsNormalised(t *testing.T) {
	seen := map[string]bool{}
	for _, w := range orgWords {
		if strings.HasPrefix(w, "ال") || strings.ContainsAny(w, "أإآى '") || strings.HasSuffix(w, "ه") || seen[w] {
			t.Errorf("كلمة الجهة %q مو موحدة أو مكررة", w)
		}
		seen[w] = true
	}
}

// (ل) 12-07 بروفة النقل ٢: WAITING وPARTIAL يطلعون live بحالتهم الحقيقية ويا أدلتهم، المطابقة
// تحسب PARTIAL ويا IN_PROGRESS، والزبون الجهة ينقترح org (وcontact_name فاضي).
func TestRehearsal2Export_Live(t *testing.T) {
	db := liveDB(t)
	clean := func() {
		db.MustExec(`DELETE FROM "WorkReport" WHERE id LIKE 'mxr2-%'`)
		db.MustExec(`DELETE FROM "Booking" WHERE id LIKE 'mxr2-%'`)
		db.MustExec(`DELETE FROM "Customer" WHERE id LIKE 'mxr2-%'`)
		db.MustExec(`DELETE FROM "Employee" WHERE id LIKE 'mxr2-%'`)
	}
	clean()
	t.Cleanup(clean)
	e := &Exporter{DB: db}
	open := func() map[string]int64 {
		t.Helper()
		m, err := e.Preview(context.Background(), Options{})
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]int64{}
		for k, v := range m.Checks["bookings_open_by_status"].(map[string]any) {
			n, _ := v.(interface{ Int64() (int64, error) }).Int64()
			out[k] = n
		}
		return out
	}
	before := open()
	names := map[string]string{
		"c1": "مطعم الضيافة",
		"c2": "شركه النور للتجارة العامة", // رباعي بس جهة، وه بدل ة
		"c3": "الصيدلية المركزية",
		"c4": "جامع حسن علي محمد", // جامع = اسم شخص هنا
		"c5": "سيف علي",           // مو رباعي وماكو كلمة جهة — يبقى فاضي (المستورد يقرر)
		"c6": "مستشفى الأمل",      // ى بالآخر
	}
	i := 0
	for k, n := range names {
		i++
		db.MustExec(`INSERT INTO "Customer"(id, name, phone) VALUES ($1, $2, $3)`, "mxr2-"+k, n, fmt.Sprintf("0780222%04d", i))
	}
	db.MustExec(`INSERT INTO "Employee"(id, name, username, status) VALUES ('mxr2-e', 'ليدر تجربة', 'mxr2_e', 'ACTIVE')`)
	db.MustExec(`INSERT INTO "Booking"(id, code, "customerId", status, "waitingSince") VALUES ('mxr2-bw', 'MXR2W', 'mxr2-c1', 'WAITING', '2026-12-01 09:00:00')`)
	db.MustExec(`INSERT INTO "Booking"(id, code, "customerId", status, "startedAt", "partialCount") VALUES ('mxr2-bp', 'MXR2P', 'mxr2-c2', 'PARTIAL', '2026-12-02 06:00:00', 1)`)
	db.MustExec(`INSERT INTO "WorkReport"(id, "bookingId", "employeeId", "workStatus", "stopReason") VALUES ('mxr2-wr', 'mxr2-bp', 'mxr2-e', 'STOPPED', 'باقي يوم شغل')`)

	after := open()
	if _, ok := after["PARTIAL"]; ok {
		t.Errorf("PARTIAL لازم ينعد ويا IN_PROGRESS: %v", after)
	}
	if d := after["IN_PROGRESS"] - before["IN_PROGRESS"]; d != 1 {
		t.Errorf("IN_PROGRESS زاد %d (المطلوب 1)", d)
	}
	if d := after["WAITING"] - before["WAITING"]; d != 1 {
		t.Errorf("WAITING زاد %d (المطلوب 1)", d)
	}

	read := func(name string) map[string]map[string]string {
		t.Helper()
		var buf bytes.Buffer
		if _, err := e.WriteCSV(context.Background(), &buf, name, Options{}); err != nil {
			t.Fatal(err)
		}
		all, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(buf.Bytes(), bom))).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]map[string]string{}
		for _, r := range all[1:] {
			m := map[string]string{}
			for j, h := range all[0] {
				m[h] = r[j]
			}
			out[r[0]] = m
		}
		return out
	}
	b := read("40_bookings.csv")
	if w := b["mxr2-bw"]; w["scope"] != "live" || w["status_old"] != "WAITING" || w["waiting_since"] != "2026-12-01T12:00:00+03:00" {
		t.Errorf("حجز الانتظار: %v %v %v", w["scope"], w["status_old"], w["waiting_since"])
	}
	if p := b["mxr2-bp"]; p["scope"] != "live" || p["status_old"] != "PARTIAL" || p["started_at"] == "" {
		t.Errorf("حجز الإنجاز الجزئي: %v %v %v", p["scope"], p["status_old"], p["started_at"])
	}
	if r := read("43_booking_reports.csv")["mxr2-wr"]; r["scope"] != "live" || r["work_status"] != "STOPPED" || r["stop_reason"] != "باقي يوم شغل" {
		t.Errorf("تقرير الإنجاز الجزئي: %v", r)
	}

	c := read("15_customers.csv")
	want := map[string]bool{"c1": true, "c2": true, "c3": true, "c4": false, "c5": false, "c6": true}
	for k, org := range want {
		r := c["mxr2-"+k]
		if org && r["kind"] != "org" {
			t.Errorf("%s «%s» لازم org: kind=%q", k, names[k], r["kind"])
		}
		if !org && r["kind"] != "" {
			t.Errorf("%s «%s» مو جهة: kind=%q", k, names[k], r["kind"])
		}
		if r["contact_name"] != "" { // القديم ما بيه مسؤول — ما نخترع اسم
			t.Errorf("%s: contact_name لازم فاضي: %q", k, r["contact_name"])
		}
	}
}
