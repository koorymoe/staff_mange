package service

import (
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
)

// 🧮 (12-11) تحليل سعر البند: السطور تنحسب بالهدر، والنسب تنطبق، و«طبّق» بس يكتب على البند،
// والسطر المشال ما ينحسب، وبلا سطور «طبّق» ينرفض.
func TestPmBoqRateLive(t *testing.T) {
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
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'مهندس كميات', $2, 'ADMIN', 'ACTIVE')`, a, "br_"+a[:6])
	defer func() {
		q := `(SELECT id FROM "PmProject" WHERE "createdById" = $1)`
		db.Exec(`DELETE FROM "PmBoqRate" WHERE "boqItemId" IN (SELECT id FROM "PmBoqItem" WHERE "projectId" IN `+q+`)`, a) //nolint:errcheck
		for _, tb := range []string{"PmBoqItem", "PmEvent"} {
			db.Exec(`DELETE FROM "`+tb+`" WHERE "projectId" IN `+q, a) //nolint:errcheck
		}
		db.Exec(`DELETE FROM "PmProject" WHERE "createdById" = $1`, a) //nolint:errcheck
		db.Exec(`DELETE FROM "Employee" WHERE id = $1`, a)             //nolint:errcheck
	}()
	s := NewPmService(db)
	str := func(v string) *string { return &v }
	pid, err := s.CreateProject(a, PmProjectInput{Name: "بناية تجربة للتسعير", Kind: "construction", Status: "tender", ClientName: "زبون تجربة"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.AddBoq(a, pid, PmBoqInput{Code: "03.01", Section: "خرسانة", Description: "صب خرسانة مسلحة للسقوف", Unit: "م³", Qty: 120, UnitCost: 150_000, UnitPrice: 180_000})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ApplyBoqAnalysis(a, b); err == nil || !strings.Contains(err.Error(), "ماكو سطور") {
		t.Fatal("طبّق بلا سطور مر", err)
	}
	for _, bad := range []PmRateInput{{Kind: "x", Description: "إسمنت", Unit: "كيس", QtyPerUnit: 1, Rate: 1}, {Kind: "material", Description: "إسمنت", Unit: "كيس", QtyPerUnit: 0, Rate: 1},
		{Kind: "material", Description: "إسمنت", Unit: "كيس", QtyPerUnit: 1, Rate: 1, WastePct: 60}, {Kind: "material", Description: "إ", Unit: "كيس", QtyPerUnit: 1, Rate: 1}} {
		if _, err := s.AddBoqRate(a, b, bad); err == nil {
			t.Fatalf("سطر غلط مر %+v", bad)
		}
	}
	lines := []PmRateInput{
		{Kind: "material", Description: "إسمنت مقاوم", Unit: "كيس", QtyPerUnit: 7, Rate: 9_000, WastePct: 5},
		{Kind: "material", Description: "رمل وحصى", Unit: "م³", QtyPerUnit: 1.3, Rate: 25_000},
		{Kind: "labor", Description: "خلفة وعمال صب", Unit: "م³", QtyPerUnit: 1, Rate: 30_000},
		{Kind: "equipment", Description: "خباطة ومضخة", Unit: "ساعة", QtyPerUnit: 0.25, Rate: 40_000},
	}
	for _, l := range lines {
		if _, err := s.AddBoqRate(a, b, l); err != nil {
			t.Fatal(err)
		}
	}
	wrong, _ := s.AddBoqRate(a, b, PmRateInput{Kind: "other", Description: "سطر غلط", Unit: "عدد", QtyPerUnit: 1, Rate: 1_000_000})
	if err := s.ArchiveBoqRate(a, wrong, ""); err == nil {
		t.Fatal("شيل بلا سبب مر")
	}
	if err := s.ArchiveBoqRate(a, wrong, "انضاف بالغلط"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetBoqMarkup(a, b, PmMarkupInput{OverheadPct: 101}); err == nil {
		t.Fatal("نسبة فوق 100 مرت")
	}
	if err := s.SetBoqMarkup(a, b, PmMarkupInput{OverheadPct: 10, ProfitPct: 15}); err != nil {
		t.Fatal(err)
	}
	an, err := s.BoqAnalysis(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(an.Lines) != 4 || an.Calc.Direct != 138_650 || an.Calc.Cost != 152_515 || an.Calc.Price != 175_392 || an.Lines[0].LineCost == 0 {
		t.Fatalf("التحليل %+v %d", an.Calc, len(an.Lines))
	}
	x, _ := s.Get(pid)
	if x.Boq[0].UnitCost != 150_000 || x.Boq[0].RateCost != 152_515 || x.Boq[0].Rates != 4 {
		t.Fatalf("قبل «طبّق» البند لازم يبقى على رقمه %+v", x.Boq[0])
	}
	if err := s.ApplyBoqAnalysis(a, b); err != nil {
		t.Fatal(err)
	}
	x, _ = s.Get(pid)
	if x.Boq[0].UnitCost != 152_515 || x.Boq[0].UnitPrice != 175_392 {
		t.Fatalf("«طبّق» ما كتب %+v", x.Boq[0])
	}
	// اليدوي يبقى ممكن بعد التطبيق
	if err := s.UpdateBoq(a, b, PmBoqInput{Code: "03.01", Section: "خرسانة", Description: "صب خرسانة مسلحة للسقوف", Unit: "م³", Qty: 120, UnitCost: 150_000, UnitPrice: 185_000, TaskID: str("")}); err != nil {
		t.Fatal(err)
	}
	if err := s.ArchiveBoq(a, b, "تجربة"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddBoqRate(a, b, lines[0]); err == nil {
		t.Fatal("سطر على بند مؤرشف مر")
	}
}
