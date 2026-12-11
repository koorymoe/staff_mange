package service

import (
	"os"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
	"staffmange-api/internal/repository"
)

// المرحلة ٧ (12-11): المخزن بالرصيد — قاعدة قاعدة من INVENTORY ٢ بـv2.
func TestStockLive(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود")
	}
	db := sqlx.MustConnect("postgres", dsn)
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	cleanup := func() {
		// الحركات والمواقع ما تنحذف بالحارس — الاختبار يطفيه للتنظيف بس.
		db.Exec(`ALTER TABLE "StockMove" DISABLE TRIGGER stock_move_guard`)
		db.Exec(`ALTER TABLE "StockLocation" DISABLE TRIGGER stock_location_guard`)
		db.Exec(`DELETE FROM "StockMove" WHERE "productId" LIKE 'st7_%'`)
		db.Exec(`DELETE FROM "StockLocation" WHERE name LIKE 'st7 %'`)
		db.Exec(`ALTER TABLE "StockMove" ENABLE TRIGGER stock_move_guard`)
		db.Exec(`ALTER TABLE "StockLocation" ENABLE TRIGGER stock_location_guard`)
		db.Exec(`DELETE FROM "Notification" WHERE "employeeId" LIKE 'st7_%'`)
		db.Exec(`DELETE FROM "EmployeePermission" WHERE "employeeId" LIKE 'st7_%'`)
		db.Exec(`DELETE FROM "StockMinimum" WHERE "productId" LIKE 'st7_%'`)
		db.Exec(`DELETE FROM "Product" WHERE id LIKE 'st7_%'`)
		db.Exec(`DELETE FROM "Booking" WHERE id LIKE 'st7_%'`)
		db.Exec(`DELETE FROM "Customer" WHERE id LIKE 'st7_%'`)
		db.Exec(`DELETE FROM "Employee" WHERE id LIKE 'st7_%'`)
	}
	cleanup()
	t.Cleanup(func() { cleanup(); db.Close() })

	db.MustExec(`INSERT INTO "Employee" (id, name, username, password, role, status) VALUES ('st7_e', 'st7_e', 'st7_e', 'x', 'SALES', 'ACTIVE')`)
	db.MustExec(`INSERT INTO "Permission" (id, name, label) VALUES (gen_random_uuid()::text, 'stock_move', 'x') ON CONFLICT (name) DO NOTHING`)
	db.MustExec(`INSERT INTO "EmployeePermission" (id, "employeeId", "permissionId") SELECT gen_random_uuid()::text, 'st7_e', id FROM "Permission" WHERE name = 'stock_move'`)
	db.MustExec(`INSERT INTO "Product" (id, name, unit) VALUES ('st7_p', 'st7 كيبل', 'متر')`)
	db.MustExec(`INSERT INTO "Customer" (id, "customerCode", name, phone, "createdAt") VALUES ('st7_cu', 990994, 'st7', '07700000661', now())`)
	db.MustExec(`INSERT INTO "Booking" (id, code, "customerId", status) VALUES ('st7_b1', 'ST7-B1', 'st7_cu', 'CONFIRMED'), ('st7_b2', 'ST7-B2', 'st7_cu', 'CANCELLED')`)

	s := NewStockService(db, repository.NewNotificationRepository(db))
	a, err := s.CreateLocation("st7 أ", "st7_e")
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.CreateLocation("st7 ب", "st7_e")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateLocation("st7 أ", "st7_e"); err == nil {
		t.Error("٢.٣ موقعان فعّالان بالاسم نفسه")
	}
	total := func(loc string) float64 {
		var v float64
		db.Get(&v, `SELECT COALESCE(sum(qty), 0)::float8 FROM "StockMove" WHERE "productId" = 'st7_p' AND ($1 = '' OR "locationId" = $1)`, loc)
		return v
	}
	mv := func(in StockMoveInput) error {
		in.ProductID = "st7_p"
		_, err := s.Move(in, "st7_e")
		return err
	}
	cost := int64(1500)

	// ٢.٢ استلام يزيد، وصرف أكثر من الرصيد مرفوض
	if err := mv(StockMoveInput{Kind: "receive", LocationID: a, Qty: 10, UnitCost: &cost}); err != nil {
		t.Fatal(err)
	}
	if err := mv(StockMoveInput{Kind: "issue", LocationID: a, Qty: 11, Target: "other", Ref: "مخزن الفرع"}); err == nil || total(a) != 10 {
		t.Errorf("٢.٢ الرصيد نزل تحت الصفر: %v %v", err, total(a))
	}
	// صرف لحجز مؤكّد يمشي، ولحجز ملغى مرفوض
	if err := mv(StockMoveInput{Kind: "issue", LocationID: a, Qty: 2, Target: "booking", BookingID: "ST7-B1"}); err != nil {
		t.Errorf("صرف لحجز: %v", err)
	}
	if err := mv(StockMoveInput{Kind: "issue", LocationID: a, Qty: 1, Target: "booking", BookingID: "st7_b2"}); err == nil {
		t.Error("صرف لحجز ملغى")
	}
	// النقل سطران بنفس الرقم، والمجموع ما يتغيّر
	if err := mv(StockMoveInput{Kind: "transfer", LocationID: a, ToLocation: b, Qty: 3}); err != nil {
		t.Fatal(err)
	}
	if total(a) != 5 || total(b) != 3 || total("") != 8 {
		t.Errorf("النقل: أ=%v ب=%v الكل=%v", total(a), total(b), total(""))
	}
	// التسوية بلا سبب مرفوضة، وبسبب تمشي بالسالب
	if err := mv(StockMoveInput{Kind: "adjust", LocationID: b, Qty: -1}); err == nil {
		t.Error("تسوية بلا سبب")
	}
	if err := mv(StockMoveInput{Kind: "adjust", LocationID: b, Qty: -1, Reason: "جرد: نقص متر"}); err != nil || total(b) != 2 {
		t.Errorf("تسوية: %v %v", err, total(b))
	}
	// الحركة ما تتعدل ولا تنحذف
	if _, err := db.Exec(`UPDATE "StockMove" SET qty = 99 WHERE "productId" = 'st7_p'`); err == nil {
		t.Error("٢.٢ الحركة انعدلت")
	}
	if _, err := db.Exec(`DELETE FROM "StockMove" WHERE "productId" = 'st7_p'`); err == nil {
		t.Error("٢.٢ الحركة انحذفت")
	}
	// ٢.٣ الموقع الي بيه رصيد ما يتوقف، والموقع ما ينحذف، والموقوف ما تنسجل عليه حركة
	if err := s.SetLocationActive(b, false, "انتقلنا"); err == nil {
		t.Error("٢.٣ موقع بيه رصيد توقف")
	}
	if _, err := db.Exec(`DELETE FROM "StockLocation" WHERE id = $1`, b); err == nil {
		t.Error("٢.٣ الموقع انحذف")
	}
	if err := mv(StockMoveInput{Kind: "transfer", LocationID: b, ToLocation: a, Qty: 2}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetLocationActive(b, false, "x"); err == nil {
		t.Error("إيقاف بلا سبب")
	}
	if err := s.SetLocationActive(b, false, "انتقلنا"); err != nil {
		t.Fatal(err)
	}
	if err := mv(StockMoveInput{Kind: "receive", LocationID: b, Qty: 1}); err == nil {
		t.Error("حركة على موقع موقوف")
	}
	// ٢.٤ الحد الأدنى: التبليغ مرة باليوم
	if err := s.SetMinimum("st7_p", 10, "st7_e"); err != nil {
		t.Fatal(err)
	}
	if err := mv(StockMoveInput{Kind: "issue", LocationID: a, Qty: 1, Target: "employee", EmployeeID: "st7_e"}); err != nil {
		t.Fatal(err)
	}
	var n int
	db.Get(&n, `SELECT count(*) FROM "Notification" WHERE "employeeId" = 'st7_e' AND message LIKE '%st7 كيبل%'`)
	if n != 1 {
		t.Errorf("٢.٤ تبليغات الحد الأدنى = %d، المتوقع ١", n)
	}
	bal, err := s.Balances()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range bal {
		if r.ProductID == "st7_p" {
			found = true
			if r.Total != 6 || !r.Below || r.ByLoc[a] != 6 {
				t.Errorf("الرصيد: %+v", r)
			}
		}
	}
	if !found {
		t.Error("المادة ما طلعت بالرصيد")
	}
}
