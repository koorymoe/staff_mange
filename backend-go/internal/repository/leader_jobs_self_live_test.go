package repository

import (
	"os"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
)

// (دازاي 11-29) «الموظف يشوف روحه جيد ويطلع يمه سيء»: حجز ليدره مشرف المشروع (مو بالكادر ولا المهمة)
// لازم ينحسب بنفس الطريقة بلوحة الكل وبـ«تقييمي» — قبل چان يطيح من «تقييمي» فيطلع أعلى.
func TestLeaderJobsSameForSelfAndBoardLive(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود")
	}
	db := sqlx.MustConnect("postgres", dsn)
	defer db.Close()
	clean := func() {
		db.Exec(`DELETE FROM "Booking" WHERE id = 'lj-b'`)
		db.Exec(`DELETE FROM "Customer" WHERE id = 'lj-cu'`)
		db.Exec(`DELETE FROM "Employee" WHERE id = 'lj-l'`)
	}
	clean()
	defer clean()
	db.MustExec(`INSERT INTO "Employee"(id, name, role, "isLeader") VALUES ('lj-l', 'lj ليدر', 'TECHNICIAN', true)`)
	db.MustExec(`INSERT INTO "Customer"(id, name, phone) VALUES ('lj-cu', 'x', '07700007171')`)
	db.MustExec(`INSERT INTO "Booking"(id, code, "customerId", status, "projectSupervisorId", "startedAt", "completedAt")
		VALUES ('lj-b', 'LJB1', 'lj-cu', 'COMPLETED', 'lj-l', now() - interval '3 hours', now() - interval '1 hour')`)
	r := NewMatrixScoreRepository(db)
	from, to := time.Now().Add(-24*time.Hour), time.Now().Add(time.Hour)
	count := func(emp string) int {
		js, err := r.LeaderJobs(from, to, emp)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, j := range js {
			if j.LeaderID != nil && *j.LeaderID == "lj-l" {
				n++
			}
		}
		return n
	}
	if all, self := count(""), count("lj-l"); all != 1 || self != 1 {
		t.Fatalf("حجز الليدر لازم ينحسب مرة وحدة باللوحة وبتقييمه: اللوحة %d · تقييمه %d", all, self)
	}
}
