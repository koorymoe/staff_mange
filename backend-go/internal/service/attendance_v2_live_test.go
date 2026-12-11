package service

import (
	"os"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
)

// المرحلة ٦ج (12-11): غياب يوم الإجازة، وغياب الدوام المرن، ومن وافق على الإجازة — مقارنة فقط.
func TestAttendanceV2Live(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود")
	}
	db := sqlx.MustConnect("postgres", dsn)
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	cleanup := func() {
		db.Exec(`DELETE FROM "MatrixScore" WHERE "employeeId" LIKE 'av2_%'`)
		db.Exec(`DELETE FROM "LeaveRequest" WHERE id LIKE 'av2_%'`)
		db.Exec(`DELETE FROM "OrgAssignment" WHERE "employeeId" LIKE 'av2_%'`)
		db.Exec(`DELETE FROM "OrgDivision" WHERE id = 'av2_div'`)
		db.Exec(`DELETE FROM "Employee" WHERE id LIKE 'av2_%'`)
	}
	cleanup()
	t.Cleanup(func() { cleanup(); db.Close() })

	db.MustExec(`INSERT INTO "Employee" (id, name, username, password, role, status, "flexibleHours") VALUES
		('av2_a', 'av2_a', 'av2_a', 'x', 'TECHNICIAN', 'ACTIVE', false),
		('av2_f', 'av2_f', 'av2_f', 'x', 'TECHNICIAN', 'ACTIVE', true),
		('av2_m', 'av2_m', 'av2_m', 'x', 'MONITOR', 'ACTIVE', false),
		('av2_x', 'av2_x', 'av2_x', 'x', 'MONITOR', 'ACTIVE', false)`)
	db.MustExec(`INSERT INTO "OrgDivision" (id, name) VALUES ('av2_div', 'إدارة الاختبار')`)
	db.MustExec(`INSERT INTO "OrgAssignment" ("employeeId", "divisionId", position, "startedAt") VALUES
		('av2_a', 'av2_div', 'MEMBER', now() - interval '60 days'),
		('av2_m', 'av2_div', 'DIRECTOR', now() - interval '60 days')`)
	db.MustExec(`INSERT INTO "LeaveRequest" (id, "employeeId", "startDate", "endDate", route, status, "decidedById", "decidedAt") VALUES
		('av2_l1', 'av2_a', baghdad_today() - 5, baghdad_today() - 3, 'MORNING', 'APPROVED', 'av2_m', now()),
		('av2_l2', 'av2_a', baghdad_today() - 10, baghdad_today() - 10, 'MORNING', 'APPROVED', 'av2_x', now()),
		('av2_l3', 'av2_a', baghdad_today() - 7, baghdad_today() - 7, 'MORNING', 'REJECTED', 'av2_x', now())`)
	abs := func(emp string, daysAgo int) {
		db.MustExec(`INSERT INTO "MatrixScore" ("employeeId", source, "sourceId", rule, points, "maxPoints", reason, "at")
			VALUES ($1, 'DAY', to_char(baghdad_today() - $2::int, 'YYYY-MM-DD'), 'ATTENDANCE', 0, 5, 'غياب',
			        ((baghdad_today() - $2::int) + time '12:00') AT TIME ZONE 'Asia/Baghdad')`, emp, daysAgo)
	}
	abs("av2_a", 4) // داخل إجازة معتمدة ← يظهر
	abs("av2_a", 7) // إجازة مرفوضة ← غياب سليم
	abs("av2_f", 2) // دوام مرن ← يظهر

	s := &MoneyAuditService{db: db}
	sec := s.attendanceV2(time.Now().AddDate(0, 0, -30), time.Now().AddDate(0, 0, 1))
	got := map[string]AuditCheck{}
	for _, c := range sec.Checks {
		got[c.Key] = c
	}
	refs := func(key string) map[string]int {
		out := map[string]int{}
		for _, it := range got[key].Items {
			out[it.Ref]++
		}
		return out
	}

	if r := refs("att_v2_absent_on_leave"); r["av2_a"] != 1 || r["av2_f"] != 0 {
		t.Fatalf("غياب يوم الإجازة: المتوقع يوم واحد لـav2_a، والناتج %v", got["att_v2_absent_on_leave"].Items)
	}
	if r := refs("att_v2_absent_flexible"); r["av2_f"] != 1 || r["av2_a"] != 0 {
		t.Fatalf("غياب الدوام المرن: المتوقع av2_f فقط، والناتج %v", got["att_v2_absent_flexible"].Items)
	}
	if !got["att_v2_absent_flexible"].OK || !got["att_v2_absent_flexible"].Warn {
		t.Fatal("غياب الدوام المرن تنبيه للمراجعة، لا خطأ")
	}
	ap := got["lv_v2_approver"]
	if r := refs("lv_v2_approver"); r["av2_a"] != 1 {
		t.Fatalf("الموافقة من غير المدير: المتوقع إجازة واحدة (av2_l2)، والناتج %v", ap.Items)
	}
	for _, it := range ap.Items {
		if it.Ref == "av2_a" && (it.Label != "وافق: av2_x · إدارة الاختبار" || it.Amount != 1) {
			t.Fatalf("وصف الإجازة: %+v", it)
		}
	}
}
