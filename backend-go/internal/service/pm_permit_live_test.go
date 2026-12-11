package service

import (
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
)

// TestPmPermitLive سجل الرخص: التحقق، والتقديم والقرار بالترتيب، والتجديد، والإنذارات، والملخص،
// والإلغاء، وحماية القاعدة.
func TestPmPermitLive(t *testing.T) {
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
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'مسؤول رخص', $2, 'ADMIN', 'ACTIVE')`, a, "pt_"+a[:6])
	s := NewPmService(db)
	day := func(n int) string { return s.Today().AddDate(0, 0, n).Format("2006-01-02") }
	str := func(v string) *string { return &v }
	num := func(v float64) *float64 { return &v }
	mk := func(name string) string {
		id, err := s.CreateProject(a, PmProjectInput{Name: name, Kind: "construction", Status: "tender", ClientName: "زبون"})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	p1, p2 := mk("مشروع رخص أول"), mk("مشروع رخص ثاني")
	defer func() {
		for _, p := range []string{p1, p2} {
			db.Exec(`DELETE FROM "PmPermit" WHERE "projectId"=$1 AND "renewsId" IS NOT NULL`, p) //nolint:errcheck
			db.Exec(`DELETE FROM "PmPermit" WHERE "projectId"=$1`, p)                            //nolint:errcheck
			db.Exec(`DELETE FROM "PmEvent" WHERE "projectId"=$1`, p)                             //nolint:errcheck
			db.Exec(`DELETE FROM "PmProject" WHERE id=$1`, p)                                    //nolint:errcheck
		}
		db.Exec(`DELETE FROM "Employee" WHERE id=$1`, a) //nolint:errcheck
	}()

	for _, bad := range []PmPermitInput{
		{Kind: "magic", Authority: "البلدية", Title: "إجازة بناء"},
		{Kind: "building", Authority: "ب", Title: "إجازة بناء"},
		{Kind: "building", Authority: "البلدية", Title: "إج"},
		{Kind: "building", Authority: "البلدية", Title: "إجازة بناء", Fee: num(-5)},
		{Kind: "building", Authority: "البلدية", Title: "إجازة بناء", Fee: num(10.5)},
		{Kind: "building", Authority: "البلدية", Title: "إجازة بناء", NeededBy: str("غداً")},
	} {
		if _, err := s.AddPermit(a, p1, bad); err == nil {
			t.Fatalf("رخصة غلط مرت %+v", bad)
		}
	}
	build, err := s.AddPermit(a, p1, PmPermitInput{Kind: "building", Authority: "مديرية البلدية", Title: "إجازة بناء الهيكل", NeededBy: str(day(-2)), Fee: num(250000)})
	if err != nil {
		t.Fatal(err)
	}
	power, err := s.AddPermit(a, p1, PmPermitInput{Kind: "power", Authority: "دائرة توزيع الكهرباء", Title: "ربط المحولة بالشبكة"})
	if err != nil {
		t.Fatal(err)
	}
	other, _ := s.AddPermit(a, p2, PmPermitInput{Kind: "water", Authority: "دائرة الماء", Title: "ربط ماء المشروع الثاني"})

	// القرار قبل التقديم مرفوض، والتقديم بالمستقبل مرفوض
	if err := s.DecidePermit(a, build, PmPermitDecision{Decision: "approved", DecidedOn: day(0)}); err == nil {
		t.Fatal("قرار قبل التقديم مر")
	}
	if err := s.SubmitPermit(a, build, PmPermitSubmit{SubmittedOn: day(1)}); err == nil {
		t.Fatal("تقديم بالمستقبل مر")
	}
	if err := s.SubmitPermit(a, build, PmPermitSubmit{SubmittedOn: day(-40), RefNo: str("م/1234")}); err != nil {
		t.Fatal(err)
	}
	if err := s.SubmitPermit(a, build, PmPermitSubmit{SubmittedOn: day(-40)}); err == nil {
		t.Fatal("تقديم مرتين مر")
	}
	al, err := permitAlerts(db, p1, s.Today())
	if err != nil || len(al) != 2 { // فات «مطلوبة قبل» + مقدّمة منذ 40 يوماً
		t.Fatalf("إنذارات قبل القرار %+v %v", al, err)
	}
	for _, bad := range []PmPermitDecision{
		{Decision: "maybe", DecidedOn: day(0)},
		{Decision: "approved", DecidedOn: day(1)},
		{Decision: "approved", DecidedOn: day(-41)},
		{Decision: "rejected", DecidedOn: day(0)},
		{Decision: "rejected", DecidedOn: day(0), Note: str("نواقص"), ExpiresOn: str(day(30))},
		{Decision: "approved", DecidedOn: day(-30), ExpiresOn: str(day(-30))},
	} {
		if err := s.DecidePermit(a, build, bad); err == nil {
			t.Fatalf("قرار غلط مر %+v", bad)
		}
	}
	// موافقة انتهت قبل 5 أيام
	if err := s.DecidePermit(a, build, PmPermitDecision{Decision: "approved", DecidedOn: day(-30), ExpiresOn: str(day(-5)), RefNo: str("رخصة 77")}); err != nil {
		t.Fatal(err)
	}
	// الكهرباء: قدّمت ورُفضت بسبب
	if err := s.SubmitPermit(a, power, PmPermitSubmit{SubmittedOn: day(-3)}); err != nil {
		t.Fatal(err)
	}
	if err := s.DecidePermit(a, power, PmPermitDecision{Decision: "rejected", DecidedOn: day(-1), Note: str("نقص مخطط الأحمال")}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddPermit(a, p1, PmPermitInput{Authority: "دائرة توزيع الكهرباء", Title: "تجديد رخصة مرفوضة", RenewsID: &power}); err == nil {
		t.Fatal("تجديد رخصة مرفوضة مر")
	}
	if _, err := s.AddPermit(a, p1, PmPermitInput{Authority: "دائرة الماء", Title: "تجديد من مشروع ثاني", RenewsID: &other}); err == nil {
		t.Fatal("تجديد رخصة من مشروع ثاني مر")
	}
	if _, err := s.AddPermit(a, p1, PmPermitInput{Kind: "water", Authority: "البلدية", Title: "تجديد بنوع ثاني", RenewsID: &build}); err == nil {
		t.Fatal("تجديد بنوع ثاني مر")
	}
	got, err := s.Permits(p1)
	if err != nil {
		t.Fatal(err)
	}
	sm := got.Summary
	if sm.Total != 2 || sm.Expired != 1 || sm.Rejected != 1 || sm.Pending != 0 || sm.Late != 0 || sm.Fees != 250000 {
		t.Fatalf("الملخص %+v", sm)
	}
	var b PmPermit
	for _, p := range got.Permits {
		if p.ID == build {
			b = p
		}
	}
	if b.Code != "PRM-001" || b.DaysLeft == nil || *b.DaysLeft != -5 || b.RefNo == nil || *b.RefNo != "رخصة 77" {
		t.Fatalf("الرخصة %+v", b)
	}
	al, _ = permitAlerts(db, p1, s.Today())
	if len(al) != 1 || !strings.Contains(al[0].Text, "منتهية") {
		t.Fatalf("إنذار الانتهاء %+v", al)
	}
	// التجديد: نوعه من الأصل، وما يصير تجديدين قائمين
	ren, err := s.AddPermit(a, p1, PmPermitInput{Authority: "مديرية البلدية", Title: "تجديد إجازة البناء", RenewsID: &build})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddPermit(a, p1, PmPermitInput{Authority: "مديرية البلدية", Title: "تجديد ثاني", RenewsID: &build}); err == nil {
		t.Fatal("تجديدين قائمين مروا")
	}
	if err := s.VoidPermit(a, build, "إلغاء الأصل وإله تجديد"); err == nil {
		t.Fatal("إلغاء رخصة إلها تجديد قائم مر")
	}
	if al, _ = permitAlerts(db, p1, s.Today()); len(al) != 1 { // التجديد بعده ما انوافق عليه
		t.Fatalf("الإنذار والتجديد قيد التحضير %+v", al)
	}
	if err := s.SubmitPermit(a, ren, PmPermitSubmit{SubmittedOn: day(-1)}); err != nil {
		t.Fatal(err)
	}
	if err := s.DecidePermit(a, ren, PmPermitDecision{Decision: "approved", DecidedOn: day(0), ExpiresOn: str(day(20))}); err != nil {
		t.Fatal(err)
	}
	al, _ = permitAlerts(db, p1, s.Today())
	if len(al) != 1 || !strings.Contains(al[0].Text, "تنتهي خلال") {
		t.Fatalf("بعد التجديد ينذر بالجديد بس %+v", al)
	}
	got, _ = s.Permits(p1)
	if got.Summary.Expired != 0 || got.Summary.Soon != 1 || got.Summary.Valid != 1 {
		t.Fatalf("الملخص بعد التجديد %+v", got.Summary)
	}
	var kind string
	db.Get(&kind, `SELECT kind FROM "PmPermit" WHERE id=$1`, ren) //nolint:errcheck
	if kind != "building" {
		t.Fatalf("نوع التجديد %q", kind)
	}
	all, err := s.AllPermits()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, p := range all.Permits {
		seen[p.ID] = true
	}
	if !seen[ren] || !seen[other] {
		t.Fatal("الصفحة العامة ناقصة")
	}

	// الإلغاء بسبب، ومرتين مرفوض، والملغاة ما تنحسب
	if err := s.VoidPermit(a, power, "ص"); err == nil {
		t.Fatal("إلغاء بلا سبب مر")
	}
	if err := s.VoidPermit(a, power, "انسجلت على المشروع الغلط"); err != nil {
		t.Fatal(err)
	}
	if err := s.VoidPermit(a, power, "مرة ثانية"); err == nil {
		t.Fatal("إلغاء مرتين مر")
	}
	if got, _ = s.Permits(p1); got.Summary.Rejected != 0 || got.Summary.Total != 2 {
		t.Fatalf("الملغاة انحسبت %+v", got.Summary)
	}
	var events int
	db.Get(&events, `SELECT count(*) FROM "PmEvent" WHERE "projectId"=$1 AND action LIKE 'permit.%'`, p1) //nolint:errcheck
	if events != 10 {
		t.Fatalf("أحداث السجل %d", events)
	}

	// القاعدة تحمي نفسها
	for _, q := range []string{
		`UPDATE "PmPermit" SET status='approved' WHERE id='` + other + `'`,
		`UPDATE "PmPermit" SET "expiresOn"=now()::date WHERE id='` + other + `'`,
		`UPDATE "PmPermit" SET "voidedAt"=now(), "voidedById"='` + a + `' WHERE id='` + other + `'`,
		`UPDATE "PmPermit" SET "decisionNote"=NULL WHERE id='` + power + `'`,
		`UPDATE "PmPermit" SET fee=-1 WHERE id='` + other + `'`,
		`UPDATE "PmPermit" SET "renewsId"=id WHERE id='` + other + `'`,
		`UPDATE "PmPermit" SET seq=1 WHERE id='` + ren + `'`,
	} {
		if _, err := db.Exec(q); err == nil {
			t.Fatalf("القاعدة قبلت: %s", q)
		}
	}
}
