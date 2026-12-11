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

// المرحلة ٦أ+ (12-11): الاسم غير الرباعي ومهلتا الشكوى (ساعتان للاتصال، ٣ أيام للحل) — مقارنة فقط.
func TestCustomersV2Live(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود")
	}
	db := sqlx.MustConnect("postgres", dsn)
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	cleanup := func() {
		db.Exec(`DELETE FROM "Complaint" WHERE id LIKE 'cv2_%'`)
		db.Exec(`DELETE FROM "Customer" WHERE id LIKE 'cv2_%'`)
		db.Exec(`DELETE FROM "Employee" WHERE id = 'cv2_e'`)
	}
	cleanup()
	t.Cleanup(func() { cleanup(); db.Close() })
	db.MustExec(`INSERT INTO "Employee" (id, name, username, password, role, status) VALUES ('cv2_e', 'cv2_e', 'cv2_e', 'x', 'SALES', 'ACTIVE')`)
	db.MustExec(`INSERT INTO "Customer"(id, name, phone) VALUES
		('cv2_short', 'علي   حسن', '07700009881'), ('cv2_full', 'علي حسن محمد جاسم', '07700009882')`)
	db.MustExec(`INSERT INTO "Complaint"(id, "customerId", "createdByEmployeeId", description, status, "createdAt", "contactedAt", "resolvedAt") VALUES
		('cv2_k1', 'cv2_short', 'cv2_e', 'x', 'NEW',      (now() AT TIME ZONE 'UTC') - interval '5 hours', NULL, NULL),
		('cv2_k2', 'cv2_full',  'cv2_e', 'x', 'RESOLVED', (now() AT TIME ZONE 'UTC') - interval '2 days', now() - interval '47 hours', (now() AT TIME ZONE 'UTC') - interval '1 day'),
		('cv2_k3', 'cv2_full',  'cv2_e', 'x', 'IN_PROGRESS', (now() AT TIME ZONE 'UTC') - interval '4 days', now() - interval '95 hours', NULL),
		('cv2_k4', 'cv2_short', 'cv2_e', 'x', 'NEW',      (now() AT TIME ZONE 'UTC') - interval '30 minutes', NULL, NULL)`)

	s := &MoneyAuditService{db: db}
	sec := s.customersV2(time.Now().AddDate(0, 0, -30), time.Now().AddDate(0, 0, 1))
	got := map[string]AuditCheck{}
	for _, c := range sec.Checks {
		got[c.Key] = c
	}
	labels := func(key, ref string) []string {
		out := []string{}
		for _, it := range got[key].Items {
			if it.Ref == ref {
				out = append(out, it.Label)
			}
		}
		return out
	}
	// الاسم: الثنائي يظهر (المسافات المكررة لا تُحسب مقاطع) والرباعي لا
	names := got["cust_v2_short_name"]
	short, full := false, false
	for _, it := range names.Items {
		short = short || it.Label == "علي   حسن"
		full = full || it.Label == "علي حسن محمد جاسم"
	}
	if !short || full || !names.OK || !names.Warn {
		t.Fatalf("الأسماء: %+v", names)
	}
	// الاتصال: k1 (٥ ساعات بلا اتصال) متأخرة، وk4 (نصف ساعة) ضمن المهلة، وk2 اتُّصل بعد ساعة
	if l := labels("compl_v2_contact_late", "علي   حسن"); len(l) != 1 || l[0] != "لم يُتصل بعد" {
		t.Fatalf("الاتصال: %+v", got["compl_v2_contact_late"].Items)
	}
	if l := labels("compl_v2_contact_late", "علي حسن محمد جاسم"); len(l) != 0 {
		t.Fatalf("اتصال ضمن المهلة انحسب متأخراً: %v", l)
	}
	// الحل: k3 مفتوحة ٤ أيام متأخرة، وk2 حُلّت بيوم فلا
	if l := labels("compl_v2_resolve_late", "علي حسن محمد جاسم"); len(l) != 1 {
		t.Fatalf("الحل: %+v", got["compl_v2_resolve_late"].Items)
	}
	for _, c := range sec.Checks {
		for _, it := range c.Items {
			if strings.HasPrefix(it.Label, "تعذر") {
				t.Fatalf("%s: %s", c.Key, it.Label)
			}
		}
	}
}
