package service

import (
	"os"
	"testing"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
)

// (دازاي 11-29) الحضور من شبكة الشركة = أول اتصال اليوم، والتقرير يطلّع الوقت قبل أول شغل.
func TestCompanyNetworkLive(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("بلا DATABASE_URL")
	}
	db := sqlx.MustConnect("postgres", dsn)
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	var old []byte
	_ = db.Get(&old, `SELECT ips FROM "CompanyNetwork" WHERE id = 1`)
	clean := func() {
		db.Exec(`DELETE FROM "Attendance" WHERE "employeeId" = 'cn-e'`)
		db.Exec(`DELETE FROM "NetworkPresence" WHERE "employeeId" = 'cn-e'`)
		db.Exec(`DELETE FROM "Employee" WHERE id = 'cn-e'`)
	}
	clean()
	t.Cleanup(func() {
		clean()
		if old != nil {
			db.Exec(`UPDATE "CompanyNetwork" SET ips = $1::jsonb WHERE id = 1`, string(old))
		}
	})
	db.MustExec(`INSERT INTO "Employee"(id, name, role) VALUES ('cn-e', 'cn فني', 'TECHNICIAN')`)
	n := NewCompanyNetwork(db)
	if err := n.SetIPs([]string{"203.0.113.7", "x"}, ""); err == nil {
		t.Fatal("عنوان غلط لازم ينرفض")
	}
	if err := n.SetIPs([]string{"203.0.113.7"}, ""); err != nil {
		t.Fatal(err)
	}
	n.Record("cn-e", "198.51.100.1") // مو شبكة الشركة
	var c int
	db.Get(&c, `SELECT count(*) FROM "NetworkPresence" WHERE "employeeId" = 'cn-e'`)
	if c != 0 {
		t.Fatal("برّا الشركة ما ينحسب")
	}
	n.Record("cn-e", "203.0.113.7")
	// وصل الشبكة قبل ساعتين، وسجّل حضور هسه من الشبكة
	db.MustExec(`UPDATE "NetworkPresence" SET "firstSeen" = CURRENT_TIMESTAMP - interval '2 hours' WHERE "employeeId" = 'cn-e'`)
	db.MustExec(`INSERT INTO "Attendance"(id, "employeeId") VALUES ('cn-a', 'cn-e')`)
	if ok, err := n.AdjustCheckIn("cn-a", "cn-e", "203.0.113.7"); err != nil || !ok {
		t.Fatalf("الحضور لازم يرجع لأول اتصال: %v %v", ok, err)
	}
	var mins float64
	db.Get(&mins, `SELECT EXTRACT(EPOCH FROM CURRENT_TIMESTAMP - "checkIn") / 60 FROM "Attendance" WHERE id = 'cn-a'`)
	if mins < 115 {
		t.Fatalf("وقت الحضور ما رجع: %.0f دقيقة", mins)
	}
	if ok, _ := n.AdjustCheckIn("cn-a", "cn-e", "198.51.100.1"); ok {
		t.Fatal("من برّا الشبكة ما يتعدّل")
	}
	rows, err := n.IdleReport(timeNowBaghdadDay())
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range rows {
		if r.EmployeeID == "cn-e" {
			found = true
			if !r.OnNetwork || r.FirstWork != nil {
				t.Fatalf("صف غلط: %+v", r)
			}
		}
	}
	if !found {
		t.Fatal("الموظف لازم يطلع بالتقرير")
	}
}
