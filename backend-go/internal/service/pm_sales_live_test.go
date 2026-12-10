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

// 🏘️ (12-10) بيع الوحدات: حجز واحد وبيع واحد لكل وحدة، والحجز ينتهي وحده، والعربون ينحسب من أول قسط،
// ومجموع الأقساط = السعر، والقسط المربوط بمرحلة يستحق لمن المرحلة توصل 100%، والقبض ما يزيد على القسط.
func TestPmSalesLive(t *testing.T) {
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
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'مدير مبيعات', $2, 'ADMIN', 'ACTIVE')`, a, "ps_"+a[:6])
	// تنظيف بـdefer مو t.Cleanup: Cleanup يشتغل بعد defer db.Close() فكان يفشل بصمت ويخلي بقايا
	defer func() {
		q := `(SELECT id FROM "PmProject" WHERE "createdById" = $1)`
		units := `(SELECT id FROM "PmSaleUnit" WHERE "projectId" IN ` + q + `)`
		sales := `(SELECT id FROM "PmSale" WHERE "unitId" IN ` + units + `)`
		db.Exec(`DELETE FROM "PmSaleReceipt" WHERE "installmentId" IN (SELECT id FROM "PmSaleInstallment" WHERE "saleId" IN `+sales+`)`, a) //nolint:errcheck
		db.Exec(`DELETE FROM "PmSaleInstallment" WHERE "saleId" IN `+sales, a)                                                              //nolint:errcheck
		db.Exec(`DELETE FROM "PmSaleTransfer" WHERE "saleId" IN `+sales, a)                                                                 //nolint:errcheck
		db.Exec(`UPDATE "PmSale" SET "brokerCostId" = NULL, "brokerPaidAt" = NULL WHERE "unitId" IN `+units, a)                             //nolint:errcheck
		db.Exec(`DELETE FROM "PmCost" WHERE "projectId" IN `+q, a)                                                                          //nolint:errcheck
		db.Exec(`DELETE FROM "PmSale" WHERE "unitId" IN `+units, a)                                                                         //nolint:errcheck
		db.Exec(`DELETE FROM "PmReservation" WHERE "unitId" IN `+units, a)                                                                  //nolint:errcheck
		for _, tb := range []string{"PmSaleUnit", "PmEvent", "PmTask"} {
			db.Exec(`DELETE FROM "`+tb+`" WHERE "projectId" IN `+q, a) //nolint:errcheck
		}
		db.Exec(`DELETE FROM "PmProject" WHERE "createdById" = $1`, a) //nolint:errcheck
		db.Exec(`DELETE FROM "Employee" WHERE id = $1`, a)             //nolint:errcheck
	}()
	s := NewPmService(db)
	now := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	str := func(v string) *string { return &v }

	pid, err := s.CreateProject(a, PmProjectInput{Name: "مجمع تجربة للبيع", Kind: "real_estate", Status: "active", ClientName: "الشركة نفسها",
		ContractValue: 1_000_000_000, StartDate: str("2026-01-01"), EndDate: str("2027-06-30")})
	if err != nil {
		t.Fatal(err)
	}
	task, err := s.AddTask(a, pid, PmTaskInput{Code: "S1", Name: "الهيكل", Weight: 40, PlannedStart: "2026-01-01", PlannedEnd: "2026-06-30", Progress: 50})
	if err != nil {
		t.Fatal(err)
	}
	u1, err := s.AddSaleUnit(a, pid, PmSaleUnitInput{Code: "A-101", Kind: "apartment", BasePrice: 120_000_000})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddSaleUnit(a, pid, PmSaleUnitInput{Code: "A-101", Kind: "apartment", BasePrice: 1}); err == nil {
		t.Fatal("رقم وحدة مكرر مر")
	}

	// ═ الحجز ═
	r1, err := s.Reserve(a, u1, PmReserveInput{BuyerName: "مشتري تجربة", Deposit: 5_000_000, ExpiresOn: "2026-03-10"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Reserve(a, u1, PmReserveInput{BuyerName: "ثاني", Deposit: 1, ExpiresOn: "2026-03-10"}); err == nil {
		t.Fatal("حجزين على وحدة وحدة مروا")
	}
	// بعد ما ينتهي يرجع متاح ويتحجز لغيره
	now = time.Date(2026, 3, 11, 9, 0, 0, 0, time.UTC)
	d, err := s.Sales(pid)
	if err != nil {
		t.Fatal(err)
	}
	if d.Units[0].Status != "available" {
		t.Fatalf("الحجز المنتهي بقى: %s", d.Units[0].Status)
	}
	if _, err := s.Reserve(a, u1, PmReserveInput{BuyerName: "حاجز ثاني", Deposit: 2_000_000, ExpiresOn: "2026-03-20"}); err != nil {
		t.Fatal(err)
	}
	var st string
	db.Get(&st, `SELECT status FROM "PmReservation" WHERE id=$1`, r1) //nolint:errcheck
	if st != "expired" {
		t.Fatalf("الحجز القديم %s", st)
	}

	// ═ البيع ═
	plan := []PmPlanRow{
		{Label: "دفعة أولى", DueKind: "date", DueDate: str("2026-03-11"), Amount: 30_000_000},
		{Label: "عند إكمال الهيكل", DueKind: "milestone", TaskID: &task, Amount: 50_000_000},
		{Label: "عند الاستلام", DueKind: "date", DueDate: str("2026-12-31"), Amount: 40_000_000},
	}
	bad := append([]PmPlanRow{}, plan...)
	bad[2].Amount = 1
	if _, err := s.CreateSale(a, u1, PmSaleInput{BuyerName: "حاجز ثاني", Price: 120_000_000, SaleDate: "2026-03-11", Plan: bad}); err == nil {
		t.Fatal("أقساط مجموعها مو السعر مرت")
	}
	if _, err := s.CreateSale(a, u1, PmSaleInput{BuyerName: "حاجز ثاني", Price: 120_000_000, SaleDate: "2026-03-11", BrokerPct: 2, Plan: plan}); err == nil {
		t.Fatal("عمولة بلا وسيط مرت")
	}
	sid, err := s.CreateSale(a, u1, PmSaleInput{BuyerName: "حاجز ثاني", Price: 120_000_000, SaleDate: "2026-03-11", BrokerName: str("وسيط"), BrokerPct: 1, Plan: plan})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Reserve(a, u1, PmReserveInput{BuyerName: "ثالث", Deposit: 1, ExpiresOn: "2026-03-20"}); err == nil {
		t.Fatal("حجز وحدة مبيوعة مر")
	}
	d, _ = s.Sales(pid)
	sl := d.Sales[0]
	if sl.ID != sid || sl.Collected != 2_000_000 || sl.Installments[0].Paid != 2_000_000 {
		t.Fatalf("العربون ما انحسب: %+v", sl)
	}
	if sl.Installments[1].DueDate != nil {
		t.Fatal("قسط المرحلة استحق قبل الإكمال")
	}
	if d.Totals["commission"] != 1_200_000 || d.Units[0].Status != "sold" {
		t.Fatalf("totals %+v", d.Totals)
	}

	// ═ القبض ═
	if _, err := s.PayInstallment(a, sl.Installments[0].ID, PmReceiptInput{Amount: 28_000_001, PaidOn: "2026-03-11"}); err == nil {
		t.Fatal("قبض أكثر من القسط مر")
	}
	rc, err := s.PayInstallment(a, sl.Installments[0].ID, PmReceiptInput{Amount: 28_000_000, PaidOn: "2026-03-11", Method: "transfer"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.VoidReceipt(a, rc, "غلط"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PayInstallment(a, sl.Installments[0].ID, PmReceiptInput{Amount: 28_000_000, PaidOn: "2026-03-11"}); err != nil {
		t.Fatal("بعد إلغاء السند ما رجع الباقي:", err)
	}

	// ═ المرحلة تكمل ← القسط يستحق ويتأخر ═
	if err := s.UpdateTask(a, task, PmTaskInput{Code: "S1", Name: "الهيكل", Weight: 40, PlannedStart: "2026-01-01", PlannedEnd: "2026-06-30",
		ActualStart: str("2026-01-05"), ActualEnd: str("2026-03-05"), Progress: 100}); err != nil {
		t.Fatal(err)
	}
	d, _ = s.Sales(pid)
	m := d.Sales[0].Installments[1]
	if m.DueDate == nil || *m.DueDate != "2026-03-05" || m.LateDays != 6 || d.Sales[0].Overdue != 50_000_000 {
		t.Fatalf("قسط المرحلة: %+v overdue %v", m, d.Sales[0].Overdue)
	}
	ov, err := s.SalesOverview()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range ov {
		if r.ProjectID == pid {
			found = r.Sold == 1 && r.Collected == 30_000_000 && r.Overdue == 50_000_000
		}
	}
	if !found {
		t.Fatalf("overview %+v", ov)
	}

	// ═ عمولة الوسيط: تستحق لمن المقبوض يوصل 30% ═
	if err := s.PayCommission(a, sid); err == nil {
		t.Fatal("عمولة انصرفت قبل ما يوصل التحصيل نسبتها")
	}
	if _, err := s.PayInstallment(a, m.ID, PmReceiptInput{Amount: 20_000_000, PaidOn: "2026-03-11"}); err != nil {
		t.Fatal(err)
	}
	if err := s.PayCommission(a, sid); err != nil {
		t.Fatal(err)
	}
	if err := s.PayCommission(a, sid); err == nil {
		t.Fatal("العمولة انصرفت مرتين")
	}
	var cost float64
	db.Get(&cost, `SELECT amount::float8 FROM "PmCost" WHERE "projectId"=$1 AND category='other'`, pid) //nolint:errcheck
	if cost != 1_200_000 {
		t.Fatalf("كلفة العمولة %v", cost)
	}
	// ═ التنازل ═
	if err := s.TransferSale(a, sid, PmTransferInput{ToName: "مشتري تجربة جديد", Fee: 1_000_000, On: "2026-03-10"}); err == nil {
		t.Fatal("تنازل قبل تاريخ البيع مر")
	}
	if err := s.TransferSale(a, sid, PmTransferInput{ToName: "مشتري تجربة جديد", Fee: 1_000_000, On: "2026-03-11"}); err != nil {
		t.Fatal(err)
	}
	d, _ = s.Sales(pid)
	if d.Sales[0].BuyerName != "مشتري تجربة جديد" || len(d.Sales[0].Transfers) != 1 || d.Sales[0].Transfers[0].FromName != "حاجز ثاني" || d.Sales[0].BrokerPaidAt == nil {
		t.Fatalf("التنازل %+v", d.Sales[0])
	}
	due, err := s.SalesDue()
	if err != nil {
		t.Fatal(err)
	}
	ok := false
	for _, r := range due {
		ok = ok || (r.SaleCode == d.Sales[0].Code && r.Left == 30_000_000 && r.LateDays == 6)
	}
	if !ok {
		t.Fatalf("قسط المرحلة المتأخر ما طلع بالتذكير %+v", due)
	}

	// ═ الفسخ والتسليم ═
	if err := s.CancelSale(a, sid, "x"); err == nil {
		t.Fatal("فسخ بلا سبب مر")
	}
	if err := s.DeliverSale(a, sid, "2026-03-11", "سُلّمت بلا نواقص"); err != nil {
		t.Fatal(err)
	}
	if err := s.CancelSale(a, sid, "المشتري انسحب"); err == nil {
		t.Fatal("فسخ وحدة مسلّمة مر")
	}
	if err := s.ArchiveSaleUnit(a, u1, "تجربة"); err == nil {
		t.Fatal("أرشفة وحدة مبيوعة مرت")
	}
}
