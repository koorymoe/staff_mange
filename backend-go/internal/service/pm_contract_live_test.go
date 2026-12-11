package service

import (
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
)

// 🏗️ (12-10) العقود والمستخلصات والضمانات: مستخلص الزبون يصير دفعة مفوترة، ومستخلص الباطن ينصرف ككلفة،
// والسلسلة (تراكمي − سابق) ما تنكسر، واللي أعدّ ما يعتمد، والمحتجز ينطلق بس بعد ما يخلص العقد.
func TestPmContractLive(t *testing.T) {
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
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'مدير مشاريع', $3, 'ADMIN', 'ACTIVE'), ($2, 'محاسب مشاريع', $4, 'ADMIN', 'ACTIVE')`,
		a, b, "pc_"+a[:6], "pc_"+b[:6])
	// تنظيف بـdefer مو t.Cleanup: Cleanup يشتغل بعد defer db.Close() فكان يفشل بصمت ويخلي بقايا
	defer func() {
		for _, tb := range []string{"PmBond", "PmCertificate", "PmSubcontract", "PmEvent", "PmCost", "PmBilling", "PmBoqItem", "PmChange"} {
			db.Exec(`DELETE FROM "`+tb+`" WHERE "projectId" IN (SELECT id FROM "PmProject" WHERE "createdById" = $1)`, a) //nolint:errcheck
		}
		db.Exec(`DELETE FROM "PmProject" WHERE "createdById" = $1`, a) //nolint:errcheck
		db.Exec(`DELETE FROM "PmParty" WHERE "createdById" = $1`, a)   //nolint:errcheck
		db.Exec(`DELETE FROM "Employee" WHERE id IN ($1, $2)`, a, b)   //nolint:errcheck
	}()
	s := NewPmService(db)
	s.now = func() time.Time { return time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC) }
	str := func(v string) *string { return &v }

	pid, err := s.CreateProject(a, PmProjectInput{Name: "مجمع تجربة سكني", Kind: "construction", Status: "active", ClientName: "جهة تجربة",
		ContractValue: 100_000_000, AdvancePct: 20, RetentionPct: 5, StartDate: str("2026-01-01"), EndDate: str("2026-12-31")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddBoq(a, pid, PmBoqInput{Code: "C1", Description: "خرسانة", Unit: "م3", Qty: 100, UnitCost: 500_000, UnitPrice: 1_000_000, DoneQty: 30}); err != nil {
		t.Fatal(err)
	}

	// ═ مستخلص الزبون ═
	pv, err := s.PreviewCertificate(pid, PmCertInput{})
	if err != nil {
		t.Fatal(err)
	}
	if pv.Seq != 1 || pv.Suggested != 30_000_000 || pv.AdvanceLeft != 20_000_000 {
		t.Fatalf("preview %+v", pv)
	}
	if _, err := s.AddCertificate(a, pid, PmCertInput{PeriodEnd: "2026-02-28", GrossToDate: 30_000_000, Deductions: 1000}); err == nil {
		t.Fatal("خصم بلا سبب مر")
	}
	if _, err := s.AddCertificate(a, pid, PmCertInput{PeriodEnd: "2026-02-28", GrossToDate: 200_000_000}); err == nil {
		t.Fatal("تراكمي أكثر من العقد مر")
	}
	c1, err := s.AddCertificate(a, pid, PmCertInput{PeriodEnd: "2026-02-28", GrossToDate: 30_000_000})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddCertificate(a, pid, PmCertInput{PeriodEnd: "2026-03-31", GrossToDate: 40_000_000}); err == nil {
		t.Fatal("مستخلص ثاني والأول مسودة مر")
	}
	if err := s.ApproveCertificate(a, false, c1); err == nil {
		t.Fatal("اللي أعدّ اعتمد بنفسه")
	}
	if err := s.ApproveCertificate(b, false, c1); err != nil {
		t.Fatal(err)
	}
	d, err := s.Get(pid)
	if err != nil {
		t.Fatal(err)
	}
	// 30م − 5% محتجز (1.5م) − استرداد مقدمة 20% (6م) = 22.5م
	if len(d.Certificates) != 1 || d.Certificates[0].Net != 22_500_000 || d.Certificates[0].BillingID == nil {
		t.Fatalf("cert %+v", d.Certificates)
	}
	if len(d.Billings) != 1 || d.Billings[0].Amount != 22_500_000 || d.Billings[0].Status != "invoiced" {
		t.Fatalf("billing %+v", d.Billings)
	}
	c2, err := s.AddCertificate(a, pid, PmCertInput{PeriodEnd: "2026-03-31", GrossToDate: 25_000_000})
	if err == nil {
		t.Fatal("تراكمي أقل من السابق مر", c2)
	}
	c2, err = s.AddCertificate(a, pid, PmCertInput{PeriodEnd: "2026-03-31", GrossToDate: 50_000_000})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.VoidCertificate(a, c1, "تجربة"); err == nil {
		t.Fatal("إلغاء مستخلص قديم وبعده مستخلص مر")
	}
	if err := s.VoidCertificate(a, c2, "رقم غلط"); err != nil {
		t.Fatal(err)
	}
	// دفعة مستلمة على المستخلص الأول ← ما ينلغى
	if err := s.StepBilling(b, d.Billings[0].ID, PmBillingStep{Action: "pay", PaidAmount: 1000}); err != nil {
		t.Fatal(err)
	}
	if err := s.VoidCertificate(a, c1, "تجربة"); err == nil {
		t.Fatal("إلغاء مستخلص مستلم مر")
	}

	// ═ الباطن ═
	party, err := s.AddParty(a, PmPartyInput{Name: "مقاول تجربة " + a[:6], Trade: "steel"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddParty(a, PmPartyInput{Name: "مقاول تجربة " + a[:6], Trade: "civil"}); err == nil {
		t.Fatal("اسم مكرر بالدليل مر")
	}
	sc, err := s.AddSubcontract(a, pid, PmSubcontractInput{PartyID: party, Title: "الهيكل الحديدي", Value: 20_000_000, RetentionPct: 10, AdvanceAmount: 2_000_000})
	if err != nil {
		t.Fatal(err)
	}
	sc1, err := s.AddCertificate(a, pid, PmCertInput{SubcontractID: &sc, PeriodEnd: "2026-02-28", GrossToDate: 10_000_000, Deductions: 500_000, Note: str("حديد مجهز من عدنا")})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.PayCertificate(a, sc1, 1000); err == nil {
		t.Fatal("صرف مسودة مر")
	}
	if err := s.ApproveCertificate(b, false, sc1); err != nil {
		t.Fatal(err)
	}
	// 10م − 10% (1م) − مقدمة 10% (1م) − 0.5م = 7.5م
	if err := s.PayCertificate(a, sc1, 7_600_000); err == nil {
		t.Fatal("صرف أكثر من الصافي مر")
	}
	if err := s.PayCertificate(a, sc1, 7_500_000); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateSubcontract(a, sc, PmSubcontractInput{PartyID: party, Title: "الهيكل الحديدي", Value: 20_000_000, RetentionPct: 5, AdvanceAmount: 2_000_000, Status: "active"}); err == nil {
		t.Fatal("تغيير المحتجز بعد مستخلص مر")
	}
	if err := s.ReleaseRetention(a, sc, "انتهى الضمان"); err == nil {
		t.Fatal("إطلاق محتجز لعقد شغّال مر")
	}
	if err := s.UpdateSubcontract(a, sc, PmSubcontractInput{PartyID: party, Title: "الهيكل الحديدي", Value: 20_000_000, RetentionPct: 10, AdvanceAmount: 2_000_000, Status: "completed"}); err != nil {
		t.Fatal(err)
	}
	if err := s.ReleaseRetention(a, sc, "انتهى الضمان بلا عيوب"); err != nil {
		t.Fatal(err)
	}
	if err := s.ReleaseRetention(a, sc, "مرة ثانية"); err == nil {
		t.Fatal("إطلاق مرتين مر")
	}
	d, _ = s.Get(pid)
	var subCost float64
	for _, c := range d.Costs {
		if c.Category == "subcontract" && c.VoidedAt == nil {
			subCost += c.Amount
		}
	}
	if subCost != 8_500_000 { // 7.5م صرف + 1م محتجز
		t.Fatalf("كلفة الباطن %v", subCost)
	}
	if d.Subcontracts[0].RetentionHeld != 0 || d.Subcontracts[0].Paid != 7_500_000 {
		t.Fatalf("sub %+v", d.Subcontracts[0])
	}

	// ═ الضمانات ═
	if _, err := s.AddBond(a, pid, PmBondInput{Direction: "given", Kind: "performance", Issuer: "مصرف", Amount: 5_000_000, ExpiresOn: ""}); err == nil {
		t.Fatal("ضمان بلا انتهاء مر")
	}
	bd, err := s.AddBond(a, pid, PmBondInput{Direction: "given", Kind: "performance", Issuer: "مصرف تجربة", Amount: 5_000_000, ExpiresOn: "2026-03-15"})
	if err != nil {
		t.Fatal(err)
	}
	d, _ = s.Get(pid)
	found := false
	for _, al := range d.Metrics.Alerts {
		if al.Level == "warn" && len(al.Text) > 0 && d.Bonds[0].DaysLeft == 14 {
			found = true
		}
	}
	if !found {
		t.Fatalf("ماكو تنبيه ضمان: %+v %+v", d.Metrics.Alerts, d.Bonds)
	}
	if err := s.ReleaseBond(a, bd, "انتهى العقد"); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateBond(a, bd, PmBondInput{Direction: "given", Kind: "performance", Issuer: "مصرف تجربة", Amount: 5_000_000, ExpiresOn: "2027-01-01"}); err == nil {
		t.Fatal("تعديل ضمان مسترجع مر")
	}
}
