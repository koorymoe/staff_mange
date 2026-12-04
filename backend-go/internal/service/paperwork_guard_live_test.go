package service

import (
	"os"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
	"staffmange-api/internal/repository"
)

// (12-04 بلاغ #68 و#69) حارس الورق بنفس تعريف التقييم و«مهامي»: الورق على مسؤول
// الخدمة إذا **كل** خدمات الحجز مؤشّرة — والفني الي صار ليدر مهمة الحجز هو ليدره.
func TestPaperworkGuardLive(t *testing.T) {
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
		db.Exec(`DELETE FROM "Mission" WHERE id LIKE 'pg-%'`)
		db.Exec(`DELETE FROM "BookingService" WHERE "bookingId" LIKE 'pg-%'`)
		db.Exec(`DELETE FROM "ServiceManager" WHERE id LIKE 'pg-%'`)
		db.Exec(`DELETE FROM "Booking" WHERE id LIKE 'pg-%'`)
		db.Exec(`DELETE FROM "Service" WHERE id LIKE 'pg-%'`)
		db.Exec(`DELETE FROM "Customer" WHERE id = 'pg-cu'`)
		db.Exec(`DELETE FROM "Employee" WHERE id LIKE 'pg-%'`)
	}
	clean()
	defer clean()
	db.MustExec(`INSERT INTO "Employee"(id, name, role) VALUES ('pg-tech', 'pg فني', 'TECHNICIAN'), ('pg-sm', 'pg مسؤول', 'SERVICE_MANAGER'), ('pg-x', 'pg غريب', 'TECHNICIAN')`)
	db.MustExec(`INSERT INTO "Customer"(id, name, phone) VALUES ('pg-cu', 'x', '07700006969')`)
	db.MustExec(`INSERT INTO "Service"(id, name, "managerHandlesPaperwork") VALUES ('pg-m', 'pg مؤشّرة', true), ('pg-u', 'pg عادية', false)`)
	db.MustExec(`INSERT INTO "ServiceManager"(id, "employeeId", "serviceId") VALUES ('pg-smm', 'pg-sm', 'pg-m')`)
	booking := func(id, main string, extra ...string) {
		db.MustExec(`INSERT INTO "Booking"(id, code, "customerId", status, "serviceId") VALUES ($1, 'PG'||$1, 'pg-cu', 'COMPLETED', $2)`, id, main)
		for _, s := range extra {
			db.MustExec(`INSERT INTO "BookingService"("bookingId", "serviceId") VALUES ($1, $2)`, id, s)
		}
	}
	booking("pg-mixed", "pg-m", "pg-u") // الرئيسية مؤشّرة والثانية لا ← الورق على الكادر
	booking("pg-all", "pg-m", "pg-m")   // كلها مؤشّرة ← على مسؤول الخدمة
	booking("pg-plain", "pg-u")
	g := NewPaperworkGuard(db)

	if err := g.Check("pg-mixed", "pg-tech", "TECHNICIAN"); err != nil {
		t.Errorf("TestRule_68_MixedServicesOnCrew (رئيسية مؤشّرة + ثانية عادية = ورق الكادر، مثل التقييم و«مهامي»): %v", err)
	}
	if err := g.Check("pg-all", "pg-tech", "TECHNICIAN"); err == nil {
		t.Error("TestRule_AllManagedOnManager: كل الخدمات مؤشّرة والفني عبر")
	}
	if err := g.Check("pg-all", "pg-sm", "SERVICE_MANAGER"); err != nil {
		t.Errorf("مسؤول الخدمة يسوي ورقها: %v", err)
	}
	if err := g.Check("pg-plain", "pg-tech", "TECHNICIAN"); err != nil {
		t.Errorf("الخدمة العادية مثل قبل: %v", err)
	}
	// والتقييم نفس الجواب (تعريف واحد)
	var solo bool
	if err := db.Get(&solo, `SELECT `+repository.PaperworkOnManagerSQL("b")+` FROM "Booking" b WHERE b.id = 'pg-mixed'`); err != nil || solo {
		t.Errorf("التقييم للحجز المخلوط: %v %v", solo, err)
	}

	// ليدر الحجز: الفني ليدر مهمته (مو ليدر عام)
	db.MustExec(`INSERT INTO "Mission"(id, code, "bookingId", "leaderId") VALUES ('pg-mi', 'PG-MI', 'pg-plain', 'pg-tech')`)
	if ok, err := g.IsBookingLeader("pg-tech", "pg-plain"); err != nil || !ok {
		t.Errorf("TestRule_69_MissionLeaderIsBookingLeader: %v %v", ok, err)
	}
	if ok, _ := g.IsBookingLeader("pg-tech", "pg-mixed"); ok {
		t.Error("ليدر حجز ثاني")
	}
	if ok, _ := g.IsBookingLeader("pg-x", "pg-plain"); ok {
		t.Error("الغريب صار ليدر")
	}
}
