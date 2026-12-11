package service

import (
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
)

// TestPmLookaheadLive خطة الأسابيع الثلاثة: المتأخرة أولاً، واللي فات موعد بدايتها، وعلامات الأسابيع،
// والمنتظرة لمهمة سابقة، والمنجزة والبعيدة ما تطلع؛ والمواعيد من الاجتماعات والمراسلات والرخص والموقع.
func TestPmLookaheadLive(t *testing.T) {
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
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'مهندس تخطيط', $2, 'ADMIN', 'ACTIVE')`, a, "la_"+a[:6])
	defer func() {
		q := `(SELECT id FROM "PmProject" WHERE "createdById" = $1)`
		db.Exec(`DELETE FROM "PmMeetingAction" WHERE "meetingId" IN (SELECT id FROM "PmMeeting" WHERE "projectId" IN `+q+`)`, a) //nolint:errcheck
		db.Exec(`UPDATE "PmTask" SET "predecessorId" = NULL WHERE "projectId" IN `+q, a)                                         //nolint:errcheck
		for _, tb := range []string{"PmMeeting", "PmLetter", "PmPermit", "PmSiteItem", "PmTask", "PmEvent"} {
			db.Exec(`DELETE FROM "`+tb+`" WHERE "projectId" IN `+q, a) //nolint:errcheck
		}
		db.Exec(`DELETE FROM "PmProject" WHERE "createdById" = $1`, a) //nolint:errcheck
		db.Exec(`DELETE FROM "Employee" WHERE id = $1`, a)             //nolint:errcheck
	}()
	s := NewPmService(db)
	today := s.Today()
	day := func(n int) string { return today.AddDate(0, 0, n).Format("2006-01-02") }
	str := func(v string) *string { return &v }
	pid, err := s.CreateProject(a, PmProjectInput{Name: "مشروع تخطيط أسابيع", Kind: "construction", Status: "active", ClientName: "زبون",
		ContractValue: 10_000_000, StartDate: str(day(-60)), EndDate: str(day(120))})
	if err != nil {
		t.Fatal(err)
	}
	task := func(code string, st, en, progress int, pred *string, started bool) string {
		t.Helper()
		in := PmTaskInput{Code: code, Name: "مهمة " + code, Weight: 1, PlannedStart: day(st), PlannedEnd: day(en), Progress: progress, PredecessorID: pred, OwnerID: &a}
		if started || progress > 0 {
			in.ActualStart = str(day(st))
		}
		if progress == 100 {
			in.ActualEnd = str(day(en))
		}
		id, err := s.AddTask(a, pid, in)
		if err != nil {
			t.Fatal(code, err)
		}
		return id
	}
	task("DONE", -30, -20, 100, nil, true)
	late := task("LATE", -20, -3, 60, nil, true)
	task("NOSTART", -4, 10, 0, nil, false)
	task("W2", 8, 12, 0, nil, false)
	task("BLOCK", 15, 30, 0, &late, false)
	task("FAR", 40, 50, 0, nil, false)

	if _, err := s.AddMeeting(a, pid, PmMeetingInput{Kind: "progress", MeetingDate: day(-7), Title: "اجتماع التقدم", Actions: []PmMeetingActionInput{
		{Text: "تقديم الجدول المحدث", Owner: "مدير المشروع", DueDate: str(day(-2))},
		{Text: "قرار بعيد", Owner: "المهندس", DueDate: str(day(60))},
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddLetter(a, pid, PmLetterInput{Direction: "in", LetterDate: day(-1), Party: "المهندس المقيم", Subject: "طلب عينات", NeedsReply: true, ReplyDue: str(day(5))}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddPermit(a, pid, PmPermitInput{Kind: "excavation", Authority: "البلدية", Title: "حفر الأساسات", NeededBy: str(day(14))}); err != nil {
		t.Fatal(err)
	}

	la, err := s.Lookahead(pid)
	if err != nil {
		t.Fatal(err)
	}
	var codes []string
	by := map[string]PmLookTask{}
	for _, x := range la.Tasks {
		codes = append(codes, x.Code)
		by[x.Code] = x
	}
	if len(codes) != 4 || codes[0] != "LATE" || codes[1] != "NOSTART" {
		t.Fatalf("المهام %v", codes)
	}
	if x := by["LATE"]; x.LateDays != 3 || x.Weeks != [3]bool{true, true, true} {
		t.Fatalf("المتأخرة %+v", x)
	}
	if x := by["NOSTART"]; x.StartLate != 4 || x.LateDays != 0 || x.Weeks != [3]bool{true, true, false} {
		t.Fatalf("ما بدت %+v", x)
	}
	if x := by["W2"]; x.Weeks != [3]bool{false, true, false} || x.StartLate != 0 {
		t.Fatalf("الأسبوع الثاني %+v", x)
	}
	if x := by["BLOCK"]; !x.Blocked || x.Weeks != [3]bool{false, false, true} || x.PredCode == nil || *x.PredCode != "LATE" {
		t.Fatalf("المنتظرة %+v", x)
	}
	kinds := map[string]int{}
	for _, d := range la.Due {
		kinds[d.Kind]++
	}
	if kinds["action"] != 1 || kinds["letter"] != 1 || kinds["permit"] != 1 || len(la.Due) != 3 || la.Due[0].LateDays != 2 {
		t.Fatalf("المواعيد %+v", la.Due)
	}
	all, err := s.Lookahead("")
	if err != nil || len(all.Tasks) < 4 || len(all.Due) < 3 {
		t.Fatalf("كل المشاريع %d %d %v", len(all.Tasks), len(all.Due), err)
	}
}
