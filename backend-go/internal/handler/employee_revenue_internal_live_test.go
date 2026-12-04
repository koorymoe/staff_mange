package handler

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
	"staffmange-api/internal/repository"
)

// (12-04 بلاغ #70) حجز داخلي خلص ويا فاتورة «شغل داخل الشركة» ← يطلع بعمود «داخل الشركة»
// لكادره، وما يدخل بالمجموع. وتقرير «الأعمال داخل الشركة» نفس الحسبة.
func TestRule_70_InternalRevenueLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("بلا DATABASE_URL")
	}
	db := sqlx.MustConnect("postgres", url)
	defer db.Close()
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	clean := func() {
		db.Exec(`DELETE FROM "LeaderInvoice" WHERE id LIKE 'ir-%'`)
		db.Exec(`DELETE FROM "BookingAssignment" WHERE "bookingId" LIKE 'ir-%'`)
		db.Exec(`DELETE FROM "Booking" WHERE id LIKE 'ir-%'`)
		db.Exec(`DELETE FROM "Customer" WHERE id = 'ir-cu'`)
		db.Exec(`DELETE FROM "Employee" WHERE id LIKE 'ir-%'`)
	}
	clean()
	defer clean()
	db.MustExec(`INSERT INTO "Employee"(id, name, role) VALUES ('ir-t1', 'ir فني١', 'TECHNICIAN'), ('ir-t2', 'ir فني٢', 'TECHNICIAN')`)
	db.MustExec(`INSERT INTO "Customer"(id, name, phone) VALUES ('ir-cu', 'قسم الشاشات', '07700007070')`)
	db.MustExec(`INSERT INTO "Booking"(id, code, "customerId", status, "bookingType", "workLocation", "completedAt")
		VALUES ('ir-b', 'IR-B', 'ir-cu', 'COMPLETED', 'INTERNAL', 'IN_HOUSE', now())`)
	for e, role := range map[string]string{"ir-t1": "TECH_1", "ir-t2": "TECH_2"} {
		db.MustExec(`INSERT INTO "BookingAssignment"(id, "bookingId", "employeeId", role) VALUES (gen_random_uuid()::text, 'ir-b', $1, $2)`, e, role)
	}
	db.MustExec(`INSERT INTO "LeaderInvoice"(id, "employeeId", "bookingId", systems, "netTotal", "accountingCode")
		VALUES ('ir-li', 'ir-t1', 'ir-b', '["شغل داخل الشركة"]'::jsonb, 60000, 'IR-1')`)
	var month string
	if err := db.Get(&month, `SELECT company_period(baghdad_date(now()))`); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	NewEmployeeRevenueHandler(db).List(rec, httptest.NewRequest("GET", "/api/employee-stats/revenue?month="+month, nil))
	var out struct{ Rows []EmployeeRevenueRow }
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	got := map[string]EmployeeRevenueRow{}
	for _, r := range out.Rows {
		got[r.EmployeeID] = r
	}
	for _, e := range []string{"ir-t1", "ir-t2"} {
		if r := got[e]; r.InHouse != 30000 || r.Total != 0 {
			t.Errorf("TestRule_70_InternalRevenueLive %s: %+v (المتوقع داخل الشركة 30,000 بلا مجموع)", e, r)
		}
	}
	rep, err := repository.NewInternalWorksRepository(db).Monthly(month)
	if err != nil || rep.InHouseAmount < 60000 {
		t.Errorf("تقرير الأعمال داخل الشركة بنفس الحسبة: %v %v", rep, err)
	}
}
