package service

import (
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
)

// TestPmRatingLive تقييم الأطراف: الدرجات وحدودها، والدرجة المنخفضة تحتاج ملاحظة، والعقد من نفس المشروع
// والطرف، والمتوسطات (السلامة «لا تنطبق» ما تنحسب)، وأرقام النظام على عقودهم، والإلغاء، وحماية القاعدة.
func TestPmRatingLive(t *testing.T) {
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
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'مقيّم تجربة', $2, 'ADMIN', 'ACTIVE')`, a, "rt_"+a[:6])
	s := NewPmService(db)
	day := func(n int) string { return s.Today().AddDate(0, 0, n).Format("2006-01-02") }
	str := func(v string) *string { return &v }
	ip := func(v int) *int { return &v }
	pid, err := s.CreateProject(a, PmProjectInput{Name: "مشروع تقييم تجربة", Kind: "construction", Status: "tender", ClientName: "زبون"})
	if err != nil {
		t.Fatal(err)
	}
	p1, _ := s.AddParty(a, PmPartyInput{Name: "مقاول تقييم " + a[:6], Trade: "civil"})
	p2, _ := s.AddParty(a, PmPartyInput{Name: "مورد تقييم " + a[:6], Trade: "supplier"})
	sc, err := s.AddSubcontract(a, pid, PmSubcontractInput{PartyID: p1, Title: "أعمال الهيكل", Value: 10_000_000})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		db.Exec(`DELETE FROM "PmPartyRating" WHERE "partyId" IN ($1,$2)`, p1, p2) //nolint:errcheck
		db.Exec(`DELETE FROM "PmSiteItem" WHERE "projectId"=$1`, pid)             //nolint:errcheck
		db.Exec(`DELETE FROM "PmSubcontract" WHERE "projectId"=$1`, pid)          //nolint:errcheck
		db.Exec(`DELETE FROM "PmEvent" WHERE "projectId"=$1`, pid)                //nolint:errcheck
		db.Exec(`DELETE FROM "PmProject" WHERE id=$1`, pid)                       //nolint:errcheck
		db.Exec(`DELETE FROM "PmParty" WHERE id IN ($1,$2)`, p1, p2)              //nolint:errcheck
		db.Exec(`DELETE FROM "Employee" WHERE id=$1`, a)                          //nolint:errcheck
	}()
	for _, bad := range []PmPartyRatingInput{
		{RatedOn: day(0), Quality: 0, Schedule: 3, Cooperation: 3},
		{RatedOn: day(0), Quality: 6, Schedule: 3, Cooperation: 3},
		{RatedOn: day(1), Quality: 3, Schedule: 3, Cooperation: 3},
		{RatedOn: day(0), Quality: 2, Schedule: 3, Cooperation: 3},
		{RatedOn: day(0), Quality: 3, Schedule: 3, Cooperation: 3, Safety: ip(1)},
		{RatedOn: day(0), Quality: 3, Schedule: 3, Cooperation: 3, SubcontractID: &sc},
	} {
		if _, err := s.AddPartyRating(a, p1, bad); err == nil {
			t.Fatalf("تقييم غلط مر %+v", bad)
		}
	}
	if _, err := s.AddPartyRating(a, p2, PmPartyRatingInput{ProjectID: &pid, SubcontractID: &sc, RatedOn: day(0), Quality: 4, Schedule: 4, Cooperation: 4}); err == nil {
		t.Fatal("عقد طرف ثاني مر")
	}
	if _, err := s.AddPartyRating(a, p1, PmPartyRatingInput{ProjectID: &pid, SubcontractID: &sc, RatedOn: day(-30), Quality: 4, Schedule: 2, Safety: ip(5), Cooperation: 5, Note: str("تأخر أسبوعين بصب السقف")}); err != nil {
		t.Fatal(err)
	}
	r2, err := s.AddPartyRating(a, p1, PmPartyRatingInput{RatedOn: day(0), Quality: 5, Schedule: 4, Cooperation: 3})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddSiteItem(a, pid, PmSiteInput{Kind: "ncr", Title: "تعشيش بالعمود C4", SubcontractID: &sc}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddSiteItem(a, pid, PmSiteInput{Kind: "punch", Title: "تشطيب حافة السقف", SubcontractID: &sc}); err != nil {
		t.Fatal(err)
	}
	pr, err := s.PartyProfile(p1)
	if err != nil {
		t.Fatal(err)
	}
	// الأول (4+2+5+5)/4 = 4، الثاني (5+4+3)/3 = 4 ← المتوسط 4. السلامة متوسطها 5 (الثاني لا تنطبق)
	if pr.Score.Count != 2 || *pr.Score.Overall != 4 || *pr.Score.Safety != 5 || *pr.Score.Schedule != 3 || len(pr.Ratings) != 2 || pr.Ratings[0].Overall != 4 {
		t.Fatalf("المتوسطات غلط %+v", pr.Score)
	}
	if pr.Facts.Subcontracts != 1 || pr.Facts.Ncr != 1 || pr.Facts.NcrOpen != 1 || pr.Facts.Punch != 1 || pr.Facts.Projects != 1 {
		t.Fatalf("أرقام النظام غلط %+v", pr.Facts)
	}
	parties, _ := s.Parties()
	for _, p := range parties {
		if p.ID == p1 && (p.RatingCount != 2 || p.RatingAvg == nil || *p.RatingAvg != 4) {
			t.Fatalf("الدليل بلا التقييم %+v", p)
		}
	}
	if err := s.VoidPartyRating(a, r2, ""); err == nil {
		t.Fatal("إلغاء بلا سبب مر")
	}
	if err := s.VoidPartyRating(a, r2, "تقييم مكرر"); err != nil {
		t.Fatal(err)
	}
	if pr, _ = s.PartyProfile(p1); pr.Score.Count != 1 {
		t.Fatalf("الملغي انحسب %+v", pr.Score)
	}
	for _, q := range []string{
		`INSERT INTO "PmPartyRating" ("partyId","ratedOn",quality,schedule,cooperation,"createdById") VALUES ($1, now(), 1, 3, 3, $2)`,
		`INSERT INTO "PmPartyRating" ("partyId","ratedOn",quality,schedule,cooperation,"createdById") VALUES ($1, now(), 7, 3, 3, $2)`,
	} {
		if _, err := db.Exec(q, p1, a); err == nil {
			t.Fatalf("القاعدة قبلت: %s", q)
		}
	}
}
