package service

import (
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
)

// TestPmImportLive الاستيراد: المعاينة ترجع كل أخطاء السطور وما تكتب شي، والأرقام المكررة (بالملف
// وبالمشروع)، والمرحلة السابقة من الملف أو المشروع بلا حلقات، وربط البند بمرحلته، والحفظ كله مرة وحدة.
func TestPmImportLive(t *testing.T) {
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
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'مدخل بيانات', $2, 'ADMIN', 'ACTIVE')`, a, "im_"+a[:6])
	s := NewPmService(db)
	day := func(n int) string { return s.Today().AddDate(0, 0, n).Format("2006-01-02") }
	str := func(v string) *string { return &v }
	pid, err := s.CreateProject(a, PmProjectInput{Name: "مشروع مستورد " + a[:4], Kind: "solar", Status: "active", ClientName: "زبون", StartDate: str(day(-30)), EndDate: str(day(120))})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		for _, q := range []string{`DELETE FROM "PmBoqItem" WHERE "projectId"=$1`, `UPDATE "PmTask" SET "predecessorId"=NULL WHERE "projectId"=$1`,
			`DELETE FROM "PmTask" WHERE "projectId"=$1`, `DELETE FROM "PmEvent" WHERE "projectId"=$1`, `DELETE FROM "PmProject" WHERE id=$1`} {
			db.Exec(q, pid) //nolint:errcheck
		}
		db.Exec(`DELETE FROM "Employee" WHERE id=$1`, a) //nolint:errcheck
	}()
	if _, err := s.AddTask(a, pid, PmTaskInput{Code: "1", Name: "الأعمال التحضيرية", Weight: 5, PlannedStart: day(-30), PlannedEnd: day(-20)}); err != nil {
		t.Fatal(err)
	}
	T := func(code, name, ps, pe, pred string) PmImportTask {
		return PmImportTask{PmTaskInput: PmTaskInput{Code: code, Name: name, Weight: 10, PlannedStart: ps, PlannedEnd: pe}, PredecessorCode: pred}
	}
	B := func(code, desc, task string) PmImportBoq {
		return PmImportBoq{PmBoqInput: PmBoqInput{Code: code, Section: "أعمال مدنية", Description: desc, Unit: "م³", Qty: 10, UnitPrice: 150000}, TaskCode: task}
	}
	count := func(table string) int {
		var n int
		db.Get(&n, `SELECT count(*) FROM "`+table+`" WHERE "projectId"=$1`, pid) //nolint:errcheck
		return n
	}

	// ١) ملف بيه أخطاء: كلها ترجع بسطورها، وما ينكتب شي.
	badIn := PmImportInput{
		Tasks: []PmImportTask{
			T("2", "الحفريات", day(-20), day(-5), "1"),
			T("2", "مكرر", day(-20), day(-5), ""),
			T("1", "موجود", day(-20), day(-5), ""),
			T("3", "أسس", day(-4), day(-10), ""), // النهاية قبل البداية
			T("4", "حلقة أ", day(0), day(5), "5"),
			T("5", "حلقة ب", day(0), day(5), "4"),
			T("6", "سابقة مفقودة", day(0), day(5), "99"),
		},
		Boq: []PmImportBoq{B("A1", "حفر", "2"), B("A1", "مكرر", ""), B("A2", "صب", "77"), {PmBoqInput: PmBoqInput{Code: "A3", Description: "بلا كمية", Unit: "م"}}},
	}
	res, err := s.ImportProject(a, pid, badIn)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"tasks2": "مكرر بالملف", "tasks3": "موجود بالمشروع", "tasks4": "بعد بدايتها", "tasks7": "مو موجودة", "boq2": "مكرر بالملف", "boq3": "مو موجودة", "boq4": "الكمية"}
	got := map[string]string{}
	for _, e := range res.Errors {
		got[e.Sheet+string(rune('0'+e.Row))] += e.Error + " | "
	}
	for k, w := range want {
		if !strings.Contains(got[k], w) {
			t.Fatalf("السطر %s لازم خطأ «%s»، طلع %q (كل الأخطاء %+v)", k, w, got[k], res.Errors)
		}
	}
	if !strings.Contains(got["tasks5"]+got["tasks6"], "ترجع على نفسها") {
		t.Fatalf("الحلقة: %+v", res.Errors)
	}
	if res.Saved || count("PmTask") != 1 || count("PmBoqItem") != 0 {
		t.Fatal("ملف بيه خطأ ما يكتب شي")
	}

	// ٢) ملف سليم: المعاينة ما تكتب، والحفظ يكتب الكل ويربط السوابق والبنود.
	ok := PmImportInput{
		Tasks: []PmImportTask{T("2", "الحفريات", day(-20), day(-5), "1"), T("3", "الأسس", day(-4), day(10), "2"), T("4", "الهيكل", day(11), day(60), "3")},
		Boq:   []PmImportBoq{B("A1", "حفر وتسوية", "2"), B("A2", "خرسانة الأسس", "3"), B("A3", "إدارة الموقع", "")},
	}
	ok.Tasks[0].Progress, ok.Tasks[0].ActualStart, ok.Tasks[0].ActualEnd = 100, str(day(-20)), str(day(-6))
	ok.DryRun = true
	if res, err = s.ImportProject(a, pid, ok); err != nil || len(res.Errors) > 0 || res.Saved || count("PmTask") != 1 {
		t.Fatalf("المعاينة: %+v %v", res, err)
	}
	ok.DryRun = false
	if res, err = s.ImportProject(a, pid, ok); err != nil || !res.Saved || res.Tasks != 3 || res.Boq != 3 {
		t.Fatalf("الحفظ: %+v %v", res, err)
	}
	var links struct {
		Pred int `db:"pred"`
		Boq  int `db:"boq"`
	}
	db.Get(&links, `SELECT (SELECT count(*) FROM "PmTask" t JOIN "PmTask" p ON p.id=t."predecessorId" WHERE t."projectId"=$1 AND ((t.code='2' AND p.code='1') OR (t.code='3' AND p.code='2') OR (t.code='4' AND p.code='3'))) AS pred,
		(SELECT count(*) FROM "PmBoqItem" b JOIN "PmTask" t ON t.id=b."taskId" WHERE b."projectId"=$1) AS boq`, pid) //nolint:errcheck
	if links.Pred != 3 || links.Boq != 2 || count("PmTask") != 4 || count("PmBoqItem") != 3 {
		t.Fatalf("الربط: %+v", links)
	}
	var ev int
	db.Get(&ev, `SELECT count(*) FROM "PmEvent" WHERE "projectId"=$1 AND action='project.import'`, pid) //nolint:errcheck
	if ev != 1 {
		t.Fatalf("حدث واحد بالسجل: %d", ev)
	}
	// ٣) نفس الملف مرة ثانية: كلشي موجود.
	if res, _ = s.ImportProject(a, pid, ok); res == nil || len(res.Errors) != 6 || res.Saved {
		t.Fatalf("إعادة الاستيراد لازم ترفض كل السطور: %+v", res)
	}
	if _, err := s.ImportProject(a, pid, PmImportInput{}); err == nil {
		t.Fatal("ملف فارغ")
	}
}
