package service

import (
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
)

// TestPmAftercareLive صفحة ما بعد التسليم: المشاريع المسلَّمة بفترة ضمانها (سارية، قريبة الانتهاء، خلصت)،
// وعيوب الضمان المفتوحة، وبنود ملف التسليم الناقصة، وضمانات المصنّع بالأقرب انتهاءً؛ وغير المسلَّم ما يطلع.
func TestPmAftercareLive(t *testing.T) {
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
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'مهندس صيانة', $2, 'ADMIN', 'ACTIVE')`, a, "ac_"+a[:6])
	defer func() {
		for _, tb := range []string{"PmSiteItem", "PmHandoverDoc", "PmEvent"} {
			db.Exec(`DELETE FROM "`+tb+`" WHERE "projectId" IN (SELECT id FROM "PmProject" WHERE "createdById" = $1)`, a) //nolint:errcheck
		}
		db.Exec(`DELETE FROM "PmProject" WHERE "createdById" = $1`, a) //nolint:errcheck
		db.Exec(`DELETE FROM "Employee" WHERE id = $1`, a)             //nolint:errcheck
	}()
	s := NewPmService(db)
	today := s.Today()
	day := func(n int) *string { v := today.AddDate(0, 0, n).Format("2006-01-02"); return &v }
	mk := func(name string, handover int, months int) string {
		t.Helper()
		id, err := s.CreateProject(a, PmProjectInput{Name: name, Kind: "solar", Status: "active", ClientName: "زبون", ContractValue: 50_000_000,
			StartDate: day(-300), EndDate: day(-30)})
		if err != nil {
			t.Fatal(err)
		}
		if handover != 0 {
			if err := s.HandoverProject(a, id, PmHandoverInput{Date: *day(handover), DlpMonths: months}); err != nil {
				t.Fatal(err)
			}
		}
		return id
	}
	soon := mk("منظومة ضمانها قريب الانتهاء", -5, 1)
	ended := mk("منظومة ضمانها خلص", -100, 1)
	running := mk("منظومة ضمانها ساري", -10, 12)
	notYet := mk("منظومة بعدها ما تسلّمت", 0, 0)

	if _, err := s.AddSiteItem(a, soon, PmSiteInput{Kind: "punch", Title: "عاكس يطفي وقت الظهر"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddHandoverDoc(a, soon, PmHandoverDocInput{Kind: "om_manual", Title: "دليل تشغيل العاكس"}); err != nil {
		t.Fatal(err)
	}
	w1, err := s.AddHandoverDoc(a, running, PmHandoverDocInput{Kind: "warranty", Title: "ضمان العاكس", WarrantyFrom: day(-700), WarrantyUntil: day(20)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddHandoverDoc(a, running, PmHandoverDocInput{Kind: "warranty", Title: "ضمان الألواح", WarrantyFrom: day(-10), WarrantyUntil: day(9000)}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddHandoverDoc(a, notYet, PmHandoverDocInput{Kind: "warranty", Title: "ضمان قديم منتهي", WarrantyFrom: day(-900), WarrantyUntil: day(-200)}); err != nil {
		t.Fatal(err)
	}

	ac, err := s.Aftercare()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]PmAftercareProject{}
	for _, p := range ac.Projects {
		got[p.ID] = p
	}
	if _, ok := got[notYet]; ok {
		t.Fatal("مشروع غير مسلَّم طلع")
	}
	if p := got[soon]; p.DlpLeft < 0 || p.DlpLeft > 30 || p.OpenDefects != 1 || p.DocsMissing != 1 {
		t.Fatalf("القريب %+v", p)
	}
	if p := got[ended]; p.DlpLeft >= 0 {
		t.Fatalf("المنتهي %+v", p)
	}
	if p := got[running]; p.DlpLeft < 300 || p.OpenDefects != 0 {
		t.Fatalf("الساري %+v", p)
	}
	sm := ac.Summary
	if sm.InDlp < 2 || sm.EndingSoon < 1 || sm.Ended < 1 || sm.OpenDefects < 1 || sm.Warranties < 2 || sm.WarrSoon < 1 {
		t.Fatalf("الملخص %+v", sm)
	}
	var order []string
	for _, w := range ac.Warranties {
		if w.ProjectID == running || w.ProjectID == notYet {
			order = append(order, w.Title)
		}
	}
	if len(order) != 2 || order[0] != "ضمان العاكس" || order[1] != "ضمان الألواح" { // المنتهي من 200 يوم ما يطلع
		t.Fatalf("الضمانات %v", order)
	}
	// الضمان المعفى ما يطلع
	if err := s.WaiveHandoverDoc(a, w1, "استبدل بعاكس جديد"); err != nil {
		t.Fatal(err)
	}
	ac, _ = s.Aftercare()
	for _, w := range ac.Warranties {
		if w.Title == "ضمان العاكس" && w.ProjectID == running {
			t.Fatal("ضمان معفى طلع")
		}
	}
}
