package service

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
)

// المرحلة ٦ط (12-11): كتالوج الخدمات بقواعد v2 — مقارنة فقط.
func TestServicesV2Live(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود")
	}
	db := sqlx.MustConnect("postgres", dsn)
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	cleanup := func() {
		db.Exec(`DELETE FROM "BookingService" WHERE "bookingId" LIKE 'sv2_%'`)
		db.Exec(`DELETE FROM "Booking" WHERE id LIKE 'sv2_%'`)
		db.Exec(`DELETE FROM "ServiceManager" WHERE id LIKE 'sv2_%'`)
		db.Exec(`DELETE FROM "Skill" WHERE id LIKE 'sv2_%'`)
		db.Exec(`DELETE FROM "Service" WHERE id LIKE 'sv2_%'`)
		db.Exec(`DELETE FROM "Customer" WHERE id LIKE 'sv2_%'`)
		db.Exec(`DELETE FROM "Employee" WHERE id LIKE 'sv2_%'`)
	}
	cleanup()
	t.Cleanup(func() { cleanup(); db.Close() })

	db.MustExec(`INSERT INTO "Employee" (id, name, username, password, role, status) VALUES ('sv2_e', 'sv2_e', 'sv2_e', 'x', 'SALES', 'ACTIVE')`)
	db.MustExec(`INSERT INTO "Customer" (id, "customerCode", name, phone, "createdAt") VALUES ('sv2_cu', 990993, 'sv2_cu', '07700000771', now())`)
	// s1 سليمة (نوعها GPS، إلها مسؤول ومهارة) · s2 اسمها داش كام وبلا نوع ولا مهارة · s3 ورقها على المسؤول وبلا مسؤول
	db.MustExec(`INSERT INTO "Service" (id, name, "serviceKind", "managerHandlesPaperwork") VALUES
		('sv2_s1', 'sv2_s1 GPS', 'GPS', true), ('sv2_s2', 'sv2_s2 داش كام', NULL, false), ('sv2_s3', 'sv2_s3', 'DASHCAM', true)`)
	db.MustExec(`INSERT INTO "ServiceManager" (id, "employeeId", "serviceId") VALUES ('sv2_m1', 'sv2_e', 'sv2_s1')`)
	db.MustExec(`INSERT INTO "Skill" (id, name, "serviceId") VALUES ('sv2_k1', 'sv2_k1', 'sv2_s1'), ('sv2_k3', 'sv2_k3', 'sv2_s3')`)
	// b1 بخدمة رئيسية · b2 بخدمة من الجدول الفرعي · b3 بلا خدمة
	db.MustExec(`INSERT INTO "Booking" (id, code, "customerId", "serviceId", status) VALUES
		('sv2_b1', 'sv2_b1', 'sv2_cu', 'sv2_s2', 'PENDING'), ('sv2_b2', 'sv2_b2', 'sv2_cu', NULL, 'PENDING'),
		('sv2_b3', 'sv2_b3', 'sv2_cu', NULL, 'PENDING')`)
	db.MustExec(`INSERT INTO "BookingService" (id, "bookingId", "serviceId") VALUES ('sv2_bs2', 'sv2_b2', 'sv2_s1')`)

	s := &MoneyAuditService{db: db}
	sec := s.servicesV2(time.Now().AddDate(0, 0, -1), time.Now().AddDate(0, 0, 1))
	got := map[string][]string{}
	for _, c := range sec.Checks {
		for _, it := range c.Items {
			if strings.HasPrefix(it.Ref, "sv2_") {
				got[c.Key] = append(got[c.Key], it.Ref)
			}
		}
	}
	want := map[string]string{
		"svc_v2_kind_unmarked":        "sv2_s2 داش كام",
		"svc_v2_paperwork_no_manager": "sv2_s3",
		"svc_v2_no_skill":             "sv2_s2 داش كام",
		"svc_v2_booking_no_service":   "sv2_b3",
	}
	for k, w := range want {
		if strings.Join(got[k], ",") != w {
			t.Errorf("%s: المتوقع %s، والناتج %v", k, w, got[k])
		}
	}
}
