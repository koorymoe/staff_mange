package migexport

import (
	"bytes"
	"context"
	"encoding/csv"
	"os"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
)

// (ل) 12-07 مراجعة الأمان المستقلة: credentials_message (يوزر وباسورد منصة التتبع مال الزبون)
// ما يطلع بالتصدير أبداً — العمود يبقى بالعنوان (العقد ثابت) وقيمته فاضية.
func TestGpsCredentialsNeverExported_Live(t *testing.T) {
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
		db.MustExec(`DELETE FROM "GpsDeviceRequest" WHERE id LIKE 'mxcr-%'`)
		db.MustExec(`DELETE FROM "GpsCustomer" WHERE id LIKE 'mxcr-%'`)
		db.MustExec(`DELETE FROM "Employee" WHERE id LIKE 'mxcr-%'`)
	}
	clean()
	defer clean()
	const secret = "user: zabon77 / pass: S3cret!x"
	db.MustExec(`INSERT INTO "Employee"(id, name, username, status) VALUES ('mxcr-e', 'موظف تجربة', 'mxcr_e', 'ACTIVE')`)
	db.MustExec(`INSERT INTO "GpsCustomer"(id, "fullName", phone) VALUES ('mxcr-gc', 'زبون تجربة', '07801117777')`)
	db.MustExec(`INSERT INTO "GpsDeviceRequest"(id, "customerId", "employeeId", "purchaseType", "subscriptionType", status, "credentialsMessage", "residenceCardNumber")
		VALUES ('mxcr-g', 'mxcr-gc', 'mxcr-e', 'DEVICE_SIM', 'YEARLY', 'DELIVERED', $1, 'RC-123')`, secret)
	e := &Exporter{DB: db}
	var buf bytes.Buffer
	if _, err := e.WriteCSV(context.Background(), &buf, "33_gps_devices.csv", Options{Salaries: true}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "S3cret") || strings.Contains(buf.String(), "zabon77") {
		t.Fatal("باسورد الزبون طلع بالتصدير")
	}
	cr := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(buf.Bytes(), bom)))
	all, err := cr.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	ci, ri := -1, -1
	for i, h := range all[0] {
		switch h {
		case "credentials_message":
			ci = i
		case "residence_card_number":
			ri = i
		}
	}
	if ci < 0 || ri < 0 {
		t.Fatalf("العنوان تغيّر (العقد ثابت): %v", all[0])
	}
	found := false
	for _, r := range all[1:] {
		if r[0] == "mxcr-g" {
			found = true
			if r[ci] != "" {
				t.Errorf("credentials_message مو فاضي: %q", r[ci])
			}
			if r[ri] != "RC-123" {
				t.Errorf("residence_card_number: %q", r[ri])
			}
		}
	}
	if !found {
		t.Fatal("الجهاز ما طلع")
	}
}
