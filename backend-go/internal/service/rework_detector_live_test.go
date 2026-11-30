package service

import (
	"os"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
)

// (دازاي 11-30) شكوى على حجز ← حجز الشكوى خلص بكادر ثاني ← ماتركس يحكم «خطأ الكادر الأول» ← طلب خطأ فني معلّق
// باسم ليدر الي صلّح؛ وصيانة لزبون ثاني ماتركس يگول «مو خطأ» ← ما ينفتح شي؛ ونفس الكادر ← ما ينسأل ماتركس.
func TestReworkDetectorLive(t *testing.T) {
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
		db.Exec(`DELETE FROM "ReworkScan" WHERE "fixBookingId" LIKE 'rd-%'`)
		db.Exec(`DELETE FROM "ReworkClaim" WHERE "originalBookingId" LIKE 'rd-%'`)
		db.Exec(`DELETE FROM "BookingAssignment" WHERE "bookingId" LIKE 'rd-%'`)
		db.Exec(`UPDATE "Booking" SET "complaintId" = NULL WHERE id LIKE 'rd-%'`)
		db.Exec(`DELETE FROM "Complaint" WHERE id LIKE 'rd-%'`)
		db.Exec(`DELETE FROM "Booking" WHERE id LIKE 'rd-%'`)
		db.Exec(`DELETE FROM "Customer" WHERE id LIKE 'rd-%'`)
		db.Exec(`DELETE FROM "Employee" WHERE id LIKE 'rd-%'`)
	}
	clean()
	t.Cleanup(clean)
	db.MustExec(`INSERT INTO "Employee"(id, name, role, status, "isLeader") VALUES ('rd-a', 'rd أول', 'TECHNICIAN', 'ACTIVE', true),
		('rd-b', 'rd ثاني', 'TECHNICIAN', 'ACTIVE', true), ('rd-b2', 'rd مساعد', 'TECHNICIAN', 'ACTIVE', false)`)
	db.MustExec(`INSERT INTO "Customer"(id, name, phone) VALUES ('rd-c1', 'زبون الشكوى', '07700001111'), ('rd-c2', 'زبون الصيانة', '07700002222'), ('rd-c3', 'زبون نفس الكادر', '07700003333')`)
	db.MustExec(`INSERT INTO "Booking"(id, code, "customerId", status, "completedAt", "createdAt", "completionNotes", "bookingType") VALUES
		('rd-o1', 'RD-O1', 'rd-c1', 'COMPLETED', now() - interval '5 days', now() - interval '6 days', 'تم تسليم الموقع للزبون وكل الكاميرات شغالة', 'REGULAR'),
		('rd-f1', 'RD-F1', 'rd-c1', 'COMPLETED', now() - interval '1 day', now() - interval '2 days', 'لكينا كيبل الكاميرا الثالثة مو مربوط بالسويج ورجعنا ربطناه', 'REGULAR'),
		('rd-o2', 'RD-O2', 'rd-c2', 'COMPLETED', now() - interval '9 days', now() - interval '10 days', 'تم', 'REGULAR'),
		('rd-f2', 'RD-F2', 'rd-c2', 'COMPLETED', now() - interval '1 day', now() - interval '2 days', 'الزبون كسر الكاميرا بالغلط وبدلناها', 'MAINTENANCE'),
		('rd-o3', 'RD-O3', 'rd-c3', 'COMPLETED', now() - interval '9 days', now() - interval '10 days', 'تم', 'REGULAR'),
		('rd-f3', 'RD-F3', 'rd-c3', 'COMPLETED', now() - interval '1 day', now() - interval '2 days', 'رجعنا', 'MAINTENANCE')`)
	db.MustExec(`INSERT INTO "Complaint"(id, "customerId", "bookingId", description, "createdByEmployeeId") VALUES ('rd-cmp', 'rd-c1', 'rd-o1', 'الكاميرا الثالثة ما تطلع بالشاشة', 'rd-a')`)
	db.MustExec(`UPDATE "Booking" SET "complaintId" = 'rd-cmp' WHERE id = 'rd-f1'`)
	db.MustExec(`INSERT INTO "BookingAssignment"(id, "bookingId", "employeeId", role) VALUES
		('rd-1', 'rd-o1', 'rd-a', 'TECH_1'), ('rd-2', 'rd-f1', 'rd-b2', 'TECH_2'), ('rd-3', 'rd-f1', 'rd-b', 'TECH_1'),
		('rd-4', 'rd-o2', 'rd-a', 'TECH_1'), ('rd-5', 'rd-f2', 'rd-b', 'TECH_1'),
		('rd-6', 'rd-o3', 'rd-a', 'TECH_1'), ('rd-7', 'rd-f3', 'rd-a', 'TECH_1')`)

	notes := []string{}
	asked := []string{}
	d := NewReworkDetector(db, nil, func(m string) { notes = append(notes, m) })
	d.enabled = func() bool { return true }
	d.judge = func(_, user string) (string, error) {
		asked = append(asked, user)
		if strings.Contains(user, "كسر") {
			return `{"verdict":"NOT_CREW","reason":"الزبون كسرها"}`, nil
		}
		return "```json\n{\"verdict\":\"PREV_CREW\",\"reason\":\"الكيبل ما چان مربوط والتقرير الأول يگول كلشي شغال\"}\n```", nil
	}
	if _, err := d.Scan(); err != nil {
		t.Fatal(err)
	}
	for _, u := range asked {
		if strings.Contains(u, "زبون الشكوى") || strings.Contains(u, "07700001111") {
			t.Fatalf("اسم أو تلفون الزبون طلع للنموذج: %s", u)
		}
	}
	if len(asked) != 2 {
		t.Fatalf("لازم ينسأل ماتركس مرتين (نفس الكادر ما ينسأل): %d", len(asked))
	}
	var claims []struct {
		Fix, Orig, By, Note, Status string
	}
	if err := db.Select(&claims, `SELECT "fixBookingId" AS fix, "originalBookingId" AS orig, "createdById" AS by, note, status FROM "ReworkClaim" WHERE "originalBookingId" LIKE 'rd-%'`); err != nil {
		t.Fatal(err)
	}
	if len(claims) != 1 || claims[0].Fix != "rd-f1" || claims[0].Orig != "rd-o1" || claims[0].By != "rd-b" || claims[0].Status != "PENDING" || !strings.HasPrefix(claims[0].Note, "🤖 ماتركس") {
		t.Fatalf("طلب واحد معلّق لحجز الشكوى باسم ليدر الي صلّح: %+v", claims)
	}
	verdicts := map[string]string{}
	rows := []struct{ F, V string }{}
	_ = db.Select(&rows, `SELECT "fixBookingId" AS f, verdict AS v FROM "ReworkScan" WHERE "fixBookingId" LIKE 'rd-%'`)
	for _, r := range rows {
		verdicts[r.F] = r.V
	}
	if verdicts["rd-f1"] != "PREV_CREW" || verdicts["rd-f2"] != "NOT_CREW" || verdicts["rd-f3"] != "SAME_CREW" {
		t.Fatalf("الأحكام: %v", verdicts)
	}
	if len(notes) != 1 {
		t.Fatalf("إشعار واحد للمراقب: %v", notes)
	}
	// ما ينعاد الفحص
	asked = nil
	if _, err := d.Scan(); err != nil || len(asked) != 0 {
		t.Fatalf("ما ينعاد: %v %d", err, len(asked))
	}
}
