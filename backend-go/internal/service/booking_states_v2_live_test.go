package service

import (
	"os"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
	"staffmange-api/internal/repository"
)

// المرحلة ٦أ (12-11): كل حجز يأخذ حالة واحدة من سبع بتعريف v2 (BOOKINGS.md ١.١)،
// والقسم في «فحص الأرقام» يمسك ما يخالف قواعد v2 — بلا أي تغيير على الحجوزات.
func TestBookingStatesV2Live(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود")
	}
	db := sqlx.MustConnect("postgres", dsn)
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	cleanup := func() {
		db.Exec(`DELETE FROM "WorkReport" WHERE "bookingId" LIKE 'bs2_%'`)
		db.Exec(`DELETE FROM "LeaderInvoice" WHERE id LIKE 'bs2_%'`)
		db.Exec(`DELETE FROM "BookingAssignment" WHERE id LIKE 'bs2_%'`)
		db.Exec(`DELETE FROM "Booking" WHERE id LIKE 'bs2_%'`)
		db.Exec(`DELETE FROM "Customer" WHERE id = 'bs2_c'`)
		db.Exec(`DELETE FROM "Employee" WHERE id LIKE 'bs2_%'`)
	}
	cleanup()
	t.Cleanup(func() { cleanup(); db.Close() })
	db.MustExec(`INSERT INTO "Employee" (id, name, username, password, role, status, "isLeader") VALUES
		('bs2_l', 'bs2_l', 'bs2_l', 'x', 'TECHNICIAN', 'ACTIVE', true), ('bs2_t', 'bs2_t', 'bs2_t', 'x', 'TECHNICIAN', 'ACTIVE', false)`)
	db.MustExec(`INSERT INTO "Customer"(id, name, phone) VALUES ('bs2_c', 'bs2', '07700009871')`)
	db.MustExec(`INSERT INTO "Booking"(id, code, "customerId", status, "scheduledAt", "completedAt", "bookingType", "archivedAt") VALUES
		('bs2_new',  'BS2-NEW',  'bs2_c', 'PENDING',     NULL,  NULL,  'REGULAR', NULL),
		('bs2_wait', 'BS2-WAIT', 'bs2_c', 'WAITING',     NULL,  NULL,  'REGULAR', NULL),
		('bs2_cf',   'BS2-CF',   'bs2_c', 'CONFIRMED',   now(), NULL,  'REGULAR', NULL),
		('bs2_cfx',  'BS2-CFX',  'bs2_c', 'CONFIRMED',   now(), NULL,  'REGULAR', NULL),
		('bs2_ip',   'BS2-IP',   'bs2_c', 'IN_PROGRESS', now(), NULL,  'REGULAR', NULL),
		('bs2_pt',   'BS2-PT',   'bs2_c', 'PARTIAL',     now(), NULL,  'REGULAR', NULL),
		('bs2_done', 'BS2-DONE', 'bs2_c', 'COMPLETED',   now(), now(), 'REGULAR', NULL),
		('bs2_cl',   'BS2-CL',   'bs2_c', 'COMPLETED',   now(), now(), 'REGULAR', NULL),
		('bs2_icl',  'BS2-ICL',  'bs2_c', 'COMPLETED',   now(), now(), 'INTERNAL', NULL),
		('bs2_cx',   'BS2-CX',   'bs2_c', 'CANCELLED',   NULL,  NULL,  'REGULAR', NULL),
		('bs2_arc',  'BS2-ARC',  'bs2_c', 'PENDING',     NULL,  NULL,  'REGULAR', now())`)
	// الليدر على المثبّت وعلى «قيد التنفيذ»، والفني وحده على «الجزئي» (فلا ليدر له)
	db.MustExec(`INSERT INTO "BookingAssignment"(id, "bookingId", "employeeId", role) VALUES
		('bs2_a1', 'bs2_cf', 'bs2_l', 'TECH_1'), ('bs2_a2', 'bs2_ip', 'bs2_l', 'TECH_1'), ('bs2_a3', 'bs2_pt', 'bs2_t', 'TECH_1'),
		('bs2_a4', 'bs2_done', 'bs2_l', 'TECH_1'), ('bs2_a5', 'bs2_cl', 'bs2_l', 'TECH_1')`)
	// «مسكّر» = تقرير + فاتورة غير مسودة؛ «منجز» له تقرير بلا فاتورة؛ الداخلي يكفيه التقرير
	db.MustExec(`INSERT INTO "WorkReport"(id, "bookingId", "employeeId", "workStatus") VALUES
		('bs2_w1', 'bs2_cl', 'bs2_l', 'COMPLETED'), ('bs2_w2', 'bs2_done', 'bs2_l', 'COMPLETED'), ('bs2_w3', 'bs2_icl', 'bs2_l', 'COMPLETED')`)
	db.MustExec(`INSERT INTO "LeaderInvoice"(id, "bookingId", "employeeId", systems, items, "netTotal", "accountingCode", status) VALUES
		('bs2_i1', 'bs2_cl', 'bs2_l', '[]', '[]', 100000, 'bs2_ac1', 'SUBMITTED'),
		('bs2_i2', 'bs2_done', 'bs2_l', '[]', '[]', 100000, 'bs2_ac2', 'DRAFT')`)

	want := map[string]string{"bs2_new": "جديد", "bs2_wait": "بانتظار الزبون", "bs2_cf": "مثبّت", "bs2_cfx": "جديد",
		"bs2_ip": "بالشغل", "bs2_pt": "بالشغل", "bs2_done": "منجز", "bs2_cl": "مسكّر", "bs2_icl": "مسكّر", "bs2_cx": "ملغي"}
	type r struct {
		ID    string `db:"id"`
		State string `db:"state"`
	}
	var got []r
	if err := db.Select(&got, `SELECT b.id, `+BookingStateV2SQL("b")+` AS state FROM "Booking" b WHERE b.id LIKE 'bs2_%'`); err != nil {
		t.Fatal(err)
	}
	for _, g := range got {
		if w, ok := want[g.ID]; ok && g.State != w {
			t.Errorf("%s: المتوقع «%s»، الناتج «%s»", g.ID, w, g.State)
		}
	}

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
	has := func(key, ref string) bool {
		for _, it := range found[key].Items {
			if it.Ref == ref {
				return true
			}
		}
		return false
	}
	if d := found["bk_v2_states"]; !d.OK || !strings.Contains(d.Value, "مسكّر") || strings.Contains(d.Value, "⚠️") {
		t.Fatalf("التوزيع: %+v", d)
	}
	if !has("bk_v2_confirmed_unready", "BS2-CFX") || has("bk_v2_confirmed_unready", "BS2-CF") {
		t.Fatalf("المثبّت بلا ليدر: %+v", found["bk_v2_confirmed_unready"].Items)
	}
	if !has("bk_v2_work_no_leader", "BS2-PT") || has("bk_v2_work_no_leader", "BS2-IP") {
		t.Fatalf("قيد التنفيذ بلا ليدر: %+v", found["bk_v2_work_no_leader"].Items)
	}
	if !has("bk_v2_partial", "BS2-PT") {
		t.Fatalf("الجزئي: %+v", found["bk_v2_partial"].Items)
	}
	// الأرشيف لا يدخل
	if has("bk_v2_confirmed_unready", "BS2-ARC") || has("bk_v2_partial", "BS2-ARC") {
		t.Fatal("الأرشيف دخل الفحص")
	}
}
