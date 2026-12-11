package service

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
	"staffmange-api/internal/repository"
)

// المرحلة ٦ب (12-11) — v2 ATTENDANCE.md ١.٥: العطلة الرسمية يحددها المالك، وباليوم ماحد غايب.
func TestPublicHolidayLive(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود")
	}
	db := sqlx.MustConnect("postgres", dsn)
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	// يوم ماضٍ ثابت داخل نافذة ماتركس (٧ أيام) — بتوقيت بغداد
	now := time.Now().In(debriefLoc)
	d := now.AddDate(0, 0, -2)
	day := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, debriefLoc)
	key := day.Format("2006-01-02")
	cleanup := func() {
		db.Exec(`DELETE FROM "MatrixScore" WHERE "employeeId" LIKE 'ph_%'`)
		db.Exec(`ALTER TABLE "PublicHoliday" DISABLE TRIGGER public_holiday_guard_trg`)
		db.Exec(`DELETE FROM "PublicHoliday" WHERE day = $1::date`, key)
		db.Exec(`ALTER TABLE "PublicHoliday" ENABLE TRIGGER public_holiday_guard_trg`)
		db.Exec(`DELETE FROM "Employee" WHERE id LIKE 'ph_%'`)
	}
	cleanup()
	t.Cleanup(func() { cleanup(); db.Close() })
	db.MustExec(`INSERT INTO "Employee" (id, name, username, password, role, status, "createdAt") VALUES
		('ph_a', 'ph_a', 'ph_a', 'x', 'SALES', 'ACTIVE', now() - interval '30 days')`)
	// غياب مكتوب سابقاً بذاك اليوم
	repo := repository.NewMatrixScoreRepository(db)
	lbl := "يوم " + key
	if _, err := repo.Add(repository.MatrixScoreRow{EmployeeID: "ph_a", Source: "DAY", SourceID: key, SourceLabel: &lbl,
		Rule: "ATTENDANCE", Points: 0, MaxPoints: 2, Reason: "غياب", At: day.Add(12 * time.Hour).UTC()}); err != nil {
		t.Fatal(err)
	}
	live := func() int {
		var n int
		db.Get(&n, `SELECT count(*) FROM "MatrixScore" WHERE "employeeId" = 'ph_a' AND rule = 'ATTENDANCE' AND "sourceId" = $1 AND "cancelledAt" IS NULL`, key)
		return n
	}

	s := NewPublicHolidayService(db)
	if _, err := s.Add("", "11-12-2026", "عطلة"); err == nil {
		t.Fatal("تاريخ غلط انقبل")
	}
	h, err := s.Add("", key, "عطلة رسمية")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Add("", key, "ثانية"); err == nil {
		t.Fatal("عطلتان بنفس اليوم")
	}
	if live() != 0 {
		t.Fatal("غياب يوم العطلة ما انلغى")
	}
	// ماتركس ما يكتب غياب يوم العطلة
	if ok, err := repo.IsHoliday(day); err != nil || !ok {
		t.Fatalf("IsHoliday: %v %v", ok, err)
	}
	// الانضباط ما يحكم على يوم العطلة (لا غياب)
	disc, err := Disciplines(db, []string{"ph_a"}, day, day.AddDate(0, 0, 1), now)
	if err != nil {
		t.Fatal(err)
	}
	if x := disc["ph_a"]; x != nil && x.Absent > 0 {
		t.Fatalf("الانضباط حسب غياب يوم العطلة: %+v", x)
	}
	// القاعدة تمنع الحذف والتعديل
	if _, err := db.Exec(`DELETE FROM "PublicHoliday" WHERE id = $1`, h.ID); err == nil || !strings.Contains(err.Error(), "لا تُحذف") {
		t.Fatalf("الحذف عبر: %v", err)
	}
	if _, err := db.Exec(`UPDATE "PublicHoliday" SET name = 'تغيير' WHERE id = $1`, h.ID); err == nil {
		t.Fatal("التعديل عبر")
	}
	// الإيقاف يحتاج سبباً، ويرجّع الغياب كما كان
	if err := s.Stop("", h.ID, ""); err == nil {
		t.Fatal("إيقاف بلا سبب")
	}
	if err := s.Stop("", h.ID, "أُلغيت العطلة"); err != nil {
		t.Fatal(err)
	}
	if err := s.Stop("", h.ID, "مرة ثانية"); err == nil {
		t.Fatal("إيقاف الموقوفة مرتين")
	}
	if live() != 1 {
		t.Fatal("الغياب ما رجع بعد إيقاف العطلة")
	}
	if ok, _ := repo.IsHoliday(day); ok {
		t.Fatal("العطلة الموقوفة بعدها سارية")
	}
	// بعد الإيقاف تنضاف عطلة جديدة لنفس اليوم
	h2, err := s.Add("", key, "عطلة مصحّحة")
	if err != nil {
		t.Fatal(err)
	}
	list, err := s.List(day.Year())
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, x := range list {
		if x.Day == key {
			seen++
		}
	}
	if seen != 2 || h2.Day != key {
		t.Fatalf("القائمة: %d %+v", seen, h2)
	}
}
