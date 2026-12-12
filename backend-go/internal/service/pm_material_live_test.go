package service

import (
	"math"
	"os"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
	"staffmange-api/internal/repository"
)

// TestPmMaterialLive طلبات المواد: التحقق، وقرار المخزن سطر سطر، والصرف على دفعات من موقع مخزن ويا
// حارس الرصيد، والكلفة على المشروع من متوسط الاستلام أو سعر الجملة، والاستلام، والإغلاق التلقائي،
// وإلغاء الدفعة بإرجاع، والإلغاء والإغلاق اليدوي، والإنذارات، وحماية القاعدة.
func TestPmMaterialLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("بلا DATABASE_URL")
	}
	db := sqlx.MustConnect("postgres", url)
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	var pid string
	cleanup := func() {
		db.Exec(`DELETE FROM "PmMaterialIssueLine" WHERE "lineId" IN (SELECT id FROM "PmMaterialRequestLine" WHERE "productId" LIKE 'mr31_%')`) //nolint:errcheck
		db.Exec(`DELETE FROM "PmMaterialIssue" WHERE "createdById"='mr31_e'`)                                                              //nolint:errcheck
		db.Exec(`DELETE FROM "PmMaterialRequestLine" WHERE "productId" LIKE 'mr31_%'`)                                                    //nolint:errcheck
		db.Exec(`DELETE FROM "PmMaterialRequest" WHERE "createdById"='mr31_e'`)                                                            //nolint:errcheck
		db.Exec(`ALTER TABLE "StockMove" DISABLE TRIGGER stock_move_guard`)                                                                //nolint:errcheck
		db.Exec(`ALTER TABLE "StockLocation" DISABLE TRIGGER stock_location_guard`)                                                        //nolint:errcheck
		db.Exec(`DELETE FROM "StockMove" WHERE "productId" LIKE 'mr31_%'`)                                                                 //nolint:errcheck
		db.Exec(`DELETE FROM "StockLocation" WHERE name LIKE 'mr31 %'`)                                                                    //nolint:errcheck
		db.Exec(`ALTER TABLE "StockMove" ENABLE TRIGGER stock_move_guard`)                                                                 //nolint:errcheck
		db.Exec(`ALTER TABLE "StockLocation" ENABLE TRIGGER stock_location_guard`)                                                         //nolint:errcheck
		db.Exec(`DELETE FROM "PmCost" WHERE "createdById"='mr31_e'`)                                                                       //nolint:errcheck
		db.Exec(`DELETE FROM "PmEvent" WHERE "actorId"='mr31_e'`)                                                                          //nolint:errcheck
		db.Exec(`DELETE FROM "PmProject" WHERE "createdById"='mr31_e'`)                                                                    //nolint:errcheck
		db.Exec(`DELETE FROM "StockMinimum" WHERE "productId" LIKE 'mr31_%'`)                                                              //nolint:errcheck
		db.Exec(`DELETE FROM "Product" WHERE id LIKE 'mr31_%'`)                                                                            //nolint:errcheck
		db.Exec(`DELETE FROM "Employee" WHERE id='mr31_e'`)                                                                                //nolint:errcheck
	}
	cleanup()
	t.Cleanup(func() { cleanup(); db.Close() })

	a := "mr31_e"
	db.MustExec(`INSERT INTO "Employee" (id, name, username, role, status) VALUES ($1, 'أمين مخزن', 'mr31_e', 'ADMIN', 'ACTIVE')`, a)
	db.MustExec(`INSERT INTO "Product" (id, name, unit, "wholesalePrice") VALUES ('mr31_cable', 'mr31 كيبل 4 ملم', 'متر', 900),
		('mr31_brk', 'mr31 قاطع 32 أمبير', 'قطعة', 25000), ('mr31_pipe', 'mr31 أنبوب', 'قطعة', NULL)`)
	st := NewStockService(db, repository.NewNotificationRepository(db))
	locA, err := st.CreateLocation("mr31 الرئيسي", a)
	if err != nil {
		t.Fatal(err)
	}
	locB, _ := st.CreateLocation("mr31 الفرعي", a)
	cost := func(v int64) *int64 { return &v }
	for _, m := range []StockMoveInput{
		{Kind: "receive", ProductID: "mr31_cable", LocationID: locA, Qty: 50, UnitCost: cost(1000)},
		{Kind: "receive", ProductID: "mr31_cable", LocationID: locA, Qty: 30, UnitCost: cost(2000)},
		{Kind: "receive", ProductID: "mr31_brk", LocationID: locA, Qty: 10},
		{Kind: "receive", ProductID: "mr31_pipe", LocationID: locA, Qty: 5},
	} {
		if _, err := st.Move(m, a); err != nil {
			t.Fatal(err)
		}
	}

	s := NewPmService(db)
	day := func(n int) string { return s.Today().AddDate(0, 0, n).Format("2006-01-02") }
	str := func(v string) *string { return &v }
	pid, err = s.CreateProject(a, PmProjectInput{Name: "مشروع طلبات مواد", Kind: "construction", Status: "tender", ClientName: "زبون"})
	if err != nil {
		t.Fatal(err)
	}
	L := func(p string, q float64) PmMaterialLineInput { return PmMaterialLineInput{ProductID: p, Qty: q} }
	for _, bad := range []PmMaterialRequestInput{
		{NeededBy: day(-1), Lines: []PmMaterialLineInput{L("mr31_cable", 1)}},
		{NeededBy: day(3)},
		{NeededBy: day(3), Lines: []PmMaterialLineInput{L("mr31_cable", 1), L("mr31_cable", 2)}},
		{NeededBy: day(3), Lines: []PmMaterialLineInput{L("mr31_cable", 0)}},
		{NeededBy: day(3), Lines: []PmMaterialLineInput{L("mr31_cable", 1.234)}},
		{NeededBy: day(3), Lines: []PmMaterialLineInput{L("mr31_nothing", 1)}},
	} {
		if _, err := s.AddMaterialRequest(a, pid, bad); err == nil {
			t.Fatalf("طلب غلط مر %+v", bad)
		}
	}
	r1, err := s.AddMaterialRequest(a, pid, PmMaterialRequestInput{NeededBy: day(5), Note: str("لأعمال التأسيس"), Lines: []PmMaterialLineInput{L("mr31_cable", 100), L("mr31_brk", 10), L("mr31_pipe", 5)}})
	if err != nil {
		t.Fatal(err)
	}
	get := func(id string) PmMaterialRequest {
		out, err := s.MaterialRequests(pid)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range out.Requests {
			if r.ID == id {
				return r
			}
		}
		t.Fatalf("الطلب %s مو موجود", id)
		return PmMaterialRequest{}
	}
	line := func(r PmMaterialRequest, p string) PmMaterialLine {
		for _, l := range r.Lines {
			if l.ProductID == p {
				return l
			}
		}
		t.Fatalf("السطر %s مو موجود", p)
		return PmMaterialLine{}
	}
	if _, err := s.IssueMaterials(a, r1, PmMaterialIssueInput{LocationID: locA, IssuedOn: day(0)}); err == nil {
		t.Fatal("صرف قبل الموافقة مر")
	}
	if err := s.DecideMaterialRequest(a, r1, PmMaterialDecision{Decision: "rejected"}); err == nil {
		t.Fatal("رفض بلا سبب مر")
	}
	R := get(r1)
	dec := PmMaterialDecision{Decision: "approved", Note: str("الأنبوب يُشترى مباشرة")}
	dec.Lines = append(dec.Lines, struct {
		LineID      string  `json:"lineId"`
		ApprovedQty float64 `json:"approvedQty"`
	}{line(R, "mr31_cable").ID, 60}, struct {
		LineID      string  `json:"lineId"`
		ApprovedQty float64 `json:"approvedQty"`
	}{line(R, "mr31_pipe").ID, 0})
	if err := s.DecideMaterialRequest(a, r1, dec); err != nil {
		t.Fatal(err)
	}
	if err := s.DecideMaterialRequest(a, r1, dec); err == nil {
		t.Fatal("قرار مكرر مر")
	}
	R = get(r1)
	if R.Status != "approved" || *line(R, "mr31_cable").ApprovedQty != 60 || *line(R, "mr31_brk").ApprovedQty != 10 || *line(R, "mr31_pipe").ApprovedQty != 0 || R.Remaining != 70 {
		t.Fatalf("الموافقة غلط %+v", R)
	}
	if line(R, "mr31_cable").Stock != 80 {
		t.Fatalf("الرصيد بالسطر %v", line(R, "mr31_cable").Stock)
	}

	type il = struct {
		LineID string  `json:"lineId"`
		Qty    float64 `json:"qty"`
	}
	iss := func(loc, on string, lines ...il) PmMaterialIssueInput {
		return PmMaterialIssueInput{LocationID: loc, IssuedOn: on, Lines: lines}
	}
	cab, brk, pipe := line(R, "mr31_cable").ID, line(R, "mr31_brk").ID, line(R, "mr31_pipe").ID
	for _, bad := range []PmMaterialIssueInput{
		iss(locA, day(0), il{cab, 61}),
		iss(locA, day(0), il{pipe, 1}),
		iss(locA, day(1), il{cab, 1}),
		iss("", day(0), il{cab, 1}),
		iss(locA, day(0)),
		iss(locA, day(0), il{cab, 1}, il{cab, 1}),
	} {
		if _, err := s.IssueMaterials(a, r1, bad); err == nil {
			t.Fatalf("صرف غلط مر %+v", bad)
		}
	}
	if _, err := s.IssueMaterials(a, r1, iss(locB, day(0), il{cab, 5})); err == nil || !strings.Contains(err.Error(), "لا يكفي") {
		t.Fatalf("الصرف من موقع فارغ لازم يرفضه حارس الرصيد: %v", err)
	}
	i1, err := s.IssueMaterials(a, r1, iss(locA, day(-1), il{cab, 40}, il{brk, 4}))
	if err != nil {
		t.Fatal(err)
	}
	var costAmt float64
	db.Get(&costAmt, `SELECT c.amount FROM "PmCost" c JOIN "PmMaterialIssue" mi ON mi."costId"=c.id WHERE mi.id=$1 AND c.category='material'`, i1) //nolint:errcheck
	if costAmt != 40*1375+4*25000 {
		t.Fatalf("كلفة الدفعة %v (متوسط الكيبل 1375، والقاطع بسعر الجملة)", costAmt)
	}
	var bal float64
	db.Get(&bal, `SELECT sum(qty) FROM "StockMove" WHERE "productId"='mr31_cable'`) //nolint:errcheck
	if bal != 40 {
		t.Fatalf("رصيد الكيبل بعد الصرف %v", bal)
	}
	all, _ := s.MaterialRequests(pid)
	if sm := all.Summary; sm.ToIssue != 1 || sm.Unreceived != 1 || sm.Cost != costAmt || sm.Submitted != 0 {
		t.Fatalf("الملخص غلط %+v", sm)
	}

	// الاستلام.
	if err := s.ReceiveMaterials(a, i1, PmMaterialReceipt{ReceivedOn: day(-2), ReceivedBy: str("أبو علي")}); err == nil {
		t.Fatal("استلام قبل الصرف مر")
	}
	if err := s.ReceiveMaterials(a, i1, PmMaterialReceipt{ReceivedOn: day(0)}); err == nil {
		t.Fatal("استلام بلا اسم مر")
	}
	if err := s.ReceiveMaterials(a, i1, PmMaterialReceipt{ReceivedOn: day(0), ReceivedBy: str("أبو علي — مشرف الموقع")}); err != nil {
		t.Fatal(err)
	}
	if err := s.VoidMaterialIssue(a, i1, "غلط بالكمية"); err == nil {
		t.Fatal("إلغاء دفعة مستلمة مر")
	}

	// الدفعة الثانية تكمل الموافَق عليه: ينغلق تلقائياً.
	i2, err := s.IssueMaterials(a, r1, iss(locA, day(0), il{cab, 20}, il{brk, 6}))
	if err != nil {
		t.Fatal(err)
	}
	if R = get(r1); R.Status != "closed" || R.CloseNote != nil || R.Remaining != 0 {
		t.Fatalf("لازم ينغلق تلقائياً %+v", R)
	}
	// إلغاء الدفعة الثانية: إرجاع للمخزن، وتنلغي الكلفة، والطلب يرجع مفتوحاً.
	if err := s.VoidMaterialIssue(a, i2, "ص"); err == nil {
		t.Fatal("إلغاء بلا سبب مر")
	}
	if err := s.VoidMaterialIssue(a, i2, "الشاحنة ما طلعت"); err != nil {
		t.Fatal(err)
	}
	db.Get(&bal, `SELECT sum(qty) FROM "StockMove" WHERE "productId"='mr31_cable'`) //nolint:errcheck
	if bal != 40 {
		t.Fatalf("رصيد الكيبل بعد الإرجاع %v", bal)
	}
	var voided bool
	db.Get(&voided, `SELECT c."voidedAt" IS NOT NULL FROM "PmCost" c JOIN "PmMaterialIssue" mi ON mi."costId"=c.id WHERE mi.id=$1`, i2) //nolint:errcheck
	if !voided {
		t.Fatal("كلفة الدفعة الملغاة لازم تنلغي")
	}
	if R = get(r1); R.Status != "approved" || R.Remaining != 26 || line(R, "mr31_cable").IssuedQty != 40 {
		t.Fatalf("بعد الإلغاء لازم يرجع مفتوحاً %+v", R)
	}
	if err := s.CancelMaterialRequest(a, r1, "ما نحتاجه"); err == nil {
		t.Fatal("إلغاء طلب انصرف منه مر")
	}
	if err := s.CloseMaterialRequest(a, r1, "الباقي يكفيه مخزون الموقع"); err != nil {
		t.Fatal(err)
	}
	if R = get(r1); R.Status != "closed" || R.CloseNote == nil {
		t.Fatalf("الإغلاق اليدوي %+v", R)
	}

	// إلغاء ورفض.
	r2, _ := s.AddMaterialRequest(a, pid, PmMaterialRequestInput{NeededBy: day(2), Lines: []PmMaterialLineInput{L("mr31_pipe", 2)}})
	if err := s.CloseMaterialRequest(a, r2, "ما انصرف شي"); err == nil {
		t.Fatal("إغلاق طلب بلا صرف مر")
	}
	if err := s.CancelMaterialRequest(a, r2, "انطلب بالغلط"); err != nil {
		t.Fatal(err)
	}
	r3, _ := s.AddMaterialRequest(a, pid, PmMaterialRequestInput{NeededBy: day(2), Lines: []PmMaterialLineInput{L("mr31_pipe", 2)}})
	if err := s.DecideMaterialRequest(a, r3, PmMaterialDecision{Decision: "rejected", Note: str("المادة غير مطابقة للمواصفات")}); err != nil {
		t.Fatal(err)
	}
	if get(r3).Status != "rejected" || get(r2).Status != "cancelled" {
		t.Fatal("حالات الإلغاء والرفض")
	}

	// الإنذارات.
	al, err := materialAlerts(db, pid, s.Today())
	if err != nil {
		t.Fatal(err)
	}
	if len(al) != 0 {
		t.Fatalf("ماكو إنذار متوقع %+v", al)
	}
	r4, _ := s.AddMaterialRequest(a, pid, PmMaterialRequestInput{NeededBy: day(0), Lines: []PmMaterialLineInput{L("mr31_cable", 10)}})
	if err := s.DecideMaterialRequest(a, r4, PmMaterialDecision{Decision: "approved"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.IssueMaterials(a, r4, iss(locA, day(-5), il{line(get(r4), "mr31_cable").ID, 4})); err != nil {
		t.Fatal(err)
	}
	db.MustExec(`UPDATE "PmMaterialRequest" SET "neededBy"="neededBy" - 1 WHERE id=$1`, r4)
	r5, _ := s.AddMaterialRequest(a, pid, PmMaterialRequestInput{NeededBy: day(9), Lines: []PmMaterialLineInput{L("mr31_brk", 1)}})
	db.MustExec(`UPDATE "PmMaterialRequest" SET "createdAt"=now() - interval '4 days' WHERE id=$1`, r5)
	al, _ = materialAlerts(db, pid, s.Today())
	txt := ""
	for _, x := range al {
		txt += x.Level + ":" + x.Text + "|"
	}
	if len(al) != 3 || !strings.Contains(txt, "danger:1 طلب مواد فات") || !strings.Contains(txt, "بلا قرار") || !strings.Contains(txt, "لم يؤكد") {
		t.Fatalf("الإنذارات غلط %s", txt)
	}
	all, _ = s.MaterialRequests("")
	found := 0
	for _, r := range all.Requests {
		if r.ProjectID == pid && (r.ID == r4 || r.ID == r5) {
			found++
		}
	}
	if found != 2 || all.Summary.Late < 1 {
		t.Fatalf("صفحة المخزن لازم تعرض المفتوحة %d %+v", found, all.Summary)
	}
	cat, err := s.MaterialCatalog()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range cat.Products {
		if p.ID == "mr31_cable" && (math.Abs(p.Stock-36) > 1e-9 || p.ByLoc[locA] != 36) {
			t.Fatalf("الكتالوج: رصيد الكيبل %+v", p)
		}
	}

	var n int
	db.Get(&n, `SELECT count(*) FROM "PmEvent" WHERE "projectId"=$1 AND action LIKE 'material.%'`, pid) //nolint:errcheck
	if n != 15 {
		t.Fatalf("أحداث المشروع %d", n)
	}

	// القاعدة تحمي نفسها.
	if _, err := db.Exec(`UPDATE "PmMaterialRequest" SET status='cancelled', "closedAt"=now(), "closedById"=$2 WHERE id=$1`, r5, a); err == nil {
		t.Fatal("القاعدة قبلت إلغاء بلا سبب")
	}
	if _, err := db.Exec(`UPDATE "PmMaterialRequest" SET status='rejected', "decidedOn"=now(), "decidedById"=$2 WHERE id=$1`, r5, a); err == nil {
		t.Fatal("القاعدة قبلت رفضاً بلا سبب")
	}
	if _, err := db.Exec(`UPDATE "PmMaterialIssue" SET "voidedAt"=now(), "voidedById"=$2, "voidReason"='سبب طويل' WHERE id=$1`, i1, a); err == nil {
		t.Fatal("القاعدة قبلت إلغاء دفعة مستلمة")
	}
}
