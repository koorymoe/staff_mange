package service

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
)

// 📅 (12-10) الجدولة: السابقة اللي تسوي حلقة تنرفض، المسار الحرج يطلع بفتحة المشروع،
// وخط الأساس يتجمّد ويبقى على تواريخه لو الجدول تغيّر.
func TestPmScheduleLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("بلا DATABASE_URL")
	}
	db := sqlx.MustConnect("postgres", url)
	defer db.Close()
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	a := uuid.NewString()
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'مخطط', $2, 'ADMIN', 'ACTIVE')`, a, "sc_"+a[:6])
	defer func() {
		q := `(SELECT id FROM "PmProject" WHERE "createdById" = $1)`
		db.Exec(`DELETE FROM "PmBaselineTask" WHERE "baselineId" IN (SELECT id FROM "PmBaseline" WHERE "projectId" IN `+q+`)`, a) //nolint:errcheck
		db.Exec(`UPDATE "PmTask" SET "predecessorId" = NULL WHERE "projectId" IN `+q, a)                                          //nolint:errcheck
		for _, tb := range []string{"PmBaseline", "PmEvent", "PmTask"} {
			db.Exec(`DELETE FROM "`+tb+`" WHERE "projectId" IN `+q, a) //nolint:errcheck
		}
		db.Exec(`DELETE FROM "PmProject" WHERE "createdById" = $1`, a) //nolint:errcheck
		db.Exec(`DELETE FROM "Employee" WHERE id = $1`, a)             //nolint:errcheck
	}()
	s := NewPmService(db)
	s.now = func() time.Time { return time.Date(2026, 2, 1, 9, 0, 0, 0, time.UTC) }
	str := func(v string) *string { return &v }
	pid, err := s.CreateProject(a, PmProjectInput{Name: "منظومة تجربة للجدولة", Kind: "solar", Status: "active", ClientName: "زبون تجربة",
		ContractValue: 50_000_000, StartDate: str("2026-01-01"), EndDate: str("2026-02-20")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveBaseline(a, pid, "فارغ", nil); err == nil {
		t.Fatal("خط أساس لجدول فارغ مر")
	}
	t1, _ := s.AddTask(a, pid, PmTaskInput{Code: "1", Name: "التوريد", Weight: 30, PlannedStart: "2026-01-01", PlannedEnd: "2026-01-20", ActualStart: str("2026-01-02"), Progress: 50})
	t2, _ := s.AddTask(a, pid, PmTaskInput{Code: "2", Name: "التركيب", Weight: 50, PlannedStart: "2026-01-21", PlannedEnd: "2026-02-10", PredecessorID: &t1})
	t3, _ := s.AddTask(a, pid, PmTaskInput{Code: "3", Name: "الفحص", Weight: 20, PlannedStart: "2026-02-11", PlannedEnd: "2026-02-15", PredecessorID: &t2})
	if err := s.UpdateTask(a, t1, PmTaskInput{Code: "1", Name: "التوريد", Weight: 30, PlannedStart: "2026-01-01", PlannedEnd: "2026-01-20", ActualStart: str("2026-01-02"), Progress: 50, PredecessorID: &t3}); err == nil {
		t.Fatal("حلقة بالسوابق مرت")
	}
	if _, err := s.SaveBaseline(a, pid, "عند توقيع العقد", nil); err != nil {
		t.Fatal(err)
	}
	// الجدول يتغير بعد التجميد — خط الأساس يبقى على حاله
	if err := s.UpdateTask(a, t3, PmTaskInput{Code: "3", Name: "الفحص", Weight: 20, PlannedStart: "2026-02-11", PlannedEnd: "2026-02-25", PredecessorID: &t2}); err != nil {
		t.Fatal(err)
	}
	d, err := s.Get(pid)
	if err != nil {
		t.Fatal(err)
	}
	sc := d.Schedule
	if len(sc.Baselines) != 1 || sc.Baseline[t3].PlannedEnd != "2026-02-15" {
		t.Fatalf("baseline %+v", sc.Baseline[t3])
	}
	// التوريد 20 يوم و50% ← باقي 10 من 02-01 ← 02-10؛ التركيب 21 يوم ← 02-11..03-03؛ الفحص 15 يوم ← 03-04..03-18
	if sc.Cpm.ForecastFinish != "2026-03-18" || len(sc.Cpm.CriticalPath) != 3 {
		t.Fatalf("cpm %+v", sc.Cpm)
	}
	found := false
	for _, al := range d.Metrics.Alerts {
		found = found || (al.Level == "warn" && strings.HasPrefix(al.Text, "حسب المسار الحرج"))
	}
	if !found {
		t.Fatalf("إنذار المسار الحرج ما طلع %+v", d.Metrics.Alerts)
	}
}
