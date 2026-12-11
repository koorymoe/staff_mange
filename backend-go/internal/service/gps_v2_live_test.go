package service

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
)

// المرحلة ٦ز (12-11): اشتراكات الـGPS بقواعد v2 — مقارنة فقط.
func TestGpsV2Live(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود")
	}
	db := sqlx.MustConnect("postgres", dsn)
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	cleanup := func() {
		db.Exec(`DELETE FROM "GpsRenewalFollowUp" WHERE id LIKE 'gv2_%'`)
		db.Exec(`DELETE FROM "GpsDeviceRequest" WHERE id LIKE 'gv2_%'`)
		db.Exec(`DELETE FROM "SimCard" WHERE id LIKE 'gv2_%'`)
		db.Exec(`DELETE FROM "GpsCustomer" WHERE id LIKE 'gv2_%'`)
		db.Exec(`DELETE FROM "Customer" WHERE id LIKE 'gv2_%'`)
		db.Exec(`DELETE FROM "Employee" WHERE id LIKE 'gv2_%'`)
	}
	cleanup()
	t.Cleanup(func() { cleanup(); db.Close() })

	db.MustExec(`INSERT INTO "Employee" (id, name, username, password, role, status) VALUES ('gv2_e', 'gv2_e', 'gv2_e', 'x', 'SALES', 'ACTIVE')`)
	db.MustExec(`INSERT INTO "GpsCustomer" (id, "fullName", phone, "createdAt") VALUES
		('gv2_c1', 'gv2_c1', '07700000991', now()), ('gv2_c2', 'gv2_c2', '07700000992', now()), ('gv2_c3', 'gv2_c3', '07700000993', now())`)
	db.MustExec(`INSERT INTO "Customer" (id, "customerCode", name, phone, "createdAt") VALUES ('gv2_cu', 990991, 'زبون مكرر', '+964 770 000 0991', now())`)
	db.MustExec(`INSERT INTO "SimCard" (id, "simNumber", operator, status, "createdAt") VALUES
		('gv2_s1', 'gv2_s1', 'ZAIN', 'IN_USE', now()), ('gv2_s2', 'gv2_s2', 'ZAIN', 'IN_USE', now())`)
	now := `now() AT TIME ZONE 'UTC'`
	// d1: سُلّم أمس بلا رقم جهاز · d2: منتهٍ من ٥٠ يوماً بلا اتصال · d3: رفض قبل ٤٥ يوماً والشريحة بعدها «مستعملة»
	db.MustExec(`INSERT INTO "GpsDeviceRequest" (id, "customerId", "employeeId", "purchaseType", "subscriptionType", status,
			"simCardId", "gpsNumber", "subscriptionEnd", "deliveredAt", "isChecked", "isActivated", "isDelivered", "createdAt") VALUES
		('gv2_d1', 'gv2_c1', 'gv2_e', 'DEVICE_ONLY', 'YEARLY', 'DELIVERED', NULL, NULL, ` + now + ` + interval '300 days', ` + now + ` - interval '1 day', true, true, true, now()),
		('gv2_d2', 'gv2_c2', 'gv2_e', 'DEVICE_SIM', 'THREE_MONTHS', 'DELIVERED', 'gv2_s1', 'G2', ` + now + ` - interval '50 days', ` + now + ` - interval '140 days', true, true, true, now()),
		('gv2_d3', 'gv2_c3', 'gv2_e', 'DEVICE_SIM', 'THREE_MONTHS', 'DELIVERED', 'gv2_s2', 'G3', ` + now + ` - interval '100 days', ` + now + ` - interval '190 days', true, true, true, now())`)
	db.MustExec(`INSERT INTO "GpsRenewalFollowUp" (id, "deviceRequestId", "customerId", outcome, "calledAt") VALUES
		('gv2_f1', 'gv2_d3', 'gv2_c3', 'REFUSED', now() - interval '45 days')`)

	s := &MoneyAuditService{db: db}
	sec := s.gpsV2(time.Now().AddDate(0, 0, -30), time.Now().AddDate(0, 0, 1))
	got := map[string][]string{}
	for _, c := range sec.Checks {
		for _, it := range c.Items {
			if strings.HasPrefix(it.Ref, "gv2_") {
				got[c.Key] = append(got[c.Key], it.Ref)
			}
		}
	}
	want := map[string]string{
		"gps_v2_delivered_no_number": "gv2_c1",
		"gps_v2_call_due":            "gv2_c2",
		"gps_v2_burn_unmarked":       "gv2_s2",
		"gps_v2_customer_twice":      "gv2_c1",
	}
	for k, w := range want {
		if strings.Join(got[k], ",") != w {
			t.Errorf("%s: المتوقع %s، والناتج %v", k, w, got[k])
		}
	}
}
