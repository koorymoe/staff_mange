package service

import (
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
)

// TestPmCashFlowLive التدفق النقدي: الفعلي من المستلم والمصاريف، والمتوقع بتاريخه (متأخر، خلال 90
// يوماً، بعد النافذة، بلا تاريخ)، والمستحق لمقاولي الباطن، وعقود الباطن غير المستخلصة.
func TestPmCashFlowLive(t *testing.T) {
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
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'محاسب تدفق', $2, 'ADMIN', 'ACTIVE')`, a, "cf_"+a[:6])
	defer func() {
		for _, tb := range []string{"PmCertificate", "PmSubcontract", "PmEvent", "PmCost", "PmBilling"} {
			db.Exec(`DELETE FROM "`+tb+`" WHERE "projectId" IN (SELECT id FROM "PmProject" WHERE "createdById" = $1)`, a) //nolint:errcheck
		}
		db.Exec(`DELETE FROM "PmProject" WHERE "createdById" = $1`, a) //nolint:errcheck
		db.Exec(`DELETE FROM "PmParty" WHERE "createdById" = $1`, a)   //nolint:errcheck
		db.Exec(`DELETE FROM "Employee" WHERE id = $1`, a)             //nolint:errcheck
	}()
	s := NewPmService(db)
	today := s.Today()
	day := func(n int) *string { v := today.AddDate(0, 0, n).Format("2006-01-02"); return &v }
	pid, err := s.CreateProject(a, PmProjectInput{Name: "مشروع تدفق نقدي", Kind: "construction", Status: "active", ClientName: "زبون",
		ContractValue: 100_000_000, RetentionPct: 5, StartDate: day(-90), EndDate: day(200)})
	if err != nil {
		t.Fatal(err)
	}
	bill := func(title string, amount float64, due *string, pay float64) {
		t.Helper()
		id, err := s.AddBilling(a, pid, PmBillingInput{Title: title, Kind: "progress", Amount: amount, DueDate: due})
		if err != nil {
			t.Fatal(err)
		}
		if pay > 0 {
			if err := s.StepBilling(a, id, PmBillingStep{Action: "invoice"}); err != nil {
				t.Fatal(err)
			}
			if err := s.StepBilling(a, id, PmBillingStep{Action: "pay", PaidAmount: pay}); err != nil {
				t.Fatal(err)
			}
		}
	}
	bill("الدفعة المقدمة", 20_000_000, day(-30), 20_000_000)
	bill("المستخلص الأول", 10_000_000, day(-10), 4_000_000) // الباقي 6م متأخر
	bill("المستخلص الثاني", 15_000_000, day(40), 0)
	bill("دفعة بلا موعد", 5_000_000, nil, 0)
	bill("الدفعة النهائية", 8_000_000, day(300), 0)
	if _, err := s.AddCost(a, pid, PmCostInput{SpentOn: *day(-40), Category: "material", Description: "حديد تسليح", Amount: 3_000_000}); err != nil {
		t.Fatal(err)
	}
	party, err := s.AddParty(a, PmPartyInput{Name: "مقاول تدفق " + a[:6], Trade: "civil"})
	if err != nil {
		t.Fatal(err)
	}
	sc, err := s.AddSubcontract(a, pid, PmSubcontractInput{PartyID: party, Title: "أعمال الهيكل", Value: 20_000_000, RetentionPct: 10})
	if err != nil {
		t.Fatal(err)
	}
	cert, err := s.AddCertificate(a, pid, PmCertInput{SubcontractID: &sc, PeriodEnd: *day(-1), GrossToDate: 10_000_000})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ApproveCertificate(a, true, cert); err != nil {
		t.Fatal(err)
	}
	if err := s.PayCertificate(a, cert, 1_000_000); err != nil {
		t.Fatal(err)
	}
	var net float64
	db.Get(&net, `SELECT net::float8 FROM "PmCertificate" WHERE id=$1`, cert) //nolint:errcheck

	cf, err := s.CashFlow(pid)
	if err != nil {
		t.Fatal(err)
	}
	tt := cf.Totals
	want := PmCashTotals{InToDate: 24_000_000, OutToDate: 4_000_000, Net: 20_000_000, OverdueIn: 6_000_000, PayableNow: net - 1_000_000,
		Next90In: 15_000_000, UndatedIn: 5_000_000, LaterIn: 8_000_000, SubsRemaining: 10_000_000}
	if tt != want {
		t.Fatalf("المجاميع\n got %+v\nwant %+v", tt, want)
	}
	if len(cf.Months) != pmCashBack+pmCashAhead+1 {
		t.Fatalf("الأشهر %d", len(cf.Months))
	}
	cur := cf.Months[pmCashBack]
	if cur.Month != today.Format("2006-01") || cur.InActual != 24_000_000 || cur.OutActual < 1_000_000 || cur.InExpected < 6_000_000 || cur.OutDue != net-1_000_000 {
		t.Fatalf("الشهر الحالي %+v", cur)
	}
	var sumOut, sumExp float64
	for _, m := range cf.Months {
		sumOut += m.OutActual
		sumExp += m.InExpected
	}
	if sumOut != 4_000_000 || sumExp != 21_000_000 { // 6م متأخر + 15م خلال النافذة
		t.Fatalf("مجموع الأشهر خارج %v متوقع %v", sumOut, sumExp)
	}
	// القادم: المتأخر أولاً بتاريخه، ثم مستحق الباطن (اليوم)، ثم بعد 40 يوماً
	if len(cf.Upcoming) != 3 || cf.Upcoming[0].LateDays != 10 || cf.Upcoming[1].Source != "cert" || cf.Upcoming[2].Amount != 15_000_000 {
		t.Fatalf("القادم %+v", cf.Upcoming)
	}
	all, err := s.CashFlow("")
	if err != nil || all.Totals.InToDate < 24_000_000 || all.Totals.SubsRemaining < 10_000_000 {
		t.Fatalf("كل المشاريع %+v %v", all.Totals, err)
	}
	// مشروع غير موجود
	if _, err := s.CashFlow(uuid.NewString()); err == nil {
		t.Fatal("مشروع غير موجود مر")
	}
}
