package service

import (
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
)

// المرحلة ٦و (12-11): السيارات بقواعد v2 — مقارنة فقط.
func TestFleetV2Live(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود")
	}
	db := sqlx.MustConnect("postgres", dsn)
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	cleanup := func() {
		db.Exec(`DELETE FROM "VehicleLog" WHERE id LIKE 'fv2_%'`)
		db.Exec(`DELETE FROM "VehicleMission" WHERE id LIKE 'fv2_%'`)
		db.Exec(`DELETE FROM "VehicleBooking" WHERE id LIKE 'fv2_%'`)
		db.Exec(`DELETE FROM "VehicleDocument" WHERE id LIKE 'fv2_%'`)
		db.Exec(`DELETE FROM "VehicleDriver" WHERE "employeeId" LIKE 'fv2_%'`)
		db.Exec(`DELETE FROM "Vehicle" WHERE id LIKE 'fv2_%'`)
		db.Exec(`DELETE FROM "Employee" WHERE id LIKE 'fv2_%'`)
	}
	cleanup()
	t.Cleanup(func() { cleanup(); db.Close() })

	db.MustExec(`INSERT INTO "Employee" (id, name, username, password, role, status) VALUES
		('fv2_d', 'fv2_d', 'fv2_d', 'x', 'TECHNICIAN', 'ACTIVE')`)
	db.MustExec(`INSERT INTO "Vehicle" (id, name, "plateNumber", "isActive", "currentOdometer", "createdAt") VALUES
		('fv2_v1', 'fv2_car1', 'FV2-1', true, 4000, now()), ('fv2_v2', 'fv2_car2', 'FV2-2', false, 0, now())`)
	now := `now() AT TIME ZONE 'UTC'`
	// m1: طبيعي بحجز موافق · m2: بدأ بعداد أقل من نهاية m1، و٢٩٥٠ كم، بلا حجز · m3: مفتوح من ٣٠ ساعة بلا حجز
	db.MustExec(`INSERT INTO "VehicleMission" (id, "vehicleId", "driverId", purpose, destination, "startedAt", "endedAt",
			"startOdometer", "endOdometer", "distanceKm", status, "createdAt") VALUES
		('fv2_m1', 'fv2_v1', 'fv2_d', 'نقل', 'بغداد', ` + now + ` - interval '3 days', ` + now + ` - interval '3 days' + interval '2 hours', 1000, 1100, 100, 'COMPLETED', now()),
		('fv2_m2', 'fv2_v1', 'fv2_d', 'نقل', 'البصرة', ` + now + ` - interval '2 days', ` + now + ` - interval '2 days' + interval '9 hours', 1050, 4000, 2950, 'COMPLETED', now()),
		('fv2_m3', 'fv2_v1', 'fv2_d', 'نقل', 'أربيل', ` + now + ` - interval '30 hours', NULL, 4000, NULL, NULL, 'IN_PROGRESS', now())`)
	db.MustExec(`INSERT INTO "VehicleBooking" (id, "vehicleId", "requestedById", purpose, "startAt", "endAt", status, "createdAt") VALUES
		('fv2_b1', 'fv2_v1', 'fv2_d', 'نقل', ` + now + ` - interval '3 days' - interval '30 minutes', ` + now + ` - interval '3 days' + interval '3 hours', 'APPROVED', now())`)
	// ثلاث تعبئات قديمة بـ10,000 بوصل، وتعبئة أمس بـ20,000 بلا وصل
	db.MustExec(`INSERT INTO "VehicleLog" (id, "vehicleId", type, "performedAt", cost, "receiptPhotoBase64", "filledByEmployeeId", "createdAt") VALUES
		('fv2_l1', 'fv2_v1', 'FUEL', ` + now + ` - interval '40 days', 10000, 'x', 'fv2_d', now()),
		('fv2_l2', 'fv2_v1', 'FUEL', ` + now + ` - interval '39 days', 10000, 'x', 'fv2_d', now()),
		('fv2_l3', 'fv2_v1', 'FUEL', ` + now + ` - interval '38 days', 10000, 'x', 'fv2_d', now()),
		('fv2_l4', 'fv2_v1', 'FUEL', ` + now + ` - interval '1 day', 20000, NULL, 'fv2_d', now())`)
	db.MustExec(`INSERT INTO "VehicleDocument" (id, "vehicleId", "documentType", "expiryDate", "createdAt") VALUES
		('fv2_doc1', 'fv2_v1', 'تأمين', ` + now + ` - interval '10 days', now()),
		('fv2_doc2', 'fv2_v2', 'تأمين', ` + now + ` - interval '10 days', now())`)
	db.MustExec(`INSERT INTO "VehicleDriver" ("employeeId", "licenseNumber", "licenseExpiry", authorized, "updatedAt") VALUES
		('fv2_d', 'L-1', baghdad_today() - 5, true, now())`)

	s := &MoneyAuditService{db: db}
	sec := s.fleetV2(time.Now().AddDate(0, 0, -30), time.Now().AddDate(0, 0, 1))
	got := map[string][]string{}
	for _, c := range sec.Checks {
		for _, it := range c.Items {
			if strings.HasPrefix(it.Ref, "fv2_") {
				got[c.Key] = append(got[c.Key], it.Ref+"|"+it.Date)
			}
		}
		sort.Strings(got[c.Key])
	}
	day := func(d int) string { return time.Now().UTC().AddDate(0, 0, -d).Format("2006-01-02") }
	car := "fv2_car1 · FV2-1|"
	want := map[string][]string{
		"fleet_v2_odometer_back":   {car + day(2)},
		"fleet_v2_long_trip":       {car + day(2)},
		"fleet_v2_open_trip":       {car + time.Now().UTC().Add(-30*time.Hour).Format("2006-01-02")},
		"fleet_v2_fuel_no_receipt": {car + day(1)},
		"fleet_v2_fuel_spike":      {car + day(1)},
		"fleet_v2_docs_expired":    {car + day(10)},
	}
	for k, w := range want {
		if strings.Join(got[k], ",") != strings.Join(w, ",") {
			t.Errorf("%s: المتوقع %v، والناتج %v", k, w, got[k])
		}
	}
	if n := len(got["fleet_v2_no_booking"]); n != 2 {
		t.Errorf("fleet_v2_no_booking: المتوقع مشواران (m2 وm3)، والناتج %v", got["fleet_v2_no_booking"])
	}
	if n := len(got["fleet_v2_license_expired"]); n != 1 {
		t.Errorf("fleet_v2_license_expired: %v", got["fleet_v2_license_expired"])
	}
}
