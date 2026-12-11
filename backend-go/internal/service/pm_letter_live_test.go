package service

import (
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
)

// TestPmLetterLive سجل المراسلات: الترقيم بالاتجاه، والتحقق، والرد يسكّر الأصل، وإلغاء الرد يرجّعه،
// والتسكير بلا رد بسبب، والإنذارات، وحماية القاعدة.
func TestPmLetterLive(t *testing.T) {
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
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'مسؤول مراسلات', $2, 'ADMIN', 'ACTIVE')`, a, "lt_"+a[:6])
	s := NewPmService(db)
	day := func(n int) string { return s.Today().AddDate(0, 0, n).Format("2006-01-02") }
	str := func(v string) *string { return &v }
	mk := func(name string) string {
		id, err := s.CreateProject(a, PmProjectInput{Name: name, Kind: "construction", Status: "tender", ClientName: "زبون"})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	p1, p2 := mk("مشروع مراسلات أول"), mk("مشروع مراسلات ثاني")
	defer func() {
		for _, p := range []string{p1, p2} {
			db.Exec(`DELETE FROM "PmLetter" WHERE "projectId"=$1 AND "replyToId" IS NOT NULL`, p) //nolint:errcheck
			db.Exec(`DELETE FROM "PmLetter" WHERE "projectId"=$1`, p)                             //nolint:errcheck
			db.Exec(`DELETE FROM "PmEvent" WHERE "projectId"=$1`, p)                              //nolint:errcheck
			db.Exec(`DELETE FROM "PmProject" WHERE id=$1`, p)                                     //nolint:errcheck
		}
		db.Exec(`DELETE FROM "Employee" WHERE id=$1`, a) //nolint:errcheck
	}()
	ok := PmLetterInput{Direction: "in", LetterDate: day(-5), Party: "المهندس المقيم", Subject: "طلب تقديم جدول زمني محدث", Category: "instruction", NeedsReply: true, ReplyDue: str(day(-1))}
	for _, bad := range []PmLetterInput{
		{Direction: "side", LetterDate: day(0), Party: "جهة", Subject: "موضوع"},
		{Direction: "in", LetterDate: day(1), Party: "جهة", Subject: "موضوع"},
		{Direction: "in", LetterDate: day(0), Party: "ج", Subject: "موضوع"},
		{Direction: "in", LetterDate: day(0), Party: "جهة", Subject: "مو"},
		{Direction: "in", LetterDate: day(0), Party: "جهة", Subject: "موضوع", Category: "gossip"},
		{Direction: "in", LetterDate: day(0), Party: "جهة", Subject: "موضوع", ReplyDue: str(day(3))},
		{Direction: "in", LetterDate: day(0), Party: "جهة", Subject: "موضوع", NeedsReply: true, ReplyDue: str(day(-3))},
	} {
		if _, err := s.AddLetter(a, p1, bad); err == nil {
			t.Fatalf("كتاب غلط مر %+v", bad)
		}
	}
	in1, err := s.AddLetter(a, p1, ok)
	if err != nil {
		t.Fatal(err)
	}
	in2, err := s.AddLetter(a, p1, PmLetterInput{Direction: "in", LetterDate: day(0), Party: "الزبون", Subject: "استفسار عن موعد التسليم", NeedsReply: true, ReplyDue: str(day(1))})
	if err != nil {
		t.Fatal(err)
	}
	other, _ := s.AddLetter(a, p2, PmLetterInput{Direction: "in", LetterDate: day(0), Party: "جهة ثانية", Subject: "كتاب بمشروع ثاني"})

	al, err := letterAlerts(db, p1, s.Today())
	if err != nil || len(al) != 2 {
		t.Fatalf("الإنذارات قبل الرد %+v %v", al, err)
	}
	// رد بنفس الاتجاه أو من مشروع ثاني أو قبل تاريخ الأصل مرفوض
	for _, bad := range []PmLetterInput{
		{Direction: "in", LetterDate: day(0), Party: "المهندس المقيم", Subject: "رد غلط", ReplyToID: &in1},
		{Direction: "out", LetterDate: day(0), Party: "جهة ثانية", Subject: "رد غلط", ReplyToID: &other},
		{Direction: "out", LetterDate: day(-6), Party: "المهندس المقيم", Subject: "رد غلط", ReplyToID: &in1},
	} {
		if _, err := s.AddLetter(a, p1, bad); err == nil {
			t.Fatalf("رد غلط مر %+v", bad)
		}
	}
	out1, err := s.AddLetter(a, p1, PmLetterInput{Direction: "out", LetterDate: day(0), Party: "المهندس المقيم", Subject: "تقديم الجدول الزمني المحدث", ReplyToID: &in1, NeedsReply: true, ReplyDue: str(day(7))})
	if err != nil {
		t.Fatal(err)
	}
	l, err := s.Letters(p1)
	if err != nil {
		t.Fatal(err)
	}
	codes := map[string]PmLetter{}
	for _, x := range l.Letters {
		codes[x.ID] = x
	}
	if codes[in1].Code != "IN-001" || codes[in2].Code != "IN-002" || codes[out1].Code != "OUT-001" || codes[in1].ClosedAt == nil || codes[in1].Replies == nil || *codes[in1].Replies != "OUT-001" {
		t.Fatalf("الترقيم أو التسكير بالرد غلط: %+v", codes)
	}
	if l.Summary.In != 2 || l.Summary.Out != 1 || l.Summary.AwaitUs != 1 || l.Summary.AwaitThem != 1 {
		t.Fatalf("الملخص غلط %+v", l.Summary)
	}
	// إلغاء الرد يرجّع الأصل مفتوحاً
	if err := s.VoidLetter(a, out1, ""); err == nil {
		t.Fatal("إلغاء بلا سبب مر")
	}
	if err := s.VoidLetter(a, out1, "انسجل على المشروع الغلط"); err != nil {
		t.Fatal(err)
	}
	var closed bool
	db.Get(&closed, `SELECT "closedAt" IS NOT NULL FROM "PmLetter" WHERE id=$1`, in1) //nolint:errcheck
	if closed {
		t.Fatal("الأصل ما رجع مفتوحاً بعد إلغاء الرد")
	}
	if err := s.VoidLetter(a, out1, "مرة ثانية"); err == nil {
		t.Fatal("إلغاء مرتين مر")
	}
	if _, err := s.AddLetter(a, p1, PmLetterInput{Direction: "in", LetterDate: day(0), Party: "جهة", Subject: "رد على ملغي", ReplyToID: &out1}); err == nil {
		t.Fatal("رد على كتاب ملغي مر")
	}
	// تسكير بلا رد
	if err := s.CloseLetter(a, in2, ""); err == nil {
		t.Fatal("تسكير بلا سبب مر")
	}
	if err := s.CloseLetter(a, in2, "أُجيب هاتفياً وأُبلغ الزبون"); err != nil {
		t.Fatal(err)
	}
	if err := s.CloseLetter(a, in2, "مرة ثانية"); err == nil {
		t.Fatal("تسكير مرتين مر")
	}
	if err := s.CloseLetter(a, other, "لا يحتاج رداً أصلاً"); err == nil {
		t.Fatal("تسكير كتاب لا ينتظر رداً مر")
	}
	if al, _ = letterAlerts(db, p1, s.Today()); len(al) != 1 {
		t.Fatalf("الإنذارات بعد التسكير %+v", al)
	}

	// القاعدة تحمي نفسها
	for _, q := range []string{
		`UPDATE "PmLetter" SET "voidedAt"=now(), "voidedById"=$2 WHERE id=$1`,
		`UPDATE "PmLetter" SET "needsReply"=false WHERE id=$1`,
		`UPDATE "PmLetter" SET "replyToId"=id WHERE id=$1`,
		`UPDATE "PmLetter" SET direction='side' WHERE id=$1`,
	} {
		if _, err := db.Exec(q, in2, a); err == nil {
			t.Fatalf("القاعدة قبلت: %s", q)
		}
	}
}
