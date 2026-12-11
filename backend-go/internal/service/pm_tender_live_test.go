package service

import (
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
)

// TestPmTenderLive المناقصات: التحقق، ومسار القرار ← التقديم ← المحضر ← النتيجة، ولقطة جدول الكميات
// وقت التقديم، والفوز يكتب قيمة العقد، والخسارة بالفائز، والإحصاء، والإنذارات، وحماية القاعدة.
func TestPmTenderLive(t *testing.T) {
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
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'مسؤول عطاءات', $2, 'ADMIN', 'ACTIVE')`, a, "td_"+a[:6])
	s := NewPmService(db)
	day := func(n int) string { return s.Today().AddDate(0, 0, n).Format("2006-01-02") }
	str := func(v string) *string { return &v }
	f64 := func(v float64) *float64 { return &v }
	mk := func(name string) string {
		id, err := s.CreateProject(a, PmProjectInput{Name: name, Kind: "construction", Status: "tender", ClientName: "دائرة تجربة"})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	p1, p2, p3 := mk("مدرسة تجربة للعطاء"), mk("مستوصف تجربة للعطاء"), mk("مخزن تجربة للعطاء")
	defer func() {
		for _, p := range []string{p1, p2, p3} {
			db.Exec(`DELETE FROM "PmTenderBid" WHERE "tenderId" IN (SELECT id FROM "PmTender" WHERE "projectId"=$1)`, p) //nolint:errcheck
			db.Exec(`DELETE FROM "PmTender" WHERE "projectId"=$1`, p)                                                    //nolint:errcheck
			db.Exec(`DELETE FROM "PmBoqItem" WHERE "projectId"=$1`, p)                                                   //nolint:errcheck
			db.Exec(`DELETE FROM "PmEvent" WHERE "projectId"=$1`, p)                                                     //nolint:errcheck
			db.Exec(`DELETE FROM "PmProject" WHERE id=$1`, p)                                                            //nolint:errcheck
		}
		db.Exec(`DELETE FROM "Employee" WHERE id=$1`, a) //nolint:errcheck
	}()

	if d, err := s.Tender(p1); err != nil || d.Tender != nil {
		t.Fatalf("مشروع بلا مناقصة: %+v %v", d, err)
	}
	if err := s.DecideTender(a, p1, "go", nil); err == nil {
		t.Fatal("قرار بلا مناقصة مر")
	}
	base := PmTenderInput{Issuer: "مديرية تربية تجربة", Method: "public", SubmissionDeadline: day(5), BidBond: 2_000_000}
	for _, bad := range []PmTenderInput{
		{Issuer: "م", Method: "public", SubmissionDeadline: day(5)},
		{Issuer: "مديرية", Method: "auction", SubmissionDeadline: day(5)},
		{Issuer: "مديرية", Method: "public"},
		{Issuer: "مديرية", Method: "public", SubmissionDeadline: day(5), IssuedDate: str(day(6))},
		{Issuer: "مديرية", Method: "public", SubmissionDeadline: day(5), BidBond: -1},
	} {
		if err := s.SaveTender(a, p1, bad); err == nil {
			t.Fatalf("مناقصة غلط مرت %+v", bad)
		}
	}
	if err := s.SaveTender(a, p1, base); err != nil {
		t.Fatal(err)
	}
	base.Reference = str("م/2026/41")
	if err := s.SaveTender(a, p1, base); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddBoq(a, p1, PmBoqInput{Code: "01", Section: "خرسانة", Description: "صب خرسانة مسلحة", Unit: "م³", Qty: 100, UnitCost: 150_000, UnitPrice: 180_000}); err != nil {
		t.Fatal(err)
	}
	if err := s.SubmitTender(a, p1, 18_000_000); err == nil {
		t.Fatal("تقديم بلا قرار دخول مر")
	}
	if err := s.DecideTender(a, p1, "no_go", nil); err == nil {
		t.Fatal("عدم دخول بلا سبب مر")
	}
	if err := s.DecideTender(a, p1, "go", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTenderBid(a, p1, PmTenderBidInput{Bidder: "شركة أ", Price: 17_000_000}); err == nil {
		t.Fatal("سعر منافس قبل تقديمنا مر")
	}
	if err := s.SetTenderOutcome(a, p1, PmTenderOutcomeInput{Outcome: "won", Date: day(0)}); err == nil {
		t.Fatal("فوز بلا تقديم مر")
	}
	if err := s.SubmitTender(a, p1, 0); err == nil {
		t.Fatal("سعر صفر مر")
	}
	if err := s.SubmitTender(a, p1, 17_500_000); err != nil {
		t.Fatal(err)
	}
	if err := s.SubmitTender(a, p1, 17_400_000); err == nil {
		t.Fatal("تقديم مرتين مر")
	}
	if err := s.DecideTender(a, p1, "no_go", str("تغير الرأي")); err == nil {
		t.Fatal("تغيير القرار بعد التقديم مر")
	}
	// لقطة الجدول وقت التقديم ما تتغير بتعديل الجدول بعدين
	if _, err := s.AddBoq(a, p1, PmBoqInput{Code: "02", Section: "طابوق", Description: "بناء طابوق", Unit: "م²", Qty: 10, UnitCost: 20_000, UnitPrice: 25_000}); err != nil {
		t.Fatal(err)
	}
	for _, b := range []PmTenderBidInput{{Bidder: "شركة أ", Price: 17_000_000}, {Bidder: "شركة ب", Price: 19_000_000}} {
		if _, err := s.AddTenderBid(a, p1, b); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.AddTenderBid(a, p1, PmTenderBidInput{Bidder: "شركة أ", Price: 16_000_000}); err == nil {
		t.Fatal("منافس مكرر مر")
	}
	wrong, err := s.AddTenderBid(a, p1, PmTenderBidInput{Bidder: "شركة ج", Price: 1_000})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.VoidTenderBid(a, wrong, ""); err == nil {
		t.Fatal("إلغاء بلا سبب مر")
	}
	if err := s.VoidTenderBid(a, wrong, "رقم مكتوب غلط"); err != nil {
		t.Fatal(err)
	}
	d, err := s.Tender(p1)
	if err != nil {
		t.Fatal(err)
	}
	tn := d.Tender
	if tn == nil || *tn.BoqCost != 15_000_000 || *tn.BoqPrice != 18_000_000 || d.Boq.Price != 18_250_000 || *tn.SubmittedPrice != 17_500_000 {
		t.Fatalf("لقطة الجدول أو السعر غلط: %+v boq=%+v", tn, d.Boq)
	}
	if tn.Bids != 2 || *tn.LowestBid != 17_000_000 || *tn.Rank != 2 || len(d.Bids) != 2 || *tn.Reference != "م/2026/41" {
		t.Fatalf("المحضر غلط: %+v", tn)
	}
	if err := s.SetTenderOutcome(a, p1, PmTenderOutcomeInput{Outcome: "won", Date: day(0), WinnerName: str("شركة أ")}); err == nil {
		t.Fatal("فائز مع فوزنا مر")
	}
	if err := s.SetTenderOutcome(a, p1, PmTenderOutcomeInput{Outcome: "won", Date: day(1)}); err == nil {
		t.Fatal("نتيجة بالمستقبل مرت")
	}
	if err := s.SetTenderOutcome(a, p1, PmTenderOutcomeInput{Outcome: "won", Date: day(0)}); err != nil {
		t.Fatal(err)
	}
	var cv float64
	db.Get(&cv, `SELECT "contractValue"::float8 FROM "PmProject" WHERE id=$1`, p1) //nolint:errcheck
	if cv != 17_500_000 {
		t.Fatalf("قيمة العقد بعد الفوز %v", cv)
	}
	if err := s.SaveTender(a, p1, base); err == nil {
		t.Fatal("تعديل مناقصة محسومة مر")
	}
	if err := s.SetTenderOutcome(a, p1, PmTenderOutcomeInput{Outcome: "lost", Date: day(0)}); err == nil {
		t.Fatal("حسم مرتين مر")
	}

	// الثانية: خسارة بالفائز. الثالثة: لا ندخل، وموعدها قريب ينذر قبل القرار
	if err := s.SaveTender(a, p2, PmTenderInput{Issuer: "دائرة صحة تجربة", Method: "limited", SubmissionDeadline: day(0)}); err != nil {
		t.Fatal(err)
	}
	if err := s.DecideTender(a, p2, "go", nil); err != nil {
		t.Fatal(err)
	}
	if err := s.SubmitTender(a, p2, 11_000_000); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTenderOutcome(a, p2, PmTenderOutcomeInput{Outcome: "lost", Date: day(0), WinnerPrice: f64(10_000_000)}); err == nil {
		t.Fatal("سعر فائز بلا اسم مر")
	}
	if err := s.SetTenderOutcome(a, p2, PmTenderOutcomeInput{Outcome: "lost", Date: day(0), WinnerName: str("شركة د"), WinnerPrice: f64(10_000_000)}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveTender(a, p3, PmTenderInput{Issuer: "شركة خاصة تجربة", Method: "private", SubmissionDeadline: day(2)}); err != nil {
		t.Fatal(err)
	}
	al, err := tenderAlerts(db, p3, s.Today())
	if err != nil || len(al) != 2 {
		t.Fatalf("إنذارات الموعد القريب %+v %v", al, err)
	}
	if err := s.DecideTender(a, p3, "no_go", str("خارج اختصاصنا")); err != nil {
		t.Fatal(err)
	}
	if al, _ = tenderAlerts(db, p3, s.Today()); len(al) != 0 {
		t.Fatalf("إنذار بعد عدم الدخول %+v", al)
	}
	if err := s.SetTenderOutcome(a, p3, PmTenderOutcomeInput{Outcome: "withdrawn", Date: day(0), Note: str("لا شيء")}); err == nil {
		t.Fatal("نتيجة لمناقصة ما دخلناها مرت")
	}

	l, err := s.Tenders()
	if err != nil {
		t.Fatal(err)
	}
	mine := 0
	for _, x := range l.Tenders {
		if x.ProjectID == p1 || x.ProjectID == p2 || x.ProjectID == p3 {
			mine++
		}
	}
	if mine != 3 || l.Stats.Won < 1 || l.Stats.Lost < 1 || l.Stats.AvgGap == nil {
		t.Fatalf("السجل والإحصاء غلط: %d %+v", mine, l.Stats)
	}

	// القاعدة تحمي نفسها
	for _, q := range []string{
		`UPDATE "PmTender" SET outcome='cancelled', "outcomeDate"=now(), "outcomeById"=$2 WHERE "projectId"=$1`,
		`UPDATE "PmTender" SET "winnerName"='شركة', "winnerPrice"=5 WHERE "projectId"=$1`,
		`UPDATE "PmTender" SET decision='no_go' WHERE "projectId"=$1`,
	} {
		if _, err := db.Exec(q, p1, a); err == nil {
			t.Fatalf("القاعدة قبلت: %s", q)
		}
	}
	if _, err := db.Exec(`UPDATE "PmTenderBid" SET "voidReason"=NULL WHERE id=$1`, wrong); err == nil {
		t.Fatal("القاعدة قبلت إلغاء بلا سبب")
	}
}
