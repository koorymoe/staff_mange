package service

import (
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
)

// TestPmDailyLive سطور اليومية: عمالة ومعدات وتوقفات، والتحقق، والإلغاء بسبب، وتجميع التقرير.
func TestPmDailyLive(t *testing.T) {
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
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'مهندس موقع اليومية', $2, 'ADMIN', 'ACTIVE')`, a, "dl_"+a[:6])
	s := NewPmService(db)
	st, en := s.Today().AddDate(0, -1, 0).Format("2006-01-02"), s.Today().AddDate(0, 6, 0).Format("2006-01-02")
	pid, err := s.CreateProject(a, PmProjectInput{Name: "عمارة تجربة اليومية", Kind: "construction", Status: "active", ClientName: "زبون تجربة", StartDate: &st, EndDate: &en})
	if err != nil {
		t.Fatal(err)
	}
	party, err := s.AddParty(a, PmPartyInput{Name: "مقاول لياسة تجربة " + a[:6], Trade: "finishing"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		db.Exec(`DELETE FROM "PmLogLine" WHERE "projectId"=$1`, pid)  //nolint:errcheck
		db.Exec(`DELETE FROM "PmDailyLog" WHERE "projectId"=$1`, pid) //nolint:errcheck
		db.Exec(`DELETE FROM "PmEvent" WHERE "projectId"=$1`, pid)    //nolint:errcheck
		db.Exec(`DELETE FROM "PmProject" WHERE id=$1`, pid)           //nolint:errcheck
		db.Exec(`DELETE FROM "PmParty" WHERE id=$1`, party)           //nolint:errcheck
		db.Exec(`DELETE FROM "Employee" WHERE id=$1`, a)              //nolint:errcheck
	}()
	today := s.Today()
	d1, d2 := today.AddDate(0, 0, -1).Format("2006-01-02"), today.Format("2006-01-02")
	for _, d := range []string{d1, d2} {
		if err := s.SaveLog(a, pid, PmLogInput{LogDate: d, Workers: 12, Summary: "صب سقف الطابق الأول"}); err != nil {
			t.Fatal(err)
		}
	}
	var l1, l2 string
	db.Get(&l1, `SELECT id FROM "PmDailyLog" WHERE "projectId"=$1 AND "logDate"=$2`, pid, d1) //nolint:errcheck
	db.Get(&l2, `SELECT id FROM "PmDailyLog" WHERE "projectId"=$1 AND "logDate"=$2`, pid, d2) //nolint:errcheck

	bad := []PmLogLineInput{
		{Kind: "x", Category: "own", Label: "حداد", Qty: intp(3), Hours: 8},
		{Kind: "crew", Category: "owned", Label: "حداد", Qty: intp(3), Hours: 8},
		{Kind: "crew", Category: "own", Label: "حداد", Hours: 8},
		{Kind: "crew", Category: "own", Label: "حداد", Qty: intp(3), Hours: 25},
		{Kind: "crew", Category: "own", Label: "ح", Qty: intp(3), Hours: 8},
		{Kind: "crew", Category: "own", Label: "حداد", Qty: intp(3), Hours: 8, PartyID: &party},
		{Kind: "stoppage", Category: "rain", Label: "مطر", Hours: 2},
	}
	for _, b := range bad {
		if _, err := s.AddLogLine(a, l1, b); err == nil {
			t.Fatalf("سطر غلط مر %+v", b)
		}
	}
	if _, err := s.AddLogLine(a, "ماكو", PmLogLineInput{Kind: "crew", Category: "own", Label: "حداد", Qty: intp(3), Hours: 8}); err != ErrPmNotFound {
		t.Fatal("يومية غير موجودة", err)
	}
	add := func(log string, in PmLogLineInput) string {
		id, err := s.AddLogLine(a, log, in)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	add(l1, PmLogLineInput{Kind: "crew", Category: "own", Label: "حداد", Qty: intp(4), Hours: 8})
	add(l1, PmLogLineInput{Kind: "crew", Category: "sub", Label: "لياس", Qty: intp(6), Hours: 7.5, PartyID: &party})
	add(l1, PmLogLineInput{Kind: "equipment", Category: "rented", Label: "مضخة كونكريت", Qty: intp(1), Hours: 5})
	add(l1, PmLogLineInput{Kind: "stoppage", Category: "materials", Label: "تأخر وصول الحديد", Hours: 2})
	add(l2, PmLogLineInput{Kind: "crew", Category: "own", Label: "حداد", Qty: intp(5), Hours: 8})
	wrong := add(l2, PmLogLineInput{Kind: "crew", Category: "own", Label: "نجار", Qty: intp(50), Hours: 8})
	add(l2, PmLogLineInput{Kind: "stoppage", Category: "weather", Label: "غبار شديد", Hours: 1.5})
	if err := s.VoidLogLine(a, wrong, "ك"); err == nil {
		t.Fatal("إلغاء بلا سبب")
	}
	if err := s.VoidLogLine(a, wrong, "العدد مكتوب غلط"); err != nil {
		t.Fatal(err)
	}
	if err := s.VoidLogLine(a, wrong, "مرة ثانية"); err == nil {
		t.Fatal("إلغاء مكرر")
	}

	r, err := s.DailyReport(pid, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Days) != 14 || r.Totals.LogDays != 2 || len(r.Lines) != 6 {
		t.Fatal("الأيام/السطور", len(r.Days), r.Totals.LogDays, len(r.Lines))
	}
	// رجل·ساعة: 4×8 + 6×7.5 + 5×8 = 32 + 45 + 40 = 117
	if r.Totals.ManHours != 117 || r.Totals.EquipHours != 5 || r.Totals.StopHours != 3.5 || r.Totals.PeakCrew != 10 {
		t.Fatalf("المجاميع %+v", r.Totals)
	}
	if r.Trades[0].Label != "حداد" || r.Trades[0].Hours != 72 || r.Trades[0].Count != 9 {
		t.Fatalf("المهن %+v", r.Trades)
	}
	if len(r.Stoppages) != 2 || r.Stoppages[0].Label != "نقص مواد" {
		t.Fatalf("التوقفات %+v", r.Stoppages)
	}
	last := r.Days[len(r.Days)-1]
	if last.Date != d2 || last.LogID == nil || last.Headcount != 5 || last.ByTrade["حداد"] != 40 {
		t.Fatalf("اليوم الأخير %+v", last)
	}
	for _, bad := range [][2]string{{"x", ""}, {d2, d1}, {"2026-01-01", "2026-12-01"}} {
		if _, err := s.DailyReport(pid, bad[0], bad[1]); err == nil {
			t.Fatal("مدة غلط مرت", bad)
		}
	}
	if _, err := s.DailyReport("ماكو", "", ""); err != ErrPmNotFound {
		t.Fatal("مشروع غير موجود", err)
	}
	// القاعدة تحمي نفسها: ساعات صفر ومعدة بلا عدد
	if _, err := db.Exec(`INSERT INTO "PmLogLine" ("projectId","logId",kind,category,label,qty,hours,"createdById") VALUES ($1,$2,'equipment','owned','حفارة',NULL,3,$3)`, pid, l1, a); err == nil {
		t.Fatal("القاعدة قبلت معدة بلا عدد")
	}
	if _, err := db.Exec(`UPDATE "PmLogLine" SET "voidedAt"=now(), "voidedById"=$2 WHERE "logId"=$1 AND "voidedAt" IS NULL`, l1, a); err == nil {
		t.Fatal("القاعدة قبلت إلغاء بلا سبب")
	}
}
