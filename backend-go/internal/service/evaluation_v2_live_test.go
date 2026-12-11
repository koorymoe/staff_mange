package service

import (
	"os"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
)

// المرحلة ٦د (12-11): التقييم بقواعد v2 — مقارنة فقط.
func TestEvaluationV2Live(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود")
	}
	db := sqlx.MustConnect("postgres", dsn)
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	cleanup := func() {
		db.Exec(`DELETE FROM "MatrixScore" WHERE "employeeId" LIKE 'ev2_%'`)
		db.Exec(`DELETE FROM "StaffRating" WHERE "rateeId" LIKE 'ev2_%'`)
		db.Exec(`DELETE FROM "CrewRating" WHERE "technicianId" LIKE 'ev2_%'`)
		db.Exec(`DELETE FROM "ExtraTask" WHERE id LIKE 'ev2_%'`)
		db.Exec(`DELETE FROM "Booking" WHERE id = 'ev2_bk'`)
		db.Exec(`DELETE FROM "Customer" WHERE id = 'ev2_cu'`)
		db.Exec(`DELETE FROM "Employee" WHERE id LIKE 'ev2_%'`)
	}
	cleanup()
	t.Cleanup(func() { cleanup(); db.Close() })

	db.MustExec(`INSERT INTO "Employee" (id, name, username, password, role, status) VALUES
		('ev2_t', 'ev2_t', 'ev2_t', 'x', 'TECHNICIAN', 'ACTIVE'),
		('ev2_g', 'ev2_g', 'ev2_g', 'x', 'TECHNICIAN', 'ACTIVE'),
		('ev2_l', 'ev2_l', 'ev2_l', 'x', 'TECHNICIAN', 'ACTIVE'),
		('ev2_a', 'ev2_a', 'ev2_a', 'x', 'ADMIN', 'ACTIVE')`)
	db.MustExec(`INSERT INTO "Customer" (id, name, phone) VALUES ('ev2_cu', 'زبون تقييم الاختبار', '07700009771')`)
	db.MustExec(`INSERT INTO "Booking" (id, code, "customerId", status) VALUES ('ev2_bk', 'EV2BK', 'ev2_cu', 'COMPLETED')`)

	// بند الحضور: ev2_t داوم 2 من 5 (40٪ ← معامل 0.5)، وev2_g داوم 4 من 5 (80٪ ← لا يظهر)
	day := func(emp string, ago, pts int) {
		db.MustExec(`INSERT INTO "MatrixScore" ("employeeId", source, "sourceId", rule, points, "maxPoints", reason, "at")
			VALUES ($1, 'DAY', to_char(baghdad_today() - $2::int, 'YYYY-MM-DD'), 'ATTENDANCE', $3, 5, 'دوام',
			        ((baghdad_today() - $2::int) + time '12:00') AT TIME ZONE 'Asia/Baghdad')`, emp, ago, pts)
	}
	for i, p := range []int{5, 0, 5, 0, 0} {
		day("ev2_t", i+1, p)
	}
	for i, p := range []int{5, 5, 5, 5, 0} {
		day("ev2_g", i+1, p)
	}
	day("ev2_a", 1, 5) // مدير النظام عليه نقطة ← خطأ

	db.MustExec(`INSERT INTO "StaffRating" ("raterId", "rateeId", stage, period, score, note) VALUES
		('ev2_l', 'ev2_t', 'PERIODIC', 'p1', 1, NULL),
		('ev2_l', 'ev2_g', 'PERIODIC', 'p1', 2, 'تأخر بالتسليم'),
		('ev2_l', 'ev2_g', 'PERIODIC', 'p2', 4, NULL)`)
	db.MustExec(`INSERT INTO "CrewRating" (id, "bookingId", "leaderId", "technicianId", score, note) VALUES
		('ev2_c1', 'ev2_bk', 'ev2_l', 'ev2_g', 2, '  ')`)
	db.MustExec(`INSERT INTO "ExtraTask" (id, title, "assignedToId", "dueAt", "doneAt", status) VALUES
		('ev2_x1', 'مهمة بموعدها', 'ev2_t', now() - interval '3 days', now() - interval '4 days', 'DONE'),
		('ev2_x2', 'مهمة بيوم', 'ev2_t', now() - interval '3 days', now() - interval '2 days 2 hours', 'DONE'),
		('ev2_x3', 'مهمة بأيام', 'ev2_t', now() - interval '5 days', now() - interval '1 day', 'DONE')`)

	s := &MoneyAuditService{db: db}
	sec := s.evaluationV2(time.Now().AddDate(0, 0, -30), time.Now().AddDate(0, 0, 1))
	got := map[string]AuditCheck{}
	for _, c := range sec.Checks {
		got[c.Key] = c
	}
	mine := func(key string) []AuditItem {
		out := []AuditItem{}
		for _, it := range got[key].Items {
			if len(it.Ref) > 4 && it.Ref[:4] == "ev2_" {
				out = append(out, it)
			}
		}
		return out
	}

	if a := mine("eval_v2_admin_scored"); len(a) != 1 || a[0].Ref != "ev2_a" {
		t.Fatalf("نقاط مدير النظام: %+v", a)
	}
	// بلا سبب: تقييم ev2_t الدوري (1) ونجمتا الليدر لـev2_g بمسافات فقط — لا تقييم ev2_g المسبَّب ولا الأربع نجوم
	if a := mine("eval_v2_low_no_reason"); len(a) != 2 {
		t.Fatalf("السيء بلا سبب: المتوقع 2، والناتج %+v", a)
	}
	if a := mine("eval_v2_negative_unconfirmed"); len(a) != 2 || !got["eval_v2_negative_unconfirmed"].Warn {
		t.Fatalf("الدوري السيء بلا تأكيد: المتوقع 2 تنبيه، والناتج %+v", a)
	}
	f := mine("eval_v2_attendance_factor")
	if len(f) != 1 || f[0].Ref != "ev2_t" || f[0].Amount != 50 || f[0].Label != "داوم 2 من 5 يوماً (40٪)" {
		t.Fatalf("معامل الدوام: %+v", f)
	}
	x := mine("eval_v2_extra_late")
	if len(x) != 2 {
		t.Fatalf("المهام المتأخرة: المتوقع 2، والناتج %+v", x)
	}
	labels := map[string]float64{}
	for _, it := range x {
		labels[it.Label] = it.Amount
	}
	if labels["مهمة بيوم — تأخرت 1 يوم ← نصف الدرجة"] != 1 || labels["مهمة بأيام — تأخرت 4 يوم ← بلا درجة"] != 4 {
		t.Fatalf("درجة المهمة المتأخرة: %+v", x)
	}
}
