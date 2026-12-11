package service

import (
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
)

func TestPmDisciplineLive(t *testing.T) {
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
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'مهندس تخطيط', $2, 'ADMIN', 'ACTIVE')`, a, "ds_"+a[:6])
	defer func() {
		q := `(SELECT id FROM "PmProject" WHERE "createdById" = $1)`
		for _, tb := range []string{"PmBoqItem", "PmTask", "PmEvent"} {
			db.Exec(`DELETE FROM "`+tb+`" WHERE "projectId" IN `+q, a) //nolint:errcheck
		}
		db.Exec(`DELETE FROM "PmProject" WHERE "createdById" = $1`, a) //nolint:errcheck
		db.Exec(`DELETE FROM "Employee" WHERE id = $1`, a)             //nolint:errcheck
	}()
	s := NewPmService(db)
	pid, err := s.CreateProject(a, PmProjectInput{Name: "مجمع تجربة متعدد الاختصاصات", Kind: "construction", Status: "tender", ClientName: "زبون تجربة"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetDisciplines(a, pid, []string{"civil", "nope"}); err == nil {
		t.Fatal("اختصاص وهمي انقبل")
	}
	if err := s.SetDisciplines(a, pid, []string{"civil", "electrical", "civil"}); err != nil {
		t.Fatal(err)
	}
	// القالب ما يحط أرقام: بلا مدة أو كمية يرفض.
	for _, bad := range []PmApplyTemplateInput{
		{Discipline: "roads"},
		{Discipline: "roads", Start: "2027-01-01", Phases: []PmTplPhaseIn{{Code: "1", Days: 0}}},
		{Discipline: "roads", Items: []PmTplItemIn{{Code: "02", Qty: 0}}},
		{Discipline: "roads", Items: []PmTplItemIn{{Code: "99", Qty: 1}}},
		{Discipline: "roads", Phases: []PmTplPhaseIn{{Code: "1", Days: 5}}},
	} {
		if _, err := s.ApplyTemplate(a, pid, bad); err == nil {
			t.Fatalf("تطبيق غلط مر %+v", bad)
		}
	}
	res, err := s.ApplyTemplate(a, pid, PmApplyTemplateInput{Discipline: "roads", Start: "2027-01-10",
		Phases: []PmTplPhaseIn{{Code: "1", Days: 5}, {Code: "2", Days: 10}},
		Items:  []PmTplItemIn{{Code: "02", Qty: 1200, UnitPrice: 25_000}, {Code: "06", Qty: 8000, UnitPrice: 12_000, UnitCost: 9_000}}})
	if err != nil || res.Phases != 2 || res.Items != 2 {
		t.Fatal(res, err)
	}
	d, err := s.Get(pid)
	if err != nil {
		t.Fatal(err)
	}
	if got := []string(d.Project.Disciplines); len(got) != 3 || got[2] != "roads" {
		t.Fatal("الاختصاص ما انضاف", got)
	}
	var second struct {
		Start string  `db:"s"`
		End   string  `db:"e"`
		Pred  *string `db:"p"`
	}
	if err := db.Get(&second, `SELECT to_char("plannedStart",'YYYY-MM-DD') s, to_char("plannedEnd",'YYYY-MM-DD') e, "predecessorId" p FROM "PmTask" WHERE "projectId"=$1 AND code='RD-2'`, pid); err != nil {
		t.Fatal(err)
	}
	if second.Start != "2027-01-15" || second.End != "2027-01-24" || second.Pred == nil {
		t.Fatalf("التسلسل غلط %+v", second)
	}
	// نفس البند مرة ثانية = مكرر، والمعاملة كلها ترجع.
	if _, err := s.ApplyTemplate(a, pid, PmApplyTemplateInput{Discipline: "roads", Start: "2027-02-01",
		Phases: []PmTplPhaseIn{{Code: "3", Days: 3}}, Items: []PmTplItemIn{{Code: "02", Qty: 1}}}); err == nil {
		t.Fatal("بند مكرر مر")
	}
	var n int
	db.Get(&n, `SELECT count(*) FROM "PmTask" WHERE "projectId"=$1`, pid) //nolint:errcheck
	if n != 2 {
		t.Fatal("المعاملة ما رجعت، المراحل:", n)
	}
}
