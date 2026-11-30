package service

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
)

// (دازاي 11-30) داوم ٨ ساعات (٨ ← ٤) وطلع حجز ٣ ساعات (١٠ ← ١) — المسموح ساعة، فالضايع ٤ ساعات،
// والنسبة ٣ ÷ (٨ − ١) = ٤٢٫٩٪. ويوم بلا انصراف ما ينحسب.
func TestTimeUseLive(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("بلا DATABASE_URL")
	}
	db := sqlx.MustConnect("postgres", dsn)
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	clean := func() {
		db.Exec(`DELETE FROM "BookingAssignment" WHERE "bookingId" LIKE 'tu-%'`)
		db.Exec(`DELETE FROM "Booking" WHERE id LIKE 'tu-%'`)
		db.Exec(`DELETE FROM "Attendance" WHERE id LIKE 'tu-%'`)
		db.Exec(`DELETE FROM "Customer" WHERE id = 'tu-c'`)
		db.Exec(`DELETE FROM "Employee" WHERE id = 'tu-e'`)
	}
	clean()
	t.Cleanup(clean)
	bg := time.FixedZone("Baghdad", 3*3600)
	day := time.Date(2026, 10, 5, 0, 0, 0, 0, bg)
	at := func(h int) time.Time { return day.Add(time.Duration(h) * time.Hour) }
	db.MustExec(`INSERT INTO "Employee"(id, name, role, status) VALUES ('tu-e', 'tu فني', 'TECHNICIAN', 'ACTIVE')`)
	db.MustExec(`INSERT INTO "Customer"(id, name, phone) VALUES ('tu-c', 'x', '07700009999')`)
	db.MustExec(`INSERT INTO "Attendance"(id, "employeeId", "checkIn", "checkOut") VALUES ('tu-a1', 'tu-e', $1, $2), ('tu-a2', 'tu-e', $3, NULL)`,
		at(8), at(16), at(24+8))
	db.MustExec(`INSERT INTO "Booking"(id, code, "customerId", status, "departedAt", "completedAt") VALUES ('tu-b', 'TU-B', 'tu-c', 'COMPLETED', $1, $2)`, at(10), at(13))
	db.MustExec(`INSERT INTO "BookingAssignment"(id, "bookingId", "employeeId", role) VALUES ('tu-1', 'tu-b', 'tu-e', 'TECH_1')`)
	c := NewCompanyCosts(db)
	tu, err := c.TimeUse(day, day.AddDate(0, 0, 3))
	if err != nil {
		t.Fatal(err)
	}
	r := tu["tu-e"]
	if r == nil || r.Days != 1 || r.WorkedMin != 480 || r.ProductiveMin != 180 || r.IdleMin != 240 || r.Pct < 42.8 || r.Pct > 42.9 {
		t.Fatalf("%+v", r)
	}
	f := c.TimeUseFacts(day, day.AddDate(0, 0, 3))["tu-e"]
	if !strings.Contains(f.Detail, "ضاع 4 ساعة") {
		t.Fatalf("الجملة: %q", f.Detail)
	}
}
