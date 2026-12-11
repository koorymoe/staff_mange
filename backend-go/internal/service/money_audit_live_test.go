package service

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
	"staffmange-api/internal/repository"
)

// (دازاي 11-26) فحص الأرقام: كل استعلام يشتغل، الفاتورة البلا ليدر تنمسك، والحصص تطابق النسب.
func TestMoneyAuditLive(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود")
	}
	db := sqlx.MustConnect("postgres", dsn)
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	ids := []string{"ma_l", "ma_t1", "ma_t2"}
	invs := []string{"ma_i1", "ma_i2"}
	cleanup := func() {
		db.Exec(`DELETE FROM "EmployeeCommission" WHERE "leaderInvoiceId" = ANY($1)`, invs)
		db.Exec(`DELETE FROM "LeaderInvoice" WHERE id = ANY($1)`, invs)
		db.Exec(`DELETE FROM "Employee" WHERE id = ANY($1)`, ids)
	}
	cleanup()
	t.Cleanup(func() { cleanup(); db.Close() })
	db.MustExec(`INSERT INTO "Employee" (id, name, username, password, role, status, "isLeader") VALUES
		('ma_l', 'ma_l', 'ma_l', 'x', 'TECHNICIAN', 'ACTIVE', true), ('ma_t1', 'ma_t1', 'ma_t1', 'x', 'TECHNICIAN', 'ACTIVE', false),
		('ma_t2', 'ma_t2', 'ma_t2', 'x', 'TECHNICIAN', 'ACTIVE', false)`)
	db.MustExec(`INSERT INTO "LeaderInvoice"(id, "employeeId", systems, items, "netTotal", "accountingCode", status) VALUES
		('ma_i1', 'ma_l', '[]', '[]', 1000000, 'ma_c1', 'SUBMITTED'), ('ma_i2', 'ma_t2', '[]', '[]', 200000, 'ma_c2', 'SUBMITTED')`)
	db.MustExec(`INSERT INTO "EmployeeCommission"(id, "employeeId", "leaderInvoiceId", role, "totalCommission") VALUES
		('ma_c_l', 'ma_l', 'ma_i1', 'LEADER', 1), ('ma_c_1', 'ma_t1', 'ma_i1', 'TECHNICIAN', 1),
		('ma_c_2', 'ma_t2', 'ma_i2', 'TECHNICIAN', 1)`)

	scores := NewMatrixScoreService(repository.NewMatrixScoreRepository(db), nil, repository.NewSystemSwitchRepository(db), nil)
	a, err := NewMoneyAuditService(db, scores).Run("")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]AuditCheck{}
	for _, s := range a.Sections {
		for _, c := range s.Checks {
			found[c.Key] = c
			for _, it := range c.Items {
				if strings.HasPrefix(it.Label, "تعذر الفحص") {
					t.Fatalf("%s: %s", c.Key, it.Label)
				}
			}
		}
	}
	nl := found["no_leader"]
	ok := false
	for _, it := range nl.Items {
		ok = ok || it.Ref == "ma_c2"
	}
	if !ok {
		t.Fatalf("الفاتورة البلا ليدر ما انمسكت: %+v", nl.Items)
	}
	// المرحلة ٥: مقارنة الإيراد بتعريف v2 تشتغل بلا خطأ
	if c, ok := found["rev_v2_compare"]; !ok || !c.OK || !strings.Contains(c.Value, "الجديد") {
		t.Fatalf("مقارنة الإيراد: %+v", c)
	}
	if _, ok := found["rev_unapproved"]; !ok {
		t.Fatal("فحص الحجوزات غير المعتمدة مفقود")
	}
	if !found["split_match"].OK {
		t.Fatalf("الحصص ما تطابق: %s", found["split_match"].Value)
	}
	if !found["split_sum"].OK {
		t.Fatalf("مجموع التوزيع: %s", found["split_sum"].Value)
	}
	total := 0.0
	for _, l := range a.Money {
		if l.Label == "إدخال الشركة الكلي" {
			total = l.Amount
		}
	}
	if total < 1200000 {
		t.Fatalf("إدخال الشركة: %+v", a.Money)
	}
	t.Logf("period %s %s..%s problems=%d", a.Period, a.From, a.To, a.Problems)
}

// TestRevenueV2Live (المرحلة ٥ — 12-10): مقارنة الإيراد بتعريف v2 تحتسب الحجز المعتمد بالمبلغ
// الذي دوّنه المحاسب، وتُظهر الحجز المنجز غير المعتمد — بلا تغيير أي رقم في الشاشات.
func TestRevenueV2Live(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود")
	}
	db := sqlx.MustConnect("postgres", dsn)
	cleanup := func() {
		db.Exec(`DELETE FROM "LeaderInvoice" WHERE id = 'rv2_i1'`)
		db.Exec(`DELETE FROM "Booking" WHERE id IN ('rv2_b1', 'rv2_b2')`)
		db.Exec(`DELETE FROM "Customer" WHERE id = 'rv2_c'`)
		db.Exec(`DELETE FROM "Employee" WHERE id = 'rv2_e'`)
	}
	cleanup()
	t.Cleanup(func() { cleanup(); db.Close() })
	db.MustExec(`INSERT INTO "Employee" (id, name, username, password, role, status) VALUES ('rv2_e', 'rv2_e', 'rv2_e', 'x', 'TECHNICIAN', 'ACTIVE')`)
	db.MustExec(`INSERT INTO "Customer" (id, name, phone) VALUES ('rv2_c', 'زبون اختبار', '07000000000')`)
	db.MustExec(`INSERT INTO "Booking" (id, code, "customerId", status, "amountCollected", "completedAt") VALUES
		('rv2_b1', 'RV2-1', 'rv2_c', 'COMPLETED', 500000, now()), ('rv2_b2', 'RV2-2', 'rv2_c', 'COMPLETED', 300000, now())`)
	db.MustExec(`INSERT INTO "LeaderInvoice"(id, "bookingId", "employeeId", systems, items, "netTotal", "accountingCode", status,
		"externalInvoiceNumber", "auditVerdict", "auditedAmount", "approvedAt") VALUES
		('rv2_i1', 'rv2_b1', 'rv2_e', '[]', '[]', 500000, 'rv2_code', 'APPROVED', 'EXT-1', 'MATCHED', 450000, now())`)
	s := &MoneyAuditService{db: db}
	_, from, to := auditPeriod("", time.Now())
	sec := s.revenueV2(from, to)
	var cmp, un AuditCheck
	for _, c := range sec.Checks {
		switch c.Key {
		case "rev_v2_compare":
			cmp = c
		case "rev_unapproved":
			un = c
		}
	}
	if !cmp.OK || !strings.Contains(cmp.Value, "الجديد") {
		t.Fatalf("المقارنة: %+v", cmp)
	}
	has := map[string]float64{}
	for _, it := range un.Items {
		has[it.Ref] = it.Amount
	}
	if has["RV2-2"] != 300000 {
		t.Fatalf("الحجز غير المعتمد لازم يظهر بمبلغه: %+v", un.Items)
	}
	if _, ok := has["RV2-1"]; ok {
		t.Fatal("الحجز المعتمد ما لازم يظهر بغير المعتمد")
	}
	// المعتمد ينحسب بمبلغ المحاسب (450,000) مو بالمستلم (500,000)
	t.Logf("المقارنة: %s", cmp.Value)
	if !strings.Contains(cmp.Value, "حجوزات معتمدة") || !strings.Contains(cmp.Value, iqd(450000)) {
		t.Fatalf("الحجز المعتمد لازم ينحسب بمبلغ المحاسب: %s", cmp.Value)
	}
}
