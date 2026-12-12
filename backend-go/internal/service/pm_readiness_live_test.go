package service

import (
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
)

// TestPmReadinessLive جاهزية التسليم: كل قسم ينحسب من سجله، والمانع يطابق شرط التسليم الموجود،
// والمشروع ينطلع من لوحة الجاهزية بعد ما ينسلّم.
func TestPmReadinessLive(t *testing.T) {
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
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'مدير تسليم', $2, 'ADMIN', 'ACTIVE')`, a, "rd_"+a[:6])
	s := NewPmService(db)
	today := s.Today()
	day := func(n int) string { return today.AddDate(0, 0, n).Format("2006-01-02") }
	str := func(v string) *string { return &v }
	f := func(v float64) *float64 { return &v }
	pid, err := s.CreateProject(a, PmProjectInput{Name: "مشروع جاهزية", Kind: "solar", Status: "active", ClientName: "زبون", StartDate: str(day(-60)), EndDate: str(day(10))})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		for _, q := range []string{`DELETE FROM "PmTest" WHERE "projectId"=$1`, `DELETE FROM "PmSiteItem" WHERE "projectId"=$1`, `DELETE FROM "PmTask" WHERE "projectId"=$1`,
			`DELETE FROM "PmHandoverDoc" WHERE "projectId"=$1`, `DELETE FROM "PmSafetyEvent" WHERE "projectId"=$1`, `DELETE FROM "PmEvent" WHERE "projectId"=$1`, `DELETE FROM "PmProject" WHERE id=$1`} {
			db.Exec(q, pid) //nolint:errcheck
		}
		db.Exec(`DELETE FROM "Employee" WHERE id=$1`, a) //nolint:errcheck
	}()
	get := func() map[string]PmReadyCheck {
		t.Helper()
		r, err := s.Readiness(pid)
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]PmReadyCheck{}
		for _, c := range r.Checks {
			m[c.Key] = c
		}
		return m
	}
	m := get()
	// مشروع شمسي فاضي: ماكو قياسات وملف التسليم فارغ، وماكو موانع
	if m["tests_none"].OK || m["docs_none"].OK || !m["punch"].OK || !m["tasks"].OK {
		t.Fatalf("المشروع الفاضي: %+v", m)
	}
	if _, ok := m["as_built"]; ok {
		t.Fatal("بلا مخططات ما لازم يطلع بند «كما نُفّذ»")
	}

	db.MustExec(`INSERT INTO "PmTask" ("projectId", code, name, "plannedStart", "plannedEnd", progress, "actualStart", "actualEnd") VALUES
		($1,'1','التركيب',$2,$3,60,$2,NULL), ($1,'2','التصميم',$2,$3,100,$2,$4)`, pid, day(-50), day(5), day(-40))
	db.MustExec(`INSERT INTO "PmSiteItem" ("projectId", kind, seq, title, severity, "raisedById") VALUES
		($1,'punch',1,'كيبل مكشوف بالسطح','critical',$2), ($1,'ncr',2,'تثبيت هيكل غير مطابق','high',$2), ($1,'punch',3,'غطاء علبة ناقص','low',$2)`, pid, a)
	if _, err := s.AddTests(a, pid, PmTestInput{Kind: "insulation", Unit: str("MΩ"), MinValue: f(1), TestedOn: day(-1), TestedBy: "فني القياس",
		Rows: []PmTestRow{{Subject: "سلسلة 1", Measured: f(0.2)}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddSafetyEvent(a, pid, PmSafetyEventInput{Kind: "near_miss", OccurredOn: day(0), Description: "سقطت عدة قرب عامل بلا إصابة"}); err != nil {
		t.Fatal(err)
	}
	m = get()
	want := map[string]int{"tasks": 1, "punch": 1, "ncr": 1, "site": 1, "tests": 1, "safety": 1}
	for k, n := range want {
		if m[k].Count != n || m[k].OK {
			t.Fatalf("%s: %+v", k, m[k])
		}
	}
	if _, ok := m["tests_none"]; ok {
		t.Fatal("بعد تسجيل قياس ما لازم يطلع «لا قياسات»")
	}
	r, _ := s.Readiness(pid)
	if r.Blocking != 2 || r.Ready >= r.Total {
		t.Fatalf("الملخص: %+v", r)
	}
	// المانع بالقائمة = شرط التسليم الفعلي
	if err := s.HandoverProject(a, pid, PmHandoverInput{Date: day(0), DlpMonths: 12}); err == nil {
		t.Fatal("التسليم لازم ينرفض والنقص الحرج مفتوح")
	}
	b, err := s.ReadinessBoard()
	if err != nil {
		t.Fatal(err)
	}
	var row *PmReadyRow
	for i := range b.Projects {
		if b.Projects[i].ProjectID == pid {
			row = &b.Projects[i]
		}
	}
	if row == nil || row.Blocking != 2 || row.DaysLeft == nil || *row.DaysLeft != 10 || len(row.Open) == 0 {
		t.Fatalf("لوحة الجاهزية: %+v", row)
	}
	// إغلاق الموانع ثم التسليم: المشروع يطلع من اللوحة
	db.MustExec(`UPDATE "PmSiteItem" SET status='cancelled', "closedAt"=now(), "closedById"=$2 WHERE "projectId"=$1 AND severity IN ('critical','high')`, pid, a)
	if r, _ := s.Readiness(pid); r.Blocking != 0 {
		t.Fatalf("بعد الإغلاق: %+v", r)
	}
	if err := s.HandoverProject(a, pid, PmHandoverInput{Date: day(0), DlpMonths: 12}); err != nil {
		t.Fatal(err)
	}
	b, _ = s.ReadinessBoard()
	for _, p := range b.Projects {
		if p.ProjectID == pid {
			t.Fatal("المشروع المتسلّم ما يطلع بلوحة الجاهزية")
		}
	}
	if _, err := s.Readiness(uuid.NewString()); err != ErrPmNotFound {
		t.Fatalf("مشروع مو موجود: %v", err)
	}
}
