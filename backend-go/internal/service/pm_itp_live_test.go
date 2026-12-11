package service

import (
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
)

// TestPmItpLive قوائم فحص الجودة: التحقق، والنسخة وقت الربط (تعديل القالب ما يغيّر فحصاً سابقاً)،
// ونقطة التوقف ما تقبل «لا ينطبق»، وما يتسكر «مقبول» وبند بلا نتيجة أو غير مطابق، والرفض يفتح
// عدم مطابقة بالبنود، ومكتبة البداية ما تتكرر، ولوحة الجودة، وحماية القاعدة.
func TestPmItpLive(t *testing.T) {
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
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'مهندس جودة', $2, 'ADMIN', 'ACTIVE'), ($3, 'مشرف موقع', $4, 'ADMIN', 'ACTIVE')`, a, "qc_"+a[:6], b, "qs_"+b[:6])
	s := NewPmService(db)
	st, en := s.Today().AddDate(0, -1, 0).Format("2006-01-02"), s.Today().AddDate(0, 6, 0).Format("2006-01-02")
	pid, err := s.CreateProject(a, PmProjectInput{Name: "مشروع جودة", Kind: "construction", Status: "active", ClientName: "زبون", StartDate: &st, EndDate: &en})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		db.Exec(`DELETE FROM "PmInspectionCheck" WHERE "siteItemId" IN (SELECT id FROM "PmSiteItem" WHERE "projectId"=$1)`, pid)            //nolint:errcheck
		db.Exec(`DELETE FROM "PmSiteItem" WHERE "projectId"=$1 AND "parentId" IS NOT NULL`, pid)                                            //nolint:errcheck
		db.Exec(`DELETE FROM "PmSiteItem" WHERE "projectId"=$1`, pid)                                                                       //nolint:errcheck
		db.Exec(`DELETE FROM "PmEvent" WHERE "projectId"=$1`, pid)                                                                          //nolint:errcheck
		db.Exec(`DELETE FROM "PmProject" WHERE id=$1`, pid)                                                                                 //nolint:errcheck
		db.Exec(`DELETE FROM "PmChecklistItem" WHERE "checklistId" IN (SELECT id FROM "PmChecklist" WHERE "createdById" IN ($1,$2))`, a, b) //nolint:errcheck
		db.Exec(`DELETE FROM "PmChecklist" WHERE "createdById" IN ($1,$2)`, a, b)                                                           //nolint:errcheck
		db.Exec(`DELETE FROM "Employee" WHERE id IN ($1,$2)`, a, b)                                                                         //nolint:errcheck
	}()
	title := "صب سقف تجريبي " + a[:6]
	good := []PmChecklistItemInput{{Text: "أبعاد القالب", HoldPoint: true}, {Text: "حديد التسليح"}, {Text: "الغطاء الخرساني"}}
	for _, bad := range []PmChecklistNew{
		{PmChecklistInput: PmChecklistInput{Trade: "magic", Title: title}, Items: good},
		{PmChecklistInput: PmChecklistInput{Trade: "civil", Title: "صب"}, Items: good},
		{PmChecklistInput: PmChecklistInput{Trade: "civil", Title: title}},
		{PmChecklistInput: PmChecklistInput{Trade: "civil", Title: title}, Items: []PmChecklistItemInput{{Text: "قص"}}},
	} {
		if _, err := s.AddChecklist(a, bad); err == nil {
			t.Fatalf("قائمة غلط مرت %+v", bad)
		}
	}
	cl, err := s.AddChecklist(a, PmChecklistNew{PmChecklistInput: PmChecklistInput{Trade: "civil", Title: title}, Items: good})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddChecklist(a, PmChecklistNew{PmChecklistInput: PmChecklistInput{Trade: "civil", Title: title}, Items: good}); err == nil {
		t.Fatal("عنوان مكرر بنفس الاختصاص مر")
	}

	// مكتبة البداية: المرة الثانية ما تضيف شي
	n1, err := s.ImportStarterChecklists(a)
	if err != nil {
		t.Fatal(err)
	}
	if n2, err := s.ImportStarterChecklists(a); err != nil || n2 != 0 {
		t.Fatalf("الاستيراد الثاني أضاف %d (%v)", n2, err)
	}
	if n1 > len(pmStarterChecklists) {
		t.Fatalf("الاستيراد أضاف %d أكثر من المكتبة", n1)
	}

	// قائمة على غير طلب فحص مرفوضة
	if _, err := s.AddSiteItem(a, pid, PmSiteInput{Kind: "punch", Title: "نقص لبخ", ChecklistID: &cl}); err == nil {
		t.Fatal("قائمة فحص على نقص مرت")
	}
	i1, err := s.AddSiteItem(a, pid, PmSiteInput{Kind: "inspection", Title: "فحص سقف الطابق الأول", ChecklistID: &cl})
	if err != nil {
		t.Fatal(err)
	}
	checks, err := s.InspectionChecks(i1)
	if err != nil || len(checks) != 3 {
		t.Fatalf("بنود الفحص %d (%v)", len(checks), err)
	}
	if err := s.ApplyChecklist(a, i1, cl); err == nil {
		t.Fatal("نفس القائمة انربطت مرتين")
	}

	// تعديل القالب ما يغيّر الفحص المنسوخ
	var items []struct {
		ID  string `db:"id"`
		Seq int    `db:"seq"`
	}
	if err := db.Select(&items, `SELECT id, seq FROM "PmChecklistItem" WHERE "checklistId"=$1 ORDER BY seq`, cl); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateChecklistItem(a, items[1].ID, PmChecklistItemInput{Text: "حديد التسليح والتراكب"}); err != nil {
		t.Fatal(err)
	}
	if checks, _ = s.InspectionChecks(i1); checks[1].Text != "حديد التسليح" {
		t.Fatalf("الفحص المنسوخ تغيّر: %q", checks[1].Text)
	}
	if _, err := s.AddChecklistItem(a, cl, PmChecklistItemInput{Text: "خطة المعالجة"}); err != nil {
		t.Fatal(err)
	}
	if err := s.RetireChecklistItem(a, items[2].ID, ""); err == nil {
		t.Fatal("إيقاف بند بلا سبب مر")
	}
	if err := s.RetireChecklistItem(a, items[2].ID, "مكرر ببند ثاني"); err != nil {
		t.Fatal(err)
	}

	str := func(v string) *string { return &v }
	ids := func(c []PmInspectionCheck) []string {
		o := []string{}
		for _, x := range c {
			o = append(o, x.ID)
		}
		return o
	}
	c1 := ids(checks)
	if err := s.SaveChecks(a, i1, PmCheckMarks{Checks: []PmCheckMark{{ID: c1[0], Result: str("na")}}}); err == nil {
		t.Fatal("«لا ينطبق» على نقطة توقف مر")
	}
	if err := s.SaveChecks(a, i1, PmCheckMarks{Checks: []PmCheckMark{{ID: c1[1], Result: str("fail")}}}); err == nil {
		t.Fatal("غير مطابق بلا ملاحظة مر")
	}
	if err := s.SaveChecks(a, i1, PmCheckMarks{Checks: []PmCheckMark{{ID: c1[0], Result: str("pass")}, {ID: c1[1], Result: str("pass")}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CloseSiteItem(b, false, i1, PmSiteCloseInput{Result: str("pass")}); err == nil || !strings.Contains(err.Error(), "بلا نتيجة") {
		t.Fatalf("قبول وبند بلا نتيجة: %v", err)
	}
	if err := s.SaveChecks(b, i1, PmCheckMarks{Checks: []PmCheckMark{{ID: c1[2], Result: str("fail"), Note: str("الغطاء أقل من المطلوب بالحافة")}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CloseSiteItem(b, false, i1, PmSiteCloseInput{Result: str("pass")}); err == nil || !strings.Contains(err.Error(), "غير مطابق") {
		t.Fatalf("قبول وبند غير مطابق: %v", err)
	}
	ncr, err := s.CloseSiteItem(b, false, i1, PmSiteCloseInput{Result: str("fail")})
	if err != nil || ncr == "" {
		t.Fatalf("الرفض بلا ملاحظة (البنود سببه) فشل: %q %v", ncr, err)
	}
	var desc string
	db.Get(&desc, `SELECT description FROM "PmSiteItem" WHERE id=$1`, ncr) //nolint:errcheck
	if !strings.Contains(desc, "الغطاء الخرساني") {
		t.Fatalf("وصف عدم المطابقة بلا البند: %q", desc)
	}
	if err := s.SaveChecks(a, i1, PmCheckMarks{Checks: []PmCheckMark{{ID: c1[2], Result: str("pass")}}}); err == nil {
		t.Fatal("تعديل فحص مسكّر مر")
	}

	// فحص ثاني: القالب بعد التعديل (البند الموقوف ما ينسخ، والجديد ينسخ)
	i2, err := s.AddSiteItem(a, pid, PmSiteInput{Kind: "inspection", Title: "إعادة فحص سقف الطابق الأول"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ApplyChecklist(a, i2, cl); err != nil {
		t.Fatal(err)
	}
	ch2, _ := s.InspectionChecks(i2)
	if len(ch2) != 3 || ch2[1].Text != "حديد التسليح والتراكب" || ch2[2].Text != "خطة المعالجة" {
		t.Fatalf("نسخة الفحص الثاني غلط: %+v", ch2)
	}
	c2 := ids(ch2)
	if err := s.SaveChecks(a, i2, PmCheckMarks{Checks: []PmCheckMark{{ID: c2[0], Result: str("pass")}, {ID: c2[1], Result: str("pass")}, {ID: c2[2], Result: str("na")}}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveChecks(a, i2, PmCheckMarks{Checks: []PmCheckMark{{ID: c1[0], Result: str("pass")}}}); err == nil {
		t.Fatal("بند من طلب ثاني انحفظ")
	}
	if _, err := s.CloseSiteItem(b, false, i2, PmSiteCloseInput{Result: str("pass")}); err != nil {
		t.Fatal(err)
	}

	q, err := s.Quality(pid)
	if err != nil {
		t.Fatal(err)
	}
	if len(q.Trades) != 1 || q.Trades[0].Trade != "civil" || q.Trades[0].Passed != 1 || q.Trades[0].Failed != 1 || q.NcrOpen != 1 {
		t.Fatalf("لوحة الجودة غلط: %+v", q)
	}
	if len(q.TopFail) != 1 || q.TopFail[0].Text != "الغطاء الخرساني" || q.TopFail[0].Count != 1 {
		t.Fatalf("أكثر البنود رفضاً غلط: %+v", q.TopFail)
	}
	all, err := s.Checklists()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range all {
		if c.ID != cl {
			continue
		}
		if c.Uses != 2 || c.Passed != 1 || c.Failed != 1 || len(c.Items) != 4 || !strings.HasPrefix(c.Code, "QC-") {
			t.Fatalf("إحصاء القائمة غلط: %+v", c)
		}
		for _, it := range c.Items {
			if it.ID == items[2].ID && (it.Fails != 1 || !it.Retired) {
				t.Fatalf("إحصاء البند الموقوف غلط: %+v", it)
			}
		}
	}

	// آخر بند فعّال ما يتوقف، والقائمة الموقوفة ما تنربط
	one, err := s.AddChecklist(b, PmChecklistNew{PmChecklistInput: PmChecklistInput{Trade: "solar", Title: "بند واحد " + b[:6]}, Items: []PmChecklistItemInput{{Text: "قطبية السلاسل"}}})
	if err != nil {
		t.Fatal(err)
	}
	var only string
	db.Get(&only, `SELECT id FROM "PmChecklistItem" WHERE "checklistId"=$1`, one) //nolint:errcheck
	if err := s.RetireChecklistItem(b, only, "ما نحتاجه"); err == nil {
		t.Fatal("آخر بند فعّال توقف")
	}
	if err := s.RetireChecklist(b, one, "انتهى استعمالها"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddSiteItem(a, pid, PmSiteInput{Kind: "inspection", Title: "فحص منظومة", ChecklistID: &one}); err == nil {
		t.Fatal("قائمة موقوفة انربطت")
	}

	// القاعدة تحمي نفسها
	if _, err := db.Exec(`UPDATE "PmInspectionCheck" SET result='na', "checkedAt"=now(), "checkedById"=$2 WHERE id=$1`, c2[0], a); err == nil {
		t.Fatal("القاعدة قبلت «لا ينطبق» على نقطة توقف")
	}
	if _, err := db.Exec(`UPDATE "PmInspectionCheck" SET result='fail', note=NULL WHERE id=$1`, c2[1]); err == nil {
		t.Fatal("القاعدة قبلت غير مطابق بلا ملاحظة")
	}
	if _, err := db.Exec(`UPDATE "PmInspectionCheck" SET "checkedAt"=NULL WHERE id=$1`, c2[1]); err == nil {
		t.Fatal("القاعدة قبلت نتيجة بلا وقت فحص")
	}
}
