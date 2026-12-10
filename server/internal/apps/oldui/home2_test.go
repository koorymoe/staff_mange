package oldui_test

import (
	"testing"

	_ "alamani/internal/apps/agents"
	_ "alamani/internal/apps/bookings"
	_ "alamani/internal/apps/finance"
	_ "alamani/internal/apps/gps"
	_ "alamani/internal/apps/legacy"
	"alamani/internal/apps/oldui"
	_ "alamani/internal/apps/projects"
	_ "alamani/internal/apps/quality"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// بطاقات الرئيسية بالواجهة القديمة: أرقام من جداول v2، وكل بطاقة بصلاحيتها (البلا صلاحية 404 = البطاقة تختفي).
func TestOldUIHomeCards(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) { oldui.Mount(rt, oldui.New(e.DB, e.Eng)) })
	O := e.Owner
	_, stok := e.Staff("homestaff", "موظف تجربة")

	for _, p := range []string{"/files/token", "/system/switches", "/ai/agent-names", "/privacy-policy/status", "/justifications/mine", "/matrix-courier/state", "/training-center/my-exam"} {
		e.Must(stok, 200, "GET", "/api/v1/old"+p, nil)
	}
	for _, p := range []string{"/dashboard/finance-summary", "/dashboard/summary", "/dashboard/today-pulse", "/work-reports", "/work-reports/counts"} {
		e.Expect(stok, 404, "GET", "/api/v1/old"+p, nil, "TestRule_OldUI_HomeCardNeedsPerm "+p)
	}

	tx, _ := e.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	var kind, cust, bk string
	tx.QueryRow(`INSERT INTO settings_items (kind, code, name_ar) VALUES ('booking_kinds', 'install', 'تنصيب') RETURNING id`).Scan(&kind)
	tx.QueryRow(`INSERT INTO customers (kind, name, phone) VALUES ('person', 'كريم عباس الجبوري (تجربة)', '07701234567') RETURNING id`).Scan(&cust)
	if err := tx.QueryRow(`INSERT INTO bookings (customer_id, kind_id, status, appointment, shift, start_min, duration_minutes, done_at, total)
		VALUES ($1, $2, 'done', (now() AT TIME ZONE 'Asia/Baghdad')::date, 'morning', 600, 60, now(), 250000) RETURNING id`, cust, kind).Scan(&bk); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`INSERT INTO booking_reports (booking_id, round, outcome, site_cleaned, customer_informed, by_id) VALUES ($1, 1, 'complete', true, true, $2)`, bk, e.OwnerActor().ID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	f := e.Must(O, 200, "GET", "/api/v1/old/dashboard/finance-summary", nil)
	if f["completedCount"] != 1.0 || f["unverifiedCount"] != 1.0 || f["unverifiedAmount"] != 250000.0 || f["totalCollected"] != 0.0 {
		t.Errorf("TestRule_OldUI_FinanceSummaryFromV2 (المحصّل من التدقيق بس): %v", f)
	}
	if s := e.Must(O, 200, "GET", "/api/v1/old/dashboard/summary", nil); s["bookingCount"] != 1.0 || s["customerCount"] != 1.0 {
		t.Errorf("summary: %v", s)
	}
	if p := e.Must(O, 200, "GET", "/api/v1/old/dashboard/today-pulse", nil); p["todayBookings"] != 1.0 {
		t.Errorf("pulse: %v", p)
	}
	_, raw := e.Call(O, "GET", "/api/v1/old/work-reports", nil)
	_ = raw
	if c := e.Must(O, 200, "GET", "/api/v1/old/work-reports/counts", nil); c["pending"] != 1.0 {
		t.Errorf("TestRule_OldUI_WorkReportsFromV2: %v", c)
	}
}
