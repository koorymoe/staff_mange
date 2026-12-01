package service

import (
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"staffmange-api/internal/database"
	"staffmange-api/internal/model"
	"staffmange-api/internal/repository"
)

// (ك) 12-01: «تم التوفير» يوصل إشعار لصاحب الطلب وحده، والتوفير الناقص ينكتب ناقص.
func TestProcurementFulfillNotifiesRequesterLive(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("بلا DATABASE_URL")
	}
	db := sqlx.MustConnect("postgres", dsn)
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	emp, buyer, sup := uuid.NewString(), uuid.NewString(), uuid.NewString()
	db.MustExec(`INSERT INTO "Employee"(id, name, role, status) VALUES ($1, 'طالب', 'TECHNICIAN', 'ACTIVE'), ($2, 'كميات', 'PROCUREMENT_ADMIN', 'ACTIVE')`, emp, buyer)
	db.MustExec(`INSERT INTO "Supplier"(id, "companyName", "ownerName", phone) VALUES ($1, 'مورد تجربة', 'تجربة', '0')`, sup)
	t.Cleanup(func() {
		db.Exec(`DELETE FROM "Notification" WHERE "employeeId" IN ($1, $2)`, emp, buyer)
		db.Exec(`DELETE FROM "ProcurementRequest" WHERE "requestedById" = $1`, emp)
		db.Exec(`DELETE FROM "Supplier" WHERE id = $1`, sup)
		db.Exec(`DELETE FROM "Employee" WHERE id IN ($1, $2)`, emp, buyer)
	})
	repo := repository.NewProcurementRepository(db)
	s := NewProcurementService(repo, repository.NewPermissionRepository(db))
	s.SetNotificationRepository(repository.NewNotificationRepository(db))
	for _, second := range []bool{true, false} {
		r, err := repo.Create(model.CreateProcurementRequestRequest{RequestedByID: emp, RequestType: model.RequestTypePersonalSupply,
			Items: []model.CreateProcurementItemRequest{{ProductName: "كيبل", Quantity: 1}, {ProductName: "سويچ", Quantity: 1}}})
		if err != nil {
			t.Fatal(err)
		}
		first, sec := true, second
		if _, err := s.Fulfill(r.ID, model.FulfillProcurementRequestRequest{FulfilledByID: buyer, SupplierID: &sup,
			Items: []model.FulfillProcurementItemRequest{{ID: r.Items[0].ID, Fulfilled: &first}, {ID: r.Items[1].ID, Fulfilled: &sec}}}); err != nil {
			t.Fatal(err)
		}
		var msgs []string
		if err := db.Select(&msgs, `SELECT message FROM "Notification" WHERE "employeeId" = $1 AND type = 'procurement_decision' AND position($2 in message) > 0`, emp, r.Code); err != nil {
			t.Fatal(err)
		}
		want := "تم توفير"
		if !second {
			want = "توفّر 1 من 2"
		}
		if len(msgs) != 1 || !strings.Contains(msgs[0], want) {
			t.Fatalf("الإشعار غلط (كامل=%v): %v", second, msgs)
		}
	}
	var n int
	_ = db.Get(&n, `SELECT COUNT(*) FROM "Notification" WHERE "employeeId" = $1 AND type = 'procurement_decision'`, buyer)
	if n != 0 {
		t.Fatal("الإشعار وصل لغير صاحب الطلب")
	}
}
