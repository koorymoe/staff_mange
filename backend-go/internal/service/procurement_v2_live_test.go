package service

import (
	"os"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
)

// المرحلة ٦هـ (12-11): المشتريات والعُدد بقواعد v2 — مقارنة فقط.
func TestProcurementV2Live(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود")
	}
	db := sqlx.MustConnect("postgres", dsn)
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	cleanup := func() {
		db.Exec(`DELETE FROM "ProcurementQuote" WHERE id LIKE 'pv2_%'`)
		db.Exec(`DELETE FROM "ProcurementRequest" WHERE id LIKE 'pv2_%'`)
		db.Exec(`DELETE FROM "ToolRequest" WHERE id LIKE 'pv2_%'`)
		db.Exec(`DELETE FROM "OnDemandTool" WHERE id = 'pv2_tool'`)
		db.Exec(`DELETE FROM "Supplier" WHERE id LIKE 'pv2_%'`)
		db.Exec(`DELETE FROM "Employee" WHERE id LIKE 'pv2_%'`)
	}
	cleanup()
	t.Cleanup(func() { cleanup(); db.Close() })

	var threshold float64
	if err := db.Get(&threshold, `SELECT "quoteThreshold" FROM "PurchasePolicy" WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	db.MustExec(`INSERT INTO "Employee" (id, name, username, password, role, status) VALUES
		('pv2_b', 'pv2_b', 'pv2_b', 'x', 'TECHNICIAN', 'ACTIVE'),
		('pv2_m', 'pv2_m', 'pv2_m', 'x', 'MONITOR', 'ACTIVE')`)
	db.MustExec(`INSERT INTO "Supplier" (id, "companyName", "ownerName", phone) VALUES
		('pv2_s1', 'مورد أول', 'أ', '0'), ('pv2_s2', 'مورد ثانٍ', 'ب', '0')`)
	big, small := threshold+1000, threshold/2
	// p1: كبير بعرض واحد ← يظهر · p2: كبير بعرضين ← لا · p3: صغير، بلا موافقة سابقة وبلا مورد
	// p4: موافقة سابقة من المراقب ← لا شيء
	db.MustExec(`INSERT INTO "ProcurementRequest" (id, code, "requestedById", status, "totalCost", "supplierId",
			"fulfilledById", "fulfilledAt", "decidedById", "decidedAt") VALUES
		('pv2_p1', 'PV2-1', 'pv2_b', 'FULFILLED', $1, 'pv2_s1', 'pv2_b', now() AT TIME ZONE 'UTC' - interval '1 day', 'pv2_m', now() AT TIME ZONE 'UTC' - interval '2 days'),
		('pv2_p2', 'PV2-2', 'pv2_b', 'FULFILLED', $1, 'pv2_s1', 'pv2_b', now() AT TIME ZONE 'UTC' - interval '1 day', 'pv2_m', now() AT TIME ZONE 'UTC' - interval '2 days'),
		('pv2_p3', 'PV2-3', 'pv2_b', 'FULFILLED', $2, NULL, 'pv2_b', now() AT TIME ZONE 'UTC' - interval '1 hour', 'pv2_b', now() AT TIME ZONE 'UTC' - interval '1 hour'),
		('pv2_p4', 'PV2-4', 'pv2_b', 'FULFILLED', $2, 'pv2_s2', 'pv2_b', now() AT TIME ZONE 'UTC' - interval '1 hour', 'pv2_m', now() AT TIME ZONE 'UTC' - interval '3 hours')`,
		big, small)
	db.MustExec(`UPDATE "ProcurementRequest" SET "decidedAt" = "fulfilledAt" WHERE id = 'pv2_p3'`)
	db.MustExec(`INSERT INTO "ProcurementQuote" (id, "procurementId", "supplierId", "totalPrice", chosen) VALUES
		('pv2_q1', 'pv2_p1', 'pv2_s1', $1, true),
		('pv2_q2', 'pv2_p2', 'pv2_s1', $1, true), ('pv2_q3', 'pv2_p2', 'pv2_s2', $1, false)`, big)
	db.MustExec(`INSERT INTO "OnDemandTool" (id, name, barcode, "totalQuantity", "availableQuantity") VALUES ('pv2_tool', 'مثقب اختبار', 'PV2-BC', 1, 1)`)
	db.MustExec(`INSERT INTO "ToolRequest" (id, "employeeId", "toolId", reason, "requestedAt") VALUES
		('pv2_t1', 'pv2_b', 'pv2_tool', 'تالفة', now() AT TIME ZONE 'UTC' - interval '5 days'),
		('pv2_t2', 'pv2_b', 'pv2_tool', 'ضائعة', now() AT TIME ZONE 'UTC' - interval '1 day')`)
	// t3 عهدة سُلّمت قبل ٣ أيام وتنتظر التدقيق · t4 سُلّمت اليوم (ما تطلع)
	db.MustExec(`INSERT INTO "ToolRequest" (id, "employeeId", "toolId", reason, status, "requestedAt", "approvedAt", "returnRequestedAt") VALUES
		('pv2_t3', 'pv2_b', 'pv2_tool', 'عهدة', 'APPROVED', now() AT TIME ZONE 'UTC' - interval '9 days', now() AT TIME ZONE 'UTC' - interval '9 days', now() - interval '3 days'),
		('pv2_t4', 'pv2_b', 'pv2_tool', 'عهدة', 'APPROVED', now() AT TIME ZONE 'UTC' - interval '9 days', now() AT TIME ZONE 'UTC' - interval '9 days', now() - interval '2 hours')`)

	s := &MoneyAuditService{db: db}
	sec := s.procurementV2(time.Now().AddDate(0, 0, -30), time.Now().AddDate(0, 0, 1))
	got := map[string][]string{}
	for _, c := range sec.Checks {
		for _, it := range c.Items {
			if len(it.Ref) > 4 && (it.Ref[:4] == "PV2-" || it.Ref == "pv2_b") {
				got[c.Key] = append(got[c.Key], it.Ref)
			}
		}
	}
	want := map[string][]string{
		"pur_v2_two_quotes":          {"PV2-1"},
		"pur_v2_no_prior_approval":   {"PV2-3"},
		"pur_v2_no_supplier":         {"PV2-3"},
		"tools_v2_stale_requests":    {"pv2_b"},
		"tools_v2_return_unverified": {"pv2_b"},
	}
	for k, w := range want {
		if len(got[k]) != len(w) || got[k][0] != w[0] {
			t.Fatalf("%s: المتوقع %v، والناتج %v", k, w, got[k])
		}
	}
}
