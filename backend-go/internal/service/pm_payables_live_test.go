package service

import (
	"os"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
	"staffmange-api/internal/repository"
)

// TestPmPayablesLive فواتير الموردين ودفعاتهم: التحقق، ومطابقة أمر الشراء ويا المستلم، ومنع تكرار
// رقم فاتورة المورد، والدفع الجزئي بحدود الباقي، والكلفة على المشروع ويا الدفعة وإلغاؤها ويا إلغائها،
// ومنع إلغاء فاتورة عليها دفعات، والأعمار والملخص، والإنذار، والتدفق النقدي المتوقع.
func TestPmPayablesLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("بلا DATABASE_URL")
	}
	db := sqlx.MustConnect("postgres", url)
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	a := "si38_e"
	cleanup := func() {
		db.Exec(`DELETE FROM "PmSupplierPayment" WHERE "createdById"=$1`, a)                                                                    //nolint:errcheck
		db.Exec(`DELETE FROM "PmSupplierInvoice" WHERE "createdById"=$1`, a)                                                                    //nolint:errcheck
		db.Exec(`DELETE FROM "PmPurchaseReceiptLine" WHERE "lineId" IN (SELECT id FROM "PmPurchaseOrderLine" WHERE "productId" LIKE 'si38_%')`) //nolint:errcheck
		db.Exec(`DELETE FROM "PmPurchaseReceipt" WHERE "createdById"=$1`, a)                                                                    //nolint:errcheck
		db.Exec(`DELETE FROM "PmPurchaseOrderLine" WHERE "productId" LIKE 'si38_%'`)                                                            //nolint:errcheck
		db.Exec(`DELETE FROM "PmPurchaseOrder" WHERE "createdById"=$1`, a)                                                                      //nolint:errcheck
		db.Exec(`ALTER TABLE "StockMove" DISABLE TRIGGER stock_move_guard`)                                                                     //nolint:errcheck
		db.Exec(`ALTER TABLE "StockLocation" DISABLE TRIGGER stock_location_guard`)                                                             //nolint:errcheck
		db.Exec(`DELETE FROM "StockMove" WHERE "productId" LIKE 'si38_%'`)                                                                      //nolint:errcheck
		db.Exec(`DELETE FROM "StockLocation" WHERE name LIKE 'si38 %'`)                                                                         //nolint:errcheck
		db.Exec(`ALTER TABLE "StockMove" ENABLE TRIGGER stock_move_guard`)                                                                      //nolint:errcheck
		db.Exec(`ALTER TABLE "StockLocation" ENABLE TRIGGER stock_location_guard`)                                                              //nolint:errcheck
		db.Exec(`DELETE FROM "PmCost" WHERE "createdById"=$1`, a)                                                                               //nolint:errcheck
		db.Exec(`DELETE FROM "PmEvent" WHERE "actorId"=$1`, a)                                                                                  //nolint:errcheck
		db.Exec(`DELETE FROM "PmProject" WHERE "createdById"=$1`, a)                                                                            //nolint:errcheck
		db.Exec(`DELETE FROM "PmParty" WHERE "createdById"=$1`, a)                                                                              //nolint:errcheck
		db.Exec(`DELETE FROM "Product" WHERE id LIKE 'si38_%'`)                                                                                 //nolint:errcheck
		db.Exec(`DELETE FROM "Employee" WHERE id=$1`, a)                                                                                        //nolint:errcheck
	}
	cleanup()
	t.Cleanup(func() { cleanup(); db.Close() })

	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'محاسب مشاريع', 'si38_e', 'ADMIN', 'ACTIVE')`, a)
	db.MustExec(`INSERT INTO "Product" (id, name, unit) VALUES ('si38_inv', 'si38 إنفرتر', 'قطعة')`)
	var sup, trans, old string
	db.Get(&sup, `INSERT INTO "PmParty" (name, trade, "createdById") VALUES ('si38 مورد الطاقة', 'supplier', $1) RETURNING id`, a)                                                                 //nolint:errcheck
	db.Get(&trans, `INSERT INTO "PmParty" (name, trade, "createdById") VALUES ('si38 شركة النقل', 'other', $1) RETURNING id`, a)                                                                   //nolint:errcheck
	db.Get(&old, `INSERT INTO "PmParty" (name, trade, "createdById", "archivedAt", "archivedById", "archiveReason") VALUES ('si38 مورد قديم', 'supplier', $1, now(), $1, 'توقف') RETURNING id`, a) //nolint:errcheck
	st := NewStockService(db, repository.NewNotificationRepository(db))
	loc, err := st.CreateLocation("si38 الرئيسي", a)
	if err != nil {
		t.Fatal(err)
	}
	s := NewPmService(db)
	day := func(n int) string { return s.Today().AddDate(0, 0, n).Format("2006-01-02") }
	str := func(v string) *string { return &v }
	pid, err := s.CreateProject(a, PmProjectInput{Name: "مشروع فواتير موردين", Kind: "solar", Status: "active", ClientName: "زبون", StartDate: str(day(-90)), EndDate: str(day(90))})
	if err != nil {
		t.Fatal(err)
	}
	user := func(err error, want string) {
		t.Helper()
		if _, ok := err.(PmUserErr); !ok || !strings.Contains(err.Error(), want) {
			t.Fatalf("أردنا خطأ «%s»، طلع: %v", want, err)
		}
	}
	add := func(in PmSupplierInvoiceInput) (string, error) { return s.AddSupplierInvoice(a, in) }

	// أمر شراء 3 إنفرتر × 1,500,000 — ينستلم منه 2.
	po, err := s.AddPurchaseOrder(a, PmPurchaseOrderInput{PartyID: sup, ProjectID: &pid, LocationID: loc, OrderedOn: day(-20), Lines: []PmPOLineInput{{ProductID: "si38_inv", Qty: 3, UnitPrice: 1500000}}})
	if err != nil {
		t.Fatal(err)
	}
	pos, _ := s.PurchaseOrders(pid)
	line := pos.Orders[0].Lines[0].ID
	if _, err := s.ReceivePurchase(a, po, PmPOReceiveInput{ReceivedOn: day(-10), Lines: []struct {
		LineID string  `json:"lineId"`
		Qty    float64 `json:"qty"`
	}{{line, 2}}}); err != nil {
		t.Fatal(err)
	}

	// ١) التحقق
	tr := "transport"
	base := PmSupplierInvoiceInput{PartyID: trans, InvoiceNo: "T-77", InvoiceDate: day(-45), DueDate: str(day(-40)), ProjectID: &pid, Category: &tr, Description: "نقل الهياكل للموقع", Amount: 600000}
	for _, c := range []struct {
		f    func(PmSupplierInvoiceInput) PmSupplierInvoiceInput
		want string
	}{
		{func(x PmSupplierInvoiceInput) PmSupplierInvoiceInput { x.PartyID = ""; return x }, "اختر المورد"},
		{func(x PmSupplierInvoiceInput) PmSupplierInvoiceInput { x.PartyID = old; return x }, "مؤرشف"},
		{func(x PmSupplierInvoiceInput) PmSupplierInvoiceInput { x.InvoiceNo = " "; return x }, "رقم فاتورة"},
		{func(x PmSupplierInvoiceInput) PmSupplierInvoiceInput { x.InvoiceDate = day(1); return x }, "بالمستقبل"},
		{func(x PmSupplierInvoiceInput) PmSupplierInvoiceInput { x.DueDate = str(day(-50)); return x }, "قبل تاريخ الفاتورة"},
		{func(x PmSupplierInvoiceInput) PmSupplierInvoiceInput { x.Amount = 10.5; return x }, "الدينار الكامل"},
		{func(x PmSupplierInvoiceInput) PmSupplierInvoiceInput { x.Category = nil; return x }, "فئة الكلفة"},
		{func(x PmSupplierInvoiceInput) PmSupplierInvoiceInput { x.PartyID = sup; x.POID = &po; return x }, "ما تاخذ فئة"},
		{func(x PmSupplierInvoiceInput) PmSupplierInvoiceInput { x.POID = &po; x.Category = nil; return x }, "لمورد آخر"},
	} {
		_, err := add(c.f(base))
		user(err, c.want)
	}

	// ٢) أمر الشراء: المفوتر بحدود المستلم (2 × 1,500,000)، والمشروع من الأمر.
	poIn := PmSupplierInvoiceInput{PartyID: sup, InvoiceNo: "inv-100", InvoiceDate: day(-5), DueDate: str(day(25)), POID: &po, Description: "إنفرترين مستلمين", Amount: 3500000}
	_, err = add(poIn)
	user(err, "3,000,000")
	poIn.Amount = 3000000
	siPO, err := add(poIn)
	if err != nil {
		t.Fatal(err)
	}
	poIn.InvoiceNo, poIn.Amount = "INV-100", 1
	_, err = add(poIn)
	user(err, "مسجّلة من قبل")
	poIn.InvoiceNo = "inv-101"
	_, err = add(poIn)
	user(err, "الباقي للفوترة 0")

	// ٣) فاتورة النقل على المشروع: دفع جزئي يكتب كلفة، وبعده الباقي.
	siT, err := add(base)
	if err != nil {
		t.Fatal(err)
	}
	pay := func(id string, in PmSupplierPayInput) (string, error) { return s.PaySupplierInvoice(a, id, in) }
	p1, err := pay(siT, PmSupplierPayInput{PaidOn: day(-30), Amount: 200000, Method: "cash"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = pay(siT, PmSupplierPayInput{PaidOn: day(0), Amount: 500000, Method: "cash"})
	user(err, "أكبر من الباقي")
	_, err = pay(siT, PmSupplierPayInput{PaidOn: day(0), Amount: 100, Method: "cheque"})
	user(err, "رقم الصك")
	_, err = pay(siT, PmSupplierPayInput{PaidOn: day(-46), Amount: 100, Method: "cash"})
	user(err, "قبل تاريخ الفاتورة")
	_, err = pay(siT, PmSupplierPayInput{PaidOn: day(1), Amount: 100, Method: "cash"})
	user(err, "بالمستقبل")
	p2, err := pay(siT, PmSupplierPayInput{PaidOn: day(0), Amount: 400000, Method: "cheque", Reference: str("صك 5521")})
	if err != nil {
		t.Fatal(err)
	}
	_, err = pay(siT, PmSupplierPayInput{PaidOn: day(0), Amount: 1, Method: "cash"})
	user(err, "مدفوعة بالكامل")
	var cost float64
	db.Get(&cost, `SELECT COALESCE(sum(amount),0) FROM "PmCost" WHERE "projectId"=$1 AND "voidedAt" IS NULL AND category='transport'`, pid) //nolint:errcheck
	if cost != 600000 {
		t.Fatalf("كلفة النقل على المشروع لازم تساوي المدفوع: %v", cost)
	}
	user(s.VoidSupplierInvoice(a, siT, "خطأ إدخال"), "عليها دفعات")

	// ٤) إلغاء الدفعة الثانية يلغي كلفتها ويرجّع الباقي.
	user(s.VoidSupplierPayment(a, p2, "x"), "سبب")
	if err := s.VoidSupplierPayment(a, p2, "الصك ارتد"); err != nil {
		t.Fatal(err)
	}
	user(s.VoidSupplierPayment(a, p2, "مرة ثانية"), "ملغاة مسبقاً")
	db.Get(&cost, `SELECT COALESCE(sum(amount),0) FROM "PmCost" WHERE "projectId"=$1 AND "voidedAt" IS NULL AND category='transport'`, pid) //nolint:errcheck
	if cost != 200000 {
		t.Fatalf("إلغاء الدفعة لازم يلغي كلفتها: %v", cost)
	}
	_ = p1

	// ٥) فاتورة عامة للشركة (بلا مشروع).
	if _, err := add(PmSupplierInvoiceInput{PartyID: trans, InvoiceNo: "T-78", InvoiceDate: day(0), Description: "نقل أثاث المكتب", Amount: 150000}); err != nil {
		t.Fatal(err)
	}

	// ٦) الشاشة: الفواتير والأعمار والملخص.
	pp, err := s.Payables(pid, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(pp.Invoices) != 2 || pp.Invoices[0].ID != siT || pp.Invoices[0].Balance != 400000 || pp.Invoices[0].LateDays == nil || *pp.Invoices[0].LateDays != 40 {
		t.Fatalf("فواتير المشروع (المتأخرة أولاً): %+v", pp.Invoices)
	}
	if len(pp.Invoices[0].Payments) != 2 || pp.Invoices[1].POCode == nil || pp.Invoices[1].ProjectID == nil {
		t.Fatalf("الدفعات أو ربط الأمر: %+v", pp.Invoices)
	}
	if pp.Summary.Open != 3400000 || pp.Summary.Overdue != 400000 || pp.Summary.PaidMon < 0 {
		t.Fatalf("الملخص: %+v", pp.Summary)
	}
	var agT *PmPayableAging
	for i := range pp.Aging {
		if pp.Aging[i].PartyID == trans {
			agT = &pp.Aging[i]
		}
	}
	if agT == nil || agT.D60 != 400000 || agT.Total != 400000 || agT.Invoices != 1 {
		t.Fatalf("أعمار شركة النقل بالمشروع: %+v", agT)
	}
	all, err := s.Payables("", trans)
	if err != nil || all.Summary.Open != 550000 {
		t.Fatalf("كل فواتير شركة النقل: %+v %v", all.Summary, err)
	}
	if len(pp.POs) != 0 {
		t.Fatalf("الأمر مفوتر بالكامل: %+v", pp.POs)
	}

	// ٧) الإنذار والتدفق النقدي.
	det, err := s.Get(pid)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, al := range det.Metrics.Alerts {
		if strings.Contains(al.Text, "فاتورة مورد") && al.Level == "danger" {
			found = true
		}
	}
	if !found {
		t.Fatalf("إنذار الفاتورة المتأخرة: %+v", det.Metrics.Alerts)
	}
	cf, err := s.CashFlow(pid)
	if err != nil {
		t.Fatal(err)
	}
	sup400 := false
	for _, it := range cf.Upcoming {
		if it.Source == "supplier" && it.Amount == 400000 && it.LateDays == 40 {
			sup400 = true
		}
	}
	if !sup400 || cf.Totals.PayableNow < 400000 {
		t.Fatalf("التدفق النقدي لازم يطلع باقي فاتورة النقل (وفاتورة الأمر لا): %+v", cf.Upcoming)
	}

	// ٨أ) كشف حساب شركة النقل: رصيد افتتاحي، والدفعة الملغاة ما تطلع، ورصيد جارٍ.
	stmt, err := s.Statement(trans, day(-40), day(0))
	if err != nil {
		t.Fatal(err)
	}
	if stmt.Opening != 600000 || len(stmt.Lines) != 2 || stmt.Lines[0].Kind != "payment" || stmt.Lines[0].Balance != 400000 ||
		stmt.Lines[1].Debit != 150000 || stmt.Closing != 550000 || stmt.Debit != 150000 || stmt.Credit != 200000 {
		t.Fatalf("كشف الحساب: %+v", stmt)
	}
	if _, err := s.Statement(trans, day(0), day(-1)); err == nil {
		t.Fatal("«إلى» قبل «من» لازم ينرفض")
	}
	if _, err := s.Statement("x", "", ""); err != ErrPmNotFound {
		t.Fatalf("طرف مو موجود: %v", err)
	}

	// ٨) إلغاء فاتورة الأمر يفتحه للفوترة من جديد.
	if err := s.VoidSupplierInvoice(a, siPO, "رقم الفاتورة غلط"); err != nil {
		t.Fatal(err)
	}
	poIn.InvoiceNo, poIn.Amount = "inv-100", 3000000
	if _, err := add(poIn); err != nil {
		t.Fatalf("بعد الإلغاء ينسجل نفس الرقم: %v", err)
	}
	var evs int
	db.Get(&evs, `SELECT count(*) FROM "PmEvent" WHERE "projectId"=$1 AND action LIKE 'payable.%'`, pid) //nolint:errcheck
	if evs != 7 {                                                                                        // فاتورتين + دفعتين + إلغاء دفعة + إلغاء فاتورة + إعادتها
		t.Fatalf("أحداث المشروع: %d", evs)
	}
}
