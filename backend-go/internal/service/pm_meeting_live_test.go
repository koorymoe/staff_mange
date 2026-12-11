package service

import (
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
)

// TestPmMeetingLive محاضر الاجتماعات: التحقق، والترقيم، والقرارات المفتوحة والمتأخرة، والتسكير
// (إسقاط بسبب)، وإلغاء المحضر يطلع قراراته من المتابعة، والإنذار، وحماية القاعدة.
func TestPmMeetingLive(t *testing.T) {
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
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'مدير اجتماعات', $2, 'ADMIN', 'ACTIVE')`, a, "mt_"+a[:6])
	s := NewPmService(db)
	day := func(n int) string { return s.Today().AddDate(0, 0, n).Format("2006-01-02") }
	str := func(v string) *string { return &v }
	pid, err := s.CreateProject(a, PmProjectInput{Name: "مشروع محاضر تجربة", Kind: "construction", Status: "tender", ClientName: "زبون"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		db.Exec(`DELETE FROM "PmMeetingAction" WHERE "meetingId" IN (SELECT id FROM "PmMeeting" WHERE "projectId"=$1)`, pid) //nolint:errcheck
		db.Exec(`DELETE FROM "PmMeeting" WHERE "projectId"=$1`, pid)                                                         //nolint:errcheck
		db.Exec(`DELETE FROM "PmEvent" WHERE "projectId"=$1`, pid)                                                           //nolint:errcheck
		db.Exec(`DELETE FROM "PmProject" WHERE id=$1`, pid)                                                                  //nolint:errcheck
		db.Exec(`DELETE FROM "Employee" WHERE id=$1`, a)                                                                     //nolint:errcheck
	}()
	for _, bad := range []PmMeetingInput{
		{Kind: "party", MeetingDate: day(0), Title: "اجتماع"},
		{Kind: "progress", MeetingDate: day(1), Title: "اجتماع"},
		{Kind: "progress", MeetingDate: day(0), Title: "اج"},
		{Kind: "progress", MeetingDate: day(0), Title: "اجتماع", Actions: []PmMeetingActionInput{{Text: "قرار", Owner: "ع"}}},
		{Kind: "progress", MeetingDate: day(0), Title: "اجتماع", Actions: []PmMeetingActionInput{{Text: "قرار", Owner: "المقاول", DueDate: str(day(-1))}}},
	} {
		if _, err := s.AddMeeting(a, pid, bad); err == nil {
			t.Fatalf("محضر غلط مر %+v", bad)
		}
	}
	m1, err := s.AddMeeting(a, pid, PmMeetingInput{Kind: "progress", MeetingDate: day(-10), Title: "اجتماع التقدم الأسبوعي الأول", Attendees: str("المهندس المقيم، مدير المشروع"),
		Actions: []PmMeetingActionInput{
			{Text: "تقديم جدول زمني محدث", Owner: "مدير المشروع", DueDate: str(day(-3))},
			{Text: "تقديم عينات البلاط للاعتماد", Owner: "مقاول الإكساء", DueDate: str(day(5))},
			{Text: "مراجعة مخطط الإنارة", Owner: "المكتب الاستشاري"},
		}})
	if err != nil {
		t.Fatal(err)
	}
	m2, err := s.AddMeeting(a, pid, PmMeetingInput{Kind: "safety", MeetingDate: day(0), Title: "اجتماع السلامة", Actions: []PmMeetingActionInput{{Text: "تركيب حواجز الطابق الثالث", Owner: "مشرف السلامة", DueDate: str(day(1))}}})
	if err != nil {
		t.Fatal(err)
	}
	l, err := s.Meetings(pid)
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Meetings) != 2 || l.Meetings[0].Code != "MTG-002" || l.Meetings[1].Code != "MTG-001" || len(l.Open) != 4 || l.Overdue != 1 {
		t.Fatalf("القائمة غلط: %d %+v overdue=%d", len(l.Meetings), l.Open, l.Overdue)
	}
	if l.Open[0].LateDays != 3 || l.Open[3].DueDate != nil {
		t.Fatalf("ترتيب المتابعة غلط: %+v", l.Open)
	}
	if al, err := meetingAlerts(db, pid, s.Today()); err != nil || len(al) != 1 {
		t.Fatalf("الإنذار %+v %v", al, err)
	}
	late := l.Open[0].ID
	if err := s.CloseMeetingAction(a, late, "dropped", nil); err == nil {
		t.Fatal("إسقاط بلا سبب مر")
	}
	if err := s.CloseMeetingAction(a, late, "done", str("قُدّم بكتاب OUT-004")); err != nil {
		t.Fatal(err)
	}
	if err := s.CloseMeetingAction(a, late, "done", nil); err == nil {
		t.Fatal("تسكير مرتين مر")
	}
	if al, _ := meetingAlerts(db, pid, s.Today()); len(al) != 0 {
		t.Fatalf("إنذار بعد الإنجاز %+v", al)
	}
	if _, err := s.AddMeetingAction(a, m1, PmMeetingActionInput{Text: "قرار نُسي", Owner: "مدير المشروع", DueDate: str(day(-11))}); err == nil {
		t.Fatal("موعد قبل الاجتماع مر")
	}
	if _, err := s.AddMeetingAction(a, m1, PmMeetingActionInput{Text: "قرار نُسي بالتسجيل", Owner: "مدير المشروع"}); err != nil {
		t.Fatal(err)
	}
	if err := s.VoidMeeting(a, m2, ""); err == nil {
		t.Fatal("إلغاء بلا سبب مر")
	}
	if err := s.VoidMeeting(a, m2, "انسجل على المشروع الغلط"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddMeetingAction(a, m2, PmMeetingActionInput{Text: "قرار على ملغي", Owner: "أحد"}); err == nil {
		t.Fatal("قرار على محضر ملغي مر")
	}
	if l, _ = s.Meetings(pid); len(l.Open) != 3 {
		t.Fatalf("المتابعة بعد الإلغاء %d", len(l.Open))
	}
	var drop string
	db.Get(&drop, `SELECT id FROM "PmMeetingAction" WHERE "meetingId"=$1 AND status='open' ORDER BY seq LIMIT 1`, m1) //nolint:errcheck
	for _, q := range []string{
		`UPDATE "PmMeetingAction" SET status='dropped', "closedAt"=now(), "closedById"=$2 WHERE id=$1`,
		`UPDATE "PmMeetingAction" SET status='done' WHERE id=$1`,
	} {
		if _, err := db.Exec(q, drop, a); err == nil {
			t.Fatalf("القاعدة قبلت: %s", q)
		}
	}
	if _, err := db.Exec(`UPDATE "PmMeeting" SET "voidReason"=NULL WHERE id=$1`, m2); err == nil {
		t.Fatal("القاعدة قبلت إلغاء بلا سبب")
	}
}
