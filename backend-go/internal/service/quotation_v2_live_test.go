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

// المرحلة ٦ح (12-11): عروض الأسعار بقواعد v2 — مقارنة فقط.
func TestQuotationV2Live(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود")
	}
	db := sqlx.MustConnect("postgres", dsn)
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	cleanup := func() {
		db.Exec(`DELETE FROM "Quotation" WHERE id LIKE 'qv2_%'`)
		db.Exec(`DELETE FROM "Project" WHERE id LIKE 'qv2_%'`)
		db.Exec(`DELETE FROM "Customer" WHERE id LIKE 'qv2_%'`)
		db.Exec(`DELETE FROM "Employee" WHERE id LIKE 'qv2_%'`)
	}
	cleanup()
	t.Cleanup(func() { cleanup(); db.Close() })

	db.MustExec(`INSERT INTO "Employee" (id, name, username, password, role, status) VALUES ('qv2_e', 'qv2_e', 'qv2_e', 'x', 'SALES', 'ACTIVE')`)
	db.MustExec(`INSERT INTO "Customer" (id, "customerCode", name, phone, "createdAt") VALUES ('qv2_cu', 990992, 'زبون مسجّل', '+964 770 000 0881', now())`)
	db.MustExec(`INSERT INTO "Project" (id, code, name) VALUES ('qv2_p', 'QV2-P', 'qv2_p')`)
	// q1 سليم: زبون مسجّل، أرقام مطابقة، صلاحية بالمستقبل
	// q2 صافيه غلط · q3 بكسور وبند سالب · q4 منتهٍ ومفتوح وبلا زبون · q5 بلا صلاحية ويا q4 على المشروع نفسه
	db.MustExec(`INSERT INTO "Quotation" (id, "quotationNumber", "customerName", "customerPhone", "grandTotal", "discountPercent", "discountValue", "taxPercent", "taxValue", "netTotal", status, "createdByEmployeeId", "validUntil", "projectId") VALUES
		('qv2_1', 'qv2_1', 'أ', '07700000881', 1000, 0, 0, 0, 0, 1000, 'NEW', 'qv2_e', baghdad_today() + 10, NULL),
		('qv2_2', 'qv2_2', 'ب', '07700000881', 1000, 0, 0, 0, 0, 900, 'SENT', 'qv2_e', baghdad_today() + 10, NULL),
		('qv2_3', 'qv2_3', 'ج', '07700000881', 1000, 3, 30, 0, 0, 970, 'ACCEPTED', 'qv2_e', baghdad_today() + 10, NULL),
		('qv2_4', 'qv2_4', 'د', '07700000882', 500, 0, 0, 0, 0, 500, 'SENT', 'qv2_e', baghdad_today() - 5, 'qv2_p'),
		('qv2_5', 'qv2_5', 'هـ', '07700000881', 500, 0, 0, 0, 0, 500, 'NEW', 'qv2_e', NULL, 'qv2_p')`)
	db.MustExec(`UPDATE "Quotation" SET "discountValue" = 33.5, "netTotal" = 966.5 WHERE id = 'qv2_3'`)
	db.MustExec(`INSERT INTO "QuotationItem" (id, "quotationId", "productName", quantity, "unitPrice", "totalPrice") VALUES
		('qv2_i1', 'qv2_1', 'كاميرا', 2, 500, 1000),
		('qv2_i2', 'qv2_2', 'كاميرا', 2, 500, 1000),
		('qv2_i3', 'qv2_3', 'كاميرا', 3, 400, 1200),
		('qv2_i3b', 'qv2_3', 'خصم يدوي', 1, -200, -200),
		('qv2_i4', 'qv2_4', 'كاميرا', 1, 500, 500),
		('qv2_i5', 'qv2_5', 'كاميرا', 1, 500, 500)`)

	s := &MoneyAuditService{db: db}
	sec := s.quotationV2(time.Now().AddDate(0, 0, -1), time.Now().AddDate(0, 0, 1))
	got := map[string][]string{}
	for _, c := range sec.Checks {
		for _, it := range c.Items {
			if strings.HasPrefix(it.Ref, "qv2_") {
				got[c.Key] = append(got[c.Key], it.Ref)
			}
		}
	}
	want := map[string]string{
		"quot_v2_totals_mismatch": "qv2_2",
		"quot_v2_bad_item":        "qv2_3",
		"quot_v2_fractions":       "qv2_3",
		"quot_v2_expired_open":    "qv2_5,qv2_4",
		"quot_v2_no_customer":     "qv2_4",
		"quot_v2_project_multi":   "qv2_p",
	}
	for k, w := range want {
		if strings.Join(got[k], ",") != w {
			t.Errorf("%s: المتوقع %s، والناتج %v", k, w, got[k])
		}
	}
}
