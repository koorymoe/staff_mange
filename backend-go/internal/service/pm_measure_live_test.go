package service

import (
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
)

func TestMeasureQty(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	cases := []struct {
		in   PmMeasureInput
		want float64
		bad  bool
	}{
		{PmMeasureInput{Count: 2, Length: f(5), Width: f(4), Height: f(0.3)}, 12, false},
		{PmMeasureInput{Count: 3, Length: f(12.5)}, 37.5, false},
		{PmMeasureInput{Count: 1, Qty: f(7)}, 7, false},
		{PmMeasureInput{Count: 1}, 0, true},
		{PmMeasureInput{Count: 0, Qty: f(1)}, 0, true},
		{PmMeasureInput{Count: 1, Length: f(-1)}, 0, true},
		{PmMeasureInput{Count: 1, Length: f(2), Qty: f(3)}, 0, true},
	}
	for _, c := range cases {
		q, err := MeasureQty(c.in)
		if (err != nil) != c.bad || (!c.bad && q != c.want) {
			t.Fatalf("%+v → %v %v", c.in, q, err)
		}
	}
}

func TestPmMeasureLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("بلا DATABASE_URL")
	}
	db := sqlx.MustConnect("postgres", url)
	defer db.Close()
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	a, b := uuid.NewString(), uuid.NewString()
	for i, id := range []string{a, b} {
		db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, $2, $3, 'ADMIN', 'ACTIVE')`, id, []string{"مساح", "مهندس مقيم"}[i], "ms_"+id[:6])
	}
	defer func() {
		q := `(SELECT id FROM "PmProject" WHERE "createdById" = $1)`
		for _, tb := range []string{"PmMeasure", "PmBoqItem", "PmEvent"} {
			db.Exec(`DELETE FROM "`+tb+`" WHERE "projectId" IN `+q, a) //nolint:errcheck
		}
		db.Exec(`DELETE FROM "PmProject" WHERE "createdById" = $1`, a) //nolint:errcheck
		db.Exec(`DELETE FROM "Employee" WHERE id IN ($1,$2)`, a, b)    //nolint:errcheck
	}()
	s := NewPmService(db)
	f := func(v float64) *float64 { return &v }
	pid, err := s.CreateProject(a, PmProjectInput{Name: "بناية تجربة للذرعة", Kind: "construction", Status: "tender", ClientName: "زبون تجربة"})
	if err != nil {
		t.Fatal(err)
	}
	boq, err := s.AddBoq(a, pid, PmBoqInput{Code: "CV-04", Section: "خرسانة", Description: "خرسانة مسلحة للسقوف", Unit: "م³", Qty: 100, UnitPrice: 180_000})
	if err != nil {
		t.Fatal(err)
	}
	day := s.Today().Format("2006-01-02")
	if _, err := s.AddMeasure(a, boq, PmMeasureInput{MeasDate: "2999-01-01", Location: "السقف الأول", Count: 1, Qty: f(1)}); err == nil {
		t.Fatal("تاريخ مستقبلي مر")
	}
	m1, err := s.AddMeasure(a, boq, PmMeasureInput{MeasDate: day, Location: "السقف الأول — المحور A", Count: 1, Length: f(20), Width: f(10), Height: f(0.15)})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DecideMeasure(a, m1, true, nil); err == nil {
		t.Fatal("القائس اعتمد قياسه")
	}
	if _, err := db.Exec(`UPDATE "PmMeasure" SET status='approved', "decidedById"="createdById", "decidedAt"=now() WHERE id=$1`, m1); err == nil {
		t.Fatal("القاعدة سمحت للقائس يعتمد")
	}
	if err := s.DecideMeasure(b, m1, true, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.DecideMeasure(b, m1, true, nil); err == nil {
		t.Fatal("اعتماد مرتين")
	}
	m2, _ := s.AddMeasure(a, boq, PmMeasureInput{MeasDate: day, Location: "السقف الأول — المحور B", Count: 1, Qty: f(5)})
	if err := s.DecideMeasure(b, m2, false, nil); err == nil {
		t.Fatal("رفض بلا سبب")
	}
	if err := s.DecideMeasure(b, m2, false, strp("القياس مكرر")); err != nil {
		t.Fatal(err)
	}
	sh, err := s.MeasureSheet(boq)
	if err != nil || sh.Approved != 30 || sh.Pending != 0 || sh.Item.DoneQty != 30 || len(sh.Measures) != 2 {
		t.Fatalf("%+v %v", sh, err)
	}
	if err := s.VoidMeasure(b, m1, "خطأ في الأبعاد"); err != nil {
		t.Fatal(err)
	}
	sh, _ = s.MeasureSheet(boq)
	if sh.Item.DoneQty != 0 || sh.Approved != 0 {
		t.Fatal("الإلغاء ما نقص المنجز", sh.Item.DoneQty)
	}
}

