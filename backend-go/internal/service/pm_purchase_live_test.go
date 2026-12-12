package service

import (
	"os"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
	"staffmange-api/internal/repository"
)

// TestPmPurchaseLive أوامر الشراء: التحقق، والربط بنقص طلب مواد، والاستلام على دفعات بحركات «استلام»
// بسعر الأمر (فيتغير متوسط الكلفة اللي ينصرف بيه للمشاريع)، والإغلاق التلقائي، وإلغاء الاستلام بتسوية
// (والحارس يمنعه بعد الصرف)، والإلغاء والإغلاق اليدوي، والإنذار، وحماية القاعدة.
func TestPmPurchaseLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("بلا DATABASE_URL")
	}
	db := sqlx.MustConnect("postgres", url)
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	a := "po32_e"
	cleanup := func() {
		db.Exec(`DELETE FROM "PmPurchaseReceiptLine" WHERE "lineId" IN (SELECT id FROM "PmPurchaseOrderLine" WHERE "productId" LIKE 'po32_%')`) //nolint:errcheck
		db.Exec(`DELETE FROM "PmPurchaseReceipt" WHERE "createdById"=$1`, a)                                                                    //nolint:errcheck
		db.Exec(`DELETE FROM "PmPurchaseOrderLine" WHERE "productId" LIKE 'po32_%'`)                                                            //nolint:errcheck
		db.Exec(`DELETE FROM "PmPurchaseOrder" WHERE "createdById"=$1`, a)                                                                      //nolint:errcheck
		db.Exec(`DELETE FROM "PmMaterialIssueLine" WHERE "lineId" IN (SELECT id FROM "PmMaterialRequestLine" WHERE "productId" LIKE 'po32_%')`) //nolint:errcheck
		db.Exec(`DELETE FROM "PmMaterialIssue" WHERE "createdById"=$1`, a)                                                                      //nolint:errcheck
		db.Exec(`DELETE FROM "PmMaterialRequestLine" WHERE "productId" LIKE 'po32_%'`)                                                          //nolint:errcheck
		db.Exec(`DELETE FROM "PmMaterialRequest" WHERE "createdById"=$1`, a)                                                                    //nolint:errcheck
		db.Exec(`ALTER TABLE "StockMove" DISABLE TRIGGER stock_move_guard`)                                                                     //nolint:errcheck
		db.Exec(`ALTER TABLE "StockLocation" DISABLE TRIGGER stock_location_guard`)                                                             //nolint:errcheck
		db.Exec(`DELETE FROM "StockMove" WHERE "productId" LIKE 'po32_%'`)                                                                      //nolint:errcheck
		db.Exec(`DELETE FROM "StockLocation" WHERE name LIKE 'po32 %'`)                                                                         //nolint:errcheck
		db.Exec(`ALTER TABLE "StockMove" ENABLE TRIGGER stock_move_guard`)                                                                      //nolint:errcheck
		db.Exec(`ALTER TABLE "StockLocation" ENABLE TRIGGER stock_location_guard`)                                                              //nolint:errcheck
		db.Exec(`DELETE FROM "PmCost" WHERE "createdById"=$1`, a)                                                                               //nolint:errcheck
		db.Exec(`DELETE FROM "PmEvent" WHERE "actorId"=$1`, a)                                                                                  //nolint:errcheck
		db.Exec(`DELETE FROM "PmProject" WHERE "createdById"=$1`, a)                                                                            //nolint:errcheck
		db.Exec(`DELETE FROM "PmParty" WHERE "createdById"=$1`, a)                                                                              //nolint:errcheck
		db.Exec(`DELETE FROM "Product" WHERE id LIKE 'po32_%'`)                                                                                 //nolint:errcheck
		db.Exec(`DELETE FROM "Employee" WHERE id=$1`, a)                                                                                        //nolint:errcheck
	}
	cleanup()
	t.Cleanup(func() { cleanup(); db.Close() })

	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'مسؤول مشتريات', 'po32_e', 'ADMIN', 'ACTIVE')`, a)
	db.MustExec(`INSERT INTO "Product" (id, name, unit) VALUES ('po32_inv', 'po32 إنفرتر 10 ك.و', 'قطعة'), ('po32_pan', 'po32 لوح 600 واط', 'قطعة')`)
	var sup, old string
	db.Get(&sup, `INSERT INTO "PmParty" (name, trade, "createdById") VALUES ('po32 مورد الطاقة', 'supplier', $1) RETURNING id`, a)                                                                 //nolint:errcheck
	db.Get(&old, `INSERT INTO "PmParty" (name, trade, "createdById", "archivedAt", "archivedById", "archiveReason") VALUES ('po32 مورد قديم', 'supplier', $1, now(), $1, 'توقف') RETURNING id`, a) //nolint:errcheck
	st := NewStockService(db, repository.NewNotificationRepository(db))
	loc, err := st.CreateLocation("po32 الرئيسي", a)
	if err != nil {
		t.Fatal(err)
	}
	s := NewPmService(db)
	day := func(n int) string { return s.Today().AddDate(0, 0, n).Format("2006-01-02") }
	str := func(v string) *string { return &v }
	pid, err := s.CreateProject(a, PmProjectInput{Name: "مشروع أوامر شراء", Kind: "solar", Status: "tender", ClientName: "زبون"})
	if err != nil {
		t.Fatal(err)
	}
	// طلب مواد ما يكفيه المخزن.
	mr, err := s.AddMaterialRequest(a, pid, PmMaterialRequestInput{NeededBy: day(10), Lines: []PmMaterialLineInput{{ProductID: "po32_inv", Qty: 3}, {ProductID: "po32_pan", Qty: 20}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DecideMaterialRequest(a, mr, PmMaterialDecision{Decision: "approved"}); err != nil {
		t.Fatal(err)
	}

	P := func(p string, q, price float64) PmPOLineInput {
		return PmPOLineInput{ProductID: p, Qty: q, UnitPrice: price}
	}
	ok := PmPurchaseOrderInput{PartyID: sup, RequestID: &mr, LocationID: loc, OrderedOn: day(-3), ExpectedOn: str(day(2)), Lines: []PmPOLineInput{P("po32_inv", 3, 1500000), P("po32_pan", 20, 140000)}}
	other := "x"
	for _, bad := range []func(PmPurchaseOrderInput) PmPurchaseOrderInput{
		func(x PmPurchaseOrderInput) PmPurchaseOrderInput { x.PartyID = ""; return x },
		func(x PmPurchaseOrderInput) PmPurchaseOrderInput { x.PartyID = old; return x },
		func(x PmPurchaseOrderInput) PmPurchaseOrderInput { x.LocationID = ""; return x },
		func(x PmPurchaseOrderInput) PmPurchaseOrderInput { x.OrderedOn = day(1); return x },
		func(x PmPurchaseOrderInput) PmPurchaseOrderInput { x.ExpectedOn = str(day(-4)); return x },
		func(x PmPurchaseOrderInput) PmPurchaseOrderInput { x.Lines = nil; return x },
		func(x PmPurchaseOrderInput) PmPurchaseOrderInput {
			x.Lines = []PmPOLineInput{P("po32_inv", 1, 10.5)}
			return x
		},
		func(x PmPurchaseOrderInput) PmPurchaseOrderInput {
			x.Lines = []PmPOLineInput{P("po32_inv", 1, 1), P("po32_inv", 2, 1)}
			return x
		},
		func(x PmPurchaseOrderInput) PmPurchaseOrderInput { x.ProjectID = &other; return x },
	} {
		if _, err := s.AddPurchaseOrder(a, bad(ok)); err == nil {
			t.Fatalf("أمر غلط مر %+v", bad(ok))
		}
	}
	po, err := s.AddPurchaseOrder(a, ok)
	if err != nil {
		t.Fatal(err)
	}
	stockPO, err := s.AddPurchaseOrder(a, PmPurchaseOrderInput{PartyID: sup, LocationID: loc, OrderedOn: day(-20), ExpectedOn: str(day(-5)), Lines: []PmPOLineInput{P("po32_pan", 10, 150000)}})
	if err != nil {
		t.Fatal(err)
	}
	find := func(list *PmPurchaseOrders, id string) PmPurchaseOrder {
		for _, o := range list.Orders {
			if o.ID == id {
				return o
			}
		}
		t.Fatalf("الأمر %s مو موجود", id)
		return PmPurchaseOrder{}
	}
	all, err := s.PurchaseOrders("")
	if err != nil {
		t.Fatal(err)
	}
	O := find(all, po)
	if O.ProjectID == nil || *O.ProjectID != pid || O.RequestCode == nil || *O.RequestCode != "MR-001" || O.Total != 3*1500000+20*140000 || O.Received != 0 {
		t.Fatalf("الأمر غلط %+v", O)
	}
	if S := find(all, stockPO); S.ProjectID != nil || S.LateDays == nil || *S.LateDays != 5 {
		t.Fatalf("أمر المخزن المتأخر غلط %+v", S)
	}
	proj, _ := s.PurchaseOrders(pid)
	if len(proj.Orders) != 1 || proj.Orders[0].ID != po {
		t.Fatalf("أوامر المشروع %+v", proj.Orders)
	}
	if !strings.HasPrefix(O.Code, "PO-") || O.Code == find(all, stockPO).Code {
		t.Fatalf("الترقيم %s", O.Code)
	}

	// الاستلام.
	type rl = struct {
		LineID string  `json:"lineId"`
		Qty    float64 `json:"qty"`
	}
	line := func(o PmPurchaseOrder, p string) string {
		for _, l := range o.Lines {
			if l.ProductID == p {
				return l.ID
			}
		}
		t.Fatalf("سطر %s", p)
		return ""
	}
	inv, pan := line(O, "po32_inv"), line(O, "po32_pan")
	rec := func(on string, lines ...rl) PmPOReceiveInput { return PmPOReceiveInput{ReceivedOn: on, Lines: lines} }
	for _, bad := range []PmPOReceiveInput{rec(day(1), rl{inv, 1}), rec(day(-4), rl{inv, 1}), rec(day(0), rl{inv, 4}), rec(day(0)), rec(day(0), rl{"x", 1})} {
		if _, err := s.ReceivePurchase(a, po, bad); err == nil {
			t.Fatalf("استلام غلط مر %+v", bad)
		}
	}
	r1, err := s.ReceivePurchase(a, po, rec(day(-1), rl{inv, 2}, rl{pan, 20}))
	if err != nil {
		t.Fatal(err)
	}
	var bal float64
	db.Get(&bal, `SELECT COALESCE(sum(qty),0) FROM "StockMove" WHERE "productId"='po32_pan'`) //nolint:errcheck
	if bal != 20 {
		t.Fatalf("رصيد الألواح %v", bal)
	}
	// الصرف بعد الاستلام ياخذ كلفة الأمر.
	m := func() PmMaterialRequest {
		out, _ := s.MaterialRequests(pid)
		return out.Requests[0]
	}()
	var mpan string
	for _, l := range m.Lines {
		if l.ProductID == "po32_pan" {
			mpan = l.ID
		}
	}
	iss, err := s.IssueMaterials(a, mr, PmMaterialIssueInput{LocationID: loc, IssuedOn: day(0), Lines: []struct {
		LineID string  `json:"lineId"`
		Qty    float64 `json:"qty"`
	}{{mpan, 5}}})
	if err != nil {
		t.Fatal(err)
	}
	var cost float64
	db.Get(&cost, `SELECT c.amount FROM "PmCost" c JOIN "PmMaterialIssue" mi ON mi."costId"=c.id WHERE mi.id=$1`, iss) //nolint:errcheck
	if cost != 5*140000 {
		t.Fatalf("كلفة الصرف من سعر الأمر %v", cost)
	}
	// إلغاء استلام انصرف منه = الحارس يمنع.
	if err := s.VoidPurchaseReceipt(a, r1, "غلط بالعدد"); err == nil || !strings.Contains(err.Error(), "انصرف") {
		t.Fatalf("إلغاء استلام انصرف منه مر: %v", err)
	}
	if err := s.VoidMaterialIssue(a, iss, "رجعت للمخزن"); err != nil {
		t.Fatal(err)
	}
	if err := s.VoidPurchaseReceipt(a, r1, "ص"); err == nil {
		t.Fatal("إلغاء بلا سبب مر")
	}
	if err := s.VoidPurchaseReceipt(a, r1, "المورد رجّع الشحنة"); err != nil {
		t.Fatal(err)
	}
	db.Get(&bal, `SELECT COALESCE(sum(qty),0) FROM "StockMove" WHERE "productId"='po32_pan'`) //nolint:errcheck
	if bal != 0 {
		t.Fatalf("رصيد الألواح بعد الإلغاء %v", bal)
	}
	// استلام كامل = إغلاق تلقائي، وإلغاء الاستلام يرجّعه قائماً.
	r2, err := s.ReceivePurchase(a, po, rec(day(0), rl{inv, 3}, rl{pan, 20}))
	if err != nil {
		t.Fatal(err)
	}
	all, _ = s.PurchaseOrders("")
	if O = find(all, po); O.Status != "closed" || O.CloseNote != nil || O.Received != O.Total {
		t.Fatalf("لازم ينغلق تلقائياً %+v", O)
	}
	if err := s.VoidPurchaseReceipt(a, r2, "دخل بالموقع الغلط"); err != nil {
		t.Fatal(err)
	}
	all, _ = s.PurchaseOrders("")
	if O = find(all, po); O.Status != "ordered" || O.Received != 0 || len(O.Receipts) != 2 {
		t.Fatalf("بعد الإلغاء لازم يرجع قائماً %+v", O)
	}
	if err := s.ClosePurchaseOrder(a, po, "الباقي ما راح يوصل"); err == nil {
		t.Fatal("إغلاق بلا استلام مر")
	}
	if _, err := s.ReceivePurchase(a, po, rec(day(0), rl{inv, 1})); err != nil {
		t.Fatal(err)
	}
	if err := s.CancelPurchaseOrder(a, po, "انلغى"); err == nil {
		t.Fatal("إلغاء أمر انستلم منه مر")
	}
	if err := s.ClosePurchaseOrder(a, po, "المورد ما عنده الباقي"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReceivePurchase(a, po, rec(day(0), rl{inv, 1})); err == nil {
		t.Fatal("استلام لأمر مغلق مر")
	}
	if err := s.CancelPurchaseOrder(a, stockPO, "انطلب من مورد ثاني"); err != nil {
		t.Fatal(err)
	}

	// الإنذار بلوحة المشروع.
	po3, _ := s.AddPurchaseOrder(a, PmPurchaseOrderInput{PartyID: sup, ProjectID: &pid, LocationID: loc, OrderedOn: day(-9), ExpectedOn: str(day(-1)), Lines: []PmPOLineInput{P("po32_inv", 1, 1500000)}})
	al, err := purchaseAlerts(db, pid, s.Today())
	if err != nil || len(al) != 1 || !strings.Contains(al[0].Text, "1 أمر شراء") {
		t.Fatalf("الإنذار %+v %v", al, err)
	}
	all, _ = s.PurchaseOrders("")
	if all.Summary.Open < 1 || all.Summary.Late < 1 || all.Summary.Pending < 1500000 {
		t.Fatalf("الملخص %+v", all.Summary)
	}
	var n int
	db.Get(&n, `SELECT count(*) FROM "PmEvent" WHERE "projectId"=$1 AND action LIKE 'purchase.%'`, pid) //nolint:errcheck
	if n != 8 {
		t.Fatalf("أحداث المشروع %d", n)
	}

	// القاعدة تحمي نفسها.
	if _, err := db.Exec(`UPDATE "PmPurchaseOrder" SET status='cancelled', "closedAt"=now(), "closedById"=$2 WHERE id=$1`, po3, a); err == nil {
		t.Fatal("القاعدة قبلت إلغاء بلا سبب")
	}
	if _, err := db.Exec(`UPDATE "PmPurchaseOrder" SET "expectedOn"="orderedOn" - 1 WHERE id=$1`, po3); err == nil {
		t.Fatal("القاعدة قبلت موعد وصول قبل الأمر")
	}
	if _, err := db.Exec(`INSERT INTO "PmPurchaseOrderLine" ("orderId", "productId", qty, "unitPrice") VALUES ($1, 'po32_pan', 1, -5)`, po3); err == nil {
		t.Fatal("القاعدة قبلت سعراً سالباً")
	}
}
