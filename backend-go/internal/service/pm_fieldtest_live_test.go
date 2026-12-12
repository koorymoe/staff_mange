package service

import (
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
)

// TestPmFieldTestLive سجل الاختبارات: التحقق، والنتيجة المحسوبة من الحدود، ومعايرة الجهاز، والدفعة،
// والإعادة وشروطها، والفاشل المفتوح وإنذاره، والإلغاء، وحماية القاعدة.
func TestPmFieldTestLive(t *testing.T) {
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
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'مهندس فحص', $2, 'ADMIN', 'ACTIVE')`, a, "ts_"+a[:6])
	s := NewPmService(db)
	today := s.Today()
	day := func(n int) string { return today.AddDate(0, 0, n).Format("2006-01-02") }
	str := func(v string) *string { return &v }
	f := func(v float64) *float64 { return &v }
	b := func(v bool) *bool { return &v }
	mk := func(name string) string {
		id, err := s.CreateProject(a, PmProjectInput{Name: name, Kind: "solar", Status: "tender", ClientName: "زبون"})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	p1, p2 := mk("مشروع قياسات أول"), mk("مشروع قياسات ثاني")
	defer func() {
		for _, p := range []string{p1, p2} {
			db.Exec(`UPDATE "PmTest" SET "retestOf"=NULL WHERE "projectId"=$1`, p) //nolint:errcheck
			db.Exec(`DELETE FROM "PmTest" WHERE "projectId"=$1`, p)                //nolint:errcheck
			db.Exec(`DELETE FROM "PmEvent" WHERE "projectId"=$1`, p)               //nolint:errcheck
			db.Exec(`DELETE FROM "PmProject" WHERE id=$1`, p)                      //nolint:errcheck
		}
		db.Exec(`DELETE FROM "Employee" WHERE id=$1`, a) //nolint:errcheck
	}()
	user := func(err error, want string) {
		t.Helper()
		if _, ok := err.(PmUserErr); !ok || !strings.Contains(err.Error(), want) {
			t.Fatalf("أردنا خطأ «%s»، طلع: %v", want, err)
		}
	}
	ins := func() PmTestInput {
		return PmTestInput{Kind: "insulation", Unit: str("MΩ"), MinValue: f(1), TestedOn: day(-9), TestedBy: "فني القياس",
			Instrument: str("ميغر 1000V"), CalibratedUntil: str(day(100)),
			Rows: []PmTestRow{{Subject: "سلسلة 1", Measured: f(250)}, {Subject: "سلسلة 2", Measured: f(0.4)}, {Subject: "سلسلة 3", Measured: f(1)}}}
	}

	// ١) التحقق
	for _, c := range []struct {
		mod  func(*PmTestInput)
		want string
	}{
		{func(in *PmTestInput) { in.Kind = "magic" }, "نوع الاختبار"},
		{func(in *PmTestInput) { in.TestedBy = "ف" }, "اسم الفاحص"},
		{func(in *PmTestInput) { in.TestedOn = day(1) }, "بالمستقبل"},
		{func(in *PmTestInput) { in.CalibratedUntil = str(day(-10)) }, "معايرة جهاز القياس منتهية"},
		{func(in *PmTestInput) { in.MaxValue = f(0.5) }, "الحد الأدنى أكبر"},
		{func(in *PmTestInput) { in.Unit = nil }, "وحدة القياس"},
		{func(in *PmTestInput) { in.Rows = nil }, "قياساً واحداً"},
		{func(in *PmTestInput) { in.Rows[1].Subject = "سلسلة 1" }, "مكرر"},
		{func(in *PmTestInput) { in.Rows[2].Measured = nil }, "اكتب القراءة"},
		{func(in *PmTestInput) { in.MinValue = nil; in.Unit = nil }, "تحتاج حداً"},
	} {
		in := ins()
		c.mod(&in)
		_, err := s.AddTests(a, p1, in)
		user(err, c.want)
	}
	_, err := s.AddTests(a, p1, PmTestInput{Kind: "polarity", TestedOn: day(-9), TestedBy: "فني القياس", Rows: []PmTestRow{{Subject: "سلسلة 1"}}})
	user(err, "مطابق أو غير مطابق")

	// ٢) دفعة: النتيجة محسوبة من الحدود (الحد نفسه مطابق)
	ids, err := s.AddTests(a, p1, ins())
	if err != nil {
		t.Fatal(err)
	}
	pol, err := s.AddTests(a, p1, PmTestInput{Kind: "polarity", TestedOn: day(-2), TestedBy: "فني القياس", Rows: []PmTestRow{{Subject: "الإنفرتر أ", Passed: b(true)}, {Subject: "الإنفرتر ب", Passed: b(false)}}})
	if err != nil {
		t.Fatal(err)
	}
	ts, err := s.Tests(p1)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]PmTest{}
	for _, x := range ts.Tests {
		by[x.ID] = x
	}
	if !by[ids[0]].Passed || by[ids[1]].Passed || !by[ids[2]].Passed || by[ids[1]].Code != "TST-002" || !by[ids[1]].OpenFail || by[ids[1]].OpenDays == nil || *by[ids[1]].OpenDays != 9 {
		t.Fatalf("النتائج: %+v", ts.Tests)
	}
	sm := ts.Summary
	if sm.Total != 5 || sm.Failed != 2 || sm.OpenFails != 2 || sm.OldFails != 1 || len(sm.ByKind) != 2 || sm.LastTested == nil || *sm.LastTested != day(-2) {
		t.Fatalf("الملخص: %+v", sm)
	}
	if ts.Tests[0].OpenFail != true {
		t.Fatal("الفاشل المفتوح لازم يطلع أول")
	}
	alerts, err := testAlerts(db, p1, today)
	if err != nil || len(alerts) != 1 || alerts[0].Level != "danger" {
		t.Fatalf("الإنذار: %+v %v", alerts, err)
	}

	// ٣) الإعادة وشروطها
	re := func(of string, v float64, on int) PmTestInput {
		in := ins()
		in.TestedOn = day(on)
		in.Rows = []PmTestRow{{Subject: "سلسلة 2 بعد تبديل الكونكتر", Measured: f(v), RetestOf: str(of)}}
		return in
	}
	_, err = s.AddTests(a, p1, re(ids[0], 300, 0))
	user(err, "مطابق — ما يحتاج")
	_, err = s.AddTests(a, p2, re(ids[1], 300, 0))
	user(err, "مشروع ثاني")
	_, err = s.AddTests(a, p1, re(ids[1], 300, -10))
	user(err, "قبل تاريخ")
	wrongKind := PmTestInput{Kind: "polarity", TestedOn: day(0), TestedBy: "فني القياس", Rows: []PmTestRow{{Subject: "إعادة", Passed: b(true), RetestOf: str(ids[1])}}}
	_, err = s.AddTests(a, p1, wrongKind)
	user(err, "نفس نوع الاختبار")
	// إعادة فاشلة ثانية: الأصل ينغلق والإعادة تصير هي المفتوحة
	r1, err := s.AddTests(a, p1, re(ids[1], 0.6, -1))
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.AddTests(a, p1, re(ids[1], 300, 0))
	user(err, "انعاد مسبقاً")
	r2, err := s.AddTests(a, p1, re(r1[0], 180, 0))
	if err != nil {
		t.Fatal(err)
	}
	ts, _ = s.Tests(p1)
	if ts.Summary.OpenFails != 1 {
		t.Fatalf("بعد الإعادة الناجحة: %+v", ts.Summary)
	}
	for _, x := range ts.Tests {
		if x.ID == ids[1] && (x.OpenFail || x.RetestedBy == nil || *x.RetestedBy != "TST-006") {
			t.Fatalf("الأصل: %+v", x)
		}
		if x.ID == r2[0] && (x.RetestOfCode == nil || *x.RetestOfCode != "TST-006" || !x.Passed) {
			t.Fatalf("الإعادة الثانية: %+v", x)
		}
	}
	alerts, _ = testAlerts(db, p1, today)
	if len(alerts) != 1 || alerts[0].Level != "warn" {
		t.Fatalf("الإنذار بعد الإعادة: %+v", alerts)
	}

	// ٤) الإلغاء: المعاد ما ينلغى قبل إعادته
	user(s.VoidTest(a, r1[0], "قراءة غلط"), "إعادة فعّالة")
	if err := s.VoidTest(a, r2[0], "سُجّلت على السلسلة الغلط"); err != nil {
		t.Fatal(err)
	}
	user(s.VoidTest(a, r2[0], "مرة ثانية"), "ملغى مسبقاً")
	if err := s.VoidTest(a, pol[1], "الإنفرتر ب ما ركب بعد"); err != nil {
		t.Fatal(err)
	}
	ts, _ = s.Tests(p1)
	if ts.Summary.OpenFails != 1 || ts.Summary.Total != 5 {
		t.Fatalf("بعد الإلغاء: %+v", ts.Summary)
	}
	all, err := s.Tests("")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, x := range all.Tests {
		if x.ID == r1[0] && x.OpenFail {
			found = true
		}
		if x.VoidedAt != nil {
			t.Fatal("الملغى ما يطلع بصفحة كل المشاريع")
		}
	}
	if !found {
		t.Fatal("الفاشل المفتوح لازم يطلع بصفحة كل المشاريع")
	}

	// ٥) حماية القاعدة
	for _, q := range []string{
		`UPDATE "PmTest" SET passed=true WHERE id='` + ids[1] + `'`,
		`UPDATE "PmTest" SET measured=NULL WHERE id='` + ids[0] + `'`,
		`UPDATE "PmTest" SET "calibratedUntil"=$1::date - 30 WHERE id='` + ids[0] + `'`,
		`UPDATE "PmTest" SET "maxValue"=0.5 WHERE id='` + ids[0] + `'`,
		`UPDATE "PmTest" SET "voidedAt"=now(), "voidedById"='` + a + `', "voidReason"='x' WHERE id='` + ids[0] + `'`,
	} {
		var err error
		if strings.Contains(q, "$1") {
			_, err = db.Exec(q, day(-9))
		} else {
			_, err = db.Exec(q)
		}
		if err == nil {
			t.Fatalf("القاعدة قبلت: %s", q)
		}
	}
	var n int
	db.Get(&n, `SELECT count(*) FROM "PmEvent" WHERE "projectId"=$1 AND action LIKE 'test.%'`, p1) //nolint:errcheck
	if n != 6 {                                                                                    // دفعتان + إعادتان + إلغاءان
		t.Fatalf("أحداث المشروع: %d", n)
	}
}
