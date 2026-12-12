package service

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
)

// TestPmWeeklyLive التقرير الأسبوعي: الأسبوع يبدي السبت، والمسودة من البيانات (تقدم المراحل من آخر
// تقرير، والمراحل اللي خلصت، والأسبوع الجاي، والفرق، والسلامة)، والإصدار يحفظ الصورة، وتقرير واحد
// للأسبوع، والإلغاء بسبب يفتح الأسبوع، وإنذار الأسبوع الفائت.
func TestPmWeeklyLive(t *testing.T) {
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
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'مدير مشروع', $2, 'ADMIN', 'ACTIVE')`, a, "wr_"+a[:6])
	s := NewPmService(db)
	sat := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC) // سبت
	s.now = func() time.Time { return sat }
	today := s.Today()
	day := func(n int) string { return today.AddDate(0, 0, n).Format("2006-01-02") }
	str := func(v string) *string { return &v }
	pid, err := s.CreateProject(a, PmProjectInput{Name: "موقع تقرير " + a[:4], Kind: "solar", Status: "active", ClientName: "زبون", StartDate: str(day(-30)), EndDate: str(day(60))})
	if err != nil {
		t.Fatal(err)
	}
	var crew string
	defer func() {
		for _, q := range []string{`DELETE FROM "PmWeeklyReport" WHERE "projectId"=$1`, `DELETE FROM "PmCrewAssignment" WHERE "projectId"=$1`,
			`DELETE FROM "PmSafetyTalk" WHERE "projectId"=$1`, `DELETE FROM "PmTask" WHERE "projectId"=$1`, `DELETE FROM "PmEvent" WHERE "projectId"=$1`, `DELETE FROM "PmProject" WHERE id=$1`} {
			db.Exec(q, pid) //nolint:errcheck
		}
		db.Exec(`DELETE FROM "PmCrew" WHERE id=$1`, crew) //nolint:errcheck
		db.Exec(`DELETE FROM "Employee" WHERE id=$1`, a)  //nolint:errcheck
	}()
	user := func(err error, want string) {
		t.Helper()
		if _, ok := err.(PmUserErr); !ok || !strings.Contains(err.Error(), want) {
			t.Fatalf("أردنا خطأ «%s»، طلع: %v", want, err)
		}
	}
	t1in := PmTaskInput{Code: "T1", Name: "تركيب الهياكل", Weight: 50, PlannedStart: day(-20), PlannedEnd: day(-2), ActualStart: str(day(-20)), Progress: 60}
	t1, err := s.AddTask(a, pid, t1in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTask(a, pid, PmTaskInput{Code: "T2", Name: "تمديد الكابلات", Weight: 30, PlannedStart: day(-5), PlannedEnd: day(3)}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTask(a, pid, PmTaskInput{Code: "T3", Name: "التشغيل والفحص", Weight: 20, PlannedStart: day(8), PlannedEnd: day(20)}); err != nil {
		t.Fatal(err)
	}

	// ١) التحقق
	note := "أسبوع جيد، تقدّم التركيب حسب الخطة."
	user(func() error { _, e := s.IssueWeekly(a, pid, PmWeeklyInput{Summary: "قصير"}); return e }(), "ملخص الأسبوع")
	user(func() error {
		_, e := s.IssueWeekly(a, pid, PmWeeklyInput{WeekStart: day(-6), Summary: note})
		return e
	}(), "يوم السبت")
	user(func() error { _, e := s.IssueWeekly(a, pid, PmWeeklyInput{WeekStart: day(7), Summary: note}); return e }(), "ما بدا")
	user(func() error {
		_, e := s.IssueWeekly(a, pid, PmWeeklyInput{WeekStart: day(-14), Summary: note})
		return e
	}(), "الحالي أو الماضي")
	if old, err := s.Weekly(pid, day(-14)); err != nil || old.CanIssue || old.Draft == nil {
		t.Fatalf("أسبوع أقدم ينعرض بلا إصدار: %+v %v", old, err)
	}
	if _, err := s.Weekly(pid, day(9)); err == nil {
		t.Fatal("أسبوع جاي لازم ينرفض")
	}

	// ٢) تقرير الأسبوع الفائت بتقدم 60٪ للمرحلة الأولى
	w0, err := s.IssueWeekly(a, pid, PmWeeklyInput{WeekStart: day(-7), Summary: note, SentTo: str("مهندس الزبون")})
	if err != nil {
		t.Fatal(err)
	}
	user(func() error {
		_, e := s.IssueWeekly(a, pid, PmWeeklyInput{WeekStart: day(-7), Summary: note})
		return e
	}(), "صادر")

	// ٣) هذا الأسبوع: المرحلة الأولى خلصت اليوم، فرقة محجوزة ثلاث أيام، وحديث سلامة.
	t1in.Progress, t1in.ActualEnd = 100, str(day(0))
	if err := s.UpdateTask(a, t1, t1in); err != nil {
		t.Fatal(err)
	}
	crew, err = s.AddCrew(a, PmCrewInput{Name: "فرقة تقرير " + a[:4], Kind: "internal", Size: 4})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AssignCrew(a, pid, PmCrewAssignInput{CrewID: crew, From: day(0), To: day(2)}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddSafetyTalk(a, pid, PmSafetyTalkInput{HeldOn: day(0), Topic: "العمل على المرتفعات", Attendees: 9, Leader: "مشرف السلامة"}); err != nil {
		t.Fatal(err)
	}
	wk, err := s.Weekly(pid, day(3)) // أي يوم بالأسبوع
	if err != nil {
		t.Fatal(err)
	}
	d := wk.Draft
	if d == nil || wk.Report != nil || !wk.CanIssue || d.WeekStart != day(0) || d.WeekEnd != day(6) {
		t.Fatalf("مسودة هذا الأسبوع غلط: %+v", wk)
	}
	if d.PrevCode == nil || *d.PrevCode != "WR-001" || len(wk.Reports) != 1 {
		t.Fatalf("التقرير السابق لازم يطلع: %+v", d.PrevCode)
	}
	var t1row *PmWeeklyTask
	for i := range d.Tasks {
		if d.Tasks[i].Code == "T1" {
			t1row = &d.Tasks[i]
		}
	}
	if t1row == nil || t1row.Progress != 100 || t1row.PrevProgress == nil || *t1row.PrevProgress != 60 {
		t.Fatalf("تقدم المرحلة من آخر تقرير غلط: %+v", t1row)
	}
	if len(d.Done) != 1 || d.Done[0].Code != "T1" {
		t.Fatalf("المراحل المنجزة بالأسبوع: %+v", d.Done)
	}
	if len(d.Next) != 1 || d.Next[0].Code != "T3" {
		t.Fatalf("مراحل الأسبوع الجاي: %+v", d.Next)
	}
	if d.ActualPct != 50 || d.PrevPct == nil || *d.PrevPct != 30 {
		t.Fatalf("نسبة الإنجاز مئوية: %v (السابق %v)", d.ActualPct, d.PrevPct)
	}
	if d.CrewDays != 12 || d.Safety.Talks != 1 || d.Safety.Attendance != 9 {
		t.Fatalf("الفرق أو السلامة: crew=%d %+v", d.CrewDays, d.Safety)
	}

	// ٤) الإصدار يحفظ الصورة، والتعديل بعده ما يغيّرها.
	w1, err := s.IssueWeekly(a, pid, PmWeeklyInput{Summary: note, Issues: str("تأخر توريد الكابلات يومين")})
	if err != nil {
		t.Fatal(err)
	}
	t1in.Progress, t1in.ActualEnd = 90, nil
	if err := s.UpdateTask(a, t1, t1in); err != nil {
		t.Fatal(err)
	}
	rep, err := s.WeeklyReport(w1)
	if err != nil || rep.Code != "WR-002" || rep.Data == nil || len(rep.Data.Done) != 1 || rep.WeekStart != day(0) {
		t.Fatalf("التقرير الصادر لازم يبقى كما انحفظ: %+v %v", rep, err)
	}
	wk, err = s.Weekly(pid, "")
	if err != nil || wk.Draft != nil || wk.Report == nil || wk.Report.ID != w1 {
		t.Fatalf("الأسبوع الصادر يرجع التقرير مو مسودة: %+v %v", wk, err)
	}

	// ٥) الإنذار: بعد أسبوع بلا تقرير.
	alert := func() bool {
		det, err := s.Get(pid)
		if err != nil {
			t.Fatal(err)
		}
		for _, al := range det.Metrics.Alerts {
			if strings.Contains(al.Text, "التقرير الأسبوعي") {
				return true
			}
		}
		return false
	}
	if alert() {
		t.Fatal("ماكو إنذار والتقارير محدّثة")
	}
	s.now = func() time.Time { return sat.AddDate(0, 0, 14) }
	if !alert() {
		t.Fatal("لازم إنذار: الأسبوع الفائت بلا تقرير")
	}
	s.now = func() time.Time { return sat }

	// ٦) الإلغاء بسبب يفتح الأسبوع.
	user(s.VoidWeekly(a, w0, "x"), "سبب")
	if err := s.VoidWeekly(a, w0, "أرقام الفرق ناقصة"); err != nil {
		t.Fatal(err)
	}
	user(s.VoidWeekly(a, w0, "مرة ثانية"), "ملغى")
	w0b, err := s.IssueWeekly(a, pid, PmWeeklyInput{WeekStart: day(-7), Summary: note})
	if err != nil {
		t.Fatal(err)
	}
	r3, _ := s.WeeklyReport(w0b)
	if r3 == nil || r3.Code != "WR-003" {
		t.Fatalf("إعادة الإصدار برقم جديد: %+v", r3)
	}
	var evs int
	db.Get(&evs, `SELECT count(*) FROM "PmEvent" WHERE "projectId"=$1 AND action LIKE 'weekly.%'`, pid) //nolint:errcheck
	if evs != 4 {
		t.Fatalf("أحداث التقرير بسجل المشروع: %d", evs)
	}
}
