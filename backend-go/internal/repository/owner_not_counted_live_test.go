package repository

import (
	"os"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
)

// (دازاي 12-11) «المالك يشوف مثل الموظفين، بس ما ينحسب بالتقييم والإحصائيات» —
// لا تقييم (Scorables)، ولا عيون ماتركس ومجموعاتها (ActiveSubjects)، ولا فحص سلامة الدوام.
func TestOwnerNotCountedLive(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود")
	}
	db := sqlx.MustConnect("postgres", dsn)
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	cleanup := func() {
		db.Exec(`DELETE FROM "Attendance" WHERE id LIKE 'onc_%'`)
		db.Exec(`DELETE FROM "Employee" WHERE id LIKE 'onc_%'`)
	}
	cleanup()
	t.Cleanup(func() { cleanup(); db.Close() })
	db.MustExec(`INSERT INTO "Employee" (id, name, username, password, role, status) VALUES
		('onc_o', 'onc_o', 'onc_o', 'x', 'OWNER', 'ACTIVE'), ('onc_t', 'onc_t', 'onc_t', 'x', 'TECHNICIAN', 'ACTIVE')`)
	db.MustExec(`INSERT INTO "Attendance" (id, "employeeId", "checkIn", date) VALUES
		('onc_a1', 'onc_o', now() - interval '3 days', baghdad_today() - 3),
		('onc_a2', 'onc_t', now() - interval '3 days', baghdad_today() - 3)`)

	has := func(ids []string, id string) bool {
		for _, x := range ids {
			if x == id {
				return true
			}
		}
		return false
	}
	subs, err := (&AiActionRepository{db: db}).ActiveSubjects()
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, s := range subs {
		ids = append(ids, s.ID)
	}
	if has(ids, "onc_o") || !has(ids, "onc_t") {
		t.Fatal("عيون ماتركس: المالك لازم يطلع، والفني يبقى")
	}
	sc, err := (&MatrixScoreRepository{db: db}).Scorables()
	if err != nil {
		t.Fatal(err)
	}
	ids = ids[:0]
	for _, s := range sc {
		ids = append(ids, s.ID)
	}
	if has(ids, "onc_o") || !has(ids, "onc_t") {
		t.Fatal("التقييم: المالك لازم يطلع، والفني يبقى")
	}
	rows, err := (&MatrixWatchRepository{db: db}).Integrity()
	if err != nil {
		t.Fatal(err)
	}
	owner, tech := false, false
	for _, r := range rows {
		owner = owner || r.Kind == "ATTENDANCE_BAD" && r.Ref == "onc_a1"
		tech = tech || r.Kind == "ATTENDANCE_BAD" && r.Ref == "onc_a2"
	}
	if owner || !tech {
		t.Fatalf("فحص سلامة الدوام: المالك لازم يطلع (%v)، والفني يبقى (%v)", owner, tech)
	}
}
