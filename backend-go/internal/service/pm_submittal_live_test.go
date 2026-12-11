package service

import (
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
)

func TestPmSubmittalLive(t *testing.T) {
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
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'مهندس مكتب فني', $2, 'ADMIN', 'ACTIVE')`, a, "sb_"+a[:6])
	defer func() {
		q := `(SELECT id FROM "PmProject" WHERE "createdById" = $1)`
		db.Exec(`UPDATE "PmSubmittal" SET "parentId"=NULL, revision=0 WHERE "projectId" IN `+q, a) //nolint:errcheck
		for _, tb := range []string{"PmSubmittal", "PmEvent"} {
			db.Exec(`DELETE FROM "`+tb+`" WHERE "projectId" IN `+q, a) //nolint:errcheck
		}
		db.Exec(`DELETE FROM "PmProject" WHERE "createdById" = $1`, a) //nolint:errcheck
		db.Exec(`DELETE FROM "Employee" WHERE id = $1`, a)             //nolint:errcheck
	}()
	s := NewPmService(db)
	pid, err := s.CreateProject(a, PmProjectInput{Name: "برج تجربة للتقديمات", Kind: "construction", Status: "tender", ClientName: "زبون تجربة"})
	if err != nil {
		t.Fatal(err)
	}
	today := s.Today()
	past := today.AddDate(0, 0, -10).Format("2006-01-02")
	due := today.AddDate(0, 0, -2).Format("2006-01-02")
	disc := "electrical"
	for _, bad := range []PmSubmittalInput{{Kind: "x", Title: "كابلات", SubmittedOn: past}, {Kind: "material", Title: "ك", SubmittedOn: past},
		{Kind: "material", Title: "كابلات", SubmittedOn: past, DueDate: strp(today.AddDate(0, 0, -20).Format("2006-01-02"))}} {
		if _, err := s.AddSubmittal(a, pid, bad); err == nil {
			t.Fatalf("تقديم غلط مر %+v", bad)
		}
	}
	x1, err := s.AddSubmittal(a, pid, PmSubmittalInput{Kind: "material", Discipline: &disc, Title: "كابلات نحاسية 4×16 ملم²", Reviewer: strp("الاستشاري"), SubmittedOn: past, DueDate: &due})
	if err != nil {
		t.Fatal(err)
	}
	d, _ := s.Get(pid)
	found := false
	for _, al := range d.Metrics.Alerts {
		found = found || strings.Contains(al.Text, "تجاوز موعد الرد")
	}
	if !found {
		t.Fatal("التأخير ما نذر", d.Metrics.Alerts)
	}
	if err := s.ReplySubmittal(a, x1, PmSubmittalReply{Status: "rejected", RepliedOn: today.Format("2006-01-02")}); err == nil {
		t.Fatal("رفض بلا سبب")
	}
	if _, err := s.ResubmitSubmittal(a, x1, today.Format("2006-01-02"), nil); err == nil {
		t.Fatal("إعادة تقديم قبل الرد")
	}
	if err := s.ReplySubmittal(a, x1, PmSubmittalReply{Status: "rejected", Reply: strp("المقطع أقل من المطلوب"), RepliedOn: today.Format("2006-01-02")}); err != nil {
		t.Fatal(err)
	}
	x2, err := s.ResubmitSubmittal(a, x1, today.Format("2006-01-02"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ResubmitSubmittal(a, x1, today.Format("2006-01-02"), nil); err == nil {
		t.Fatal("إعادة تقديم مرتين لنفس المراجعة")
	}
	if err := s.ReplySubmittal(a, x2, PmSubmittalReply{Status: "approved", RepliedOn: today.Format("2006-01-02")}); err != nil {
		t.Fatal(err)
	}
	list, err := s.Submittals(pid)
	if err != nil || len(list) != 2 || list[0].Revision != 1 || list[0].Status != "approved" || !list[1].Superseded {
		t.Fatalf("%+v %v", list, err)
	}
	x3, _ := s.AddSubmittal(a, pid, PmSubmittalInput{Kind: "method", Title: "طريقة صب السقف", SubmittedOn: past})
	if l, err := s.Submittals(pid); err != nil || len(l) != 3 || l[0].Overdue {
		t.Fatal("تقديم بلا موعد كسر القائمة", err)
	}
	if err := s.CancelSubmittal(a, x3, "س"); err == nil {
		t.Fatal("إلغاء بلا سبب")
	}
	if err := s.CancelSubmittal(a, x3, "تغيّر التصميم"); err != nil {
		t.Fatal(err)
	}
}
