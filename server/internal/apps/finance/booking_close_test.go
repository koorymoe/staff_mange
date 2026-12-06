package finance_test

import (
	"testing"

	"alamani/internal/apps/finance"
	"alamani/internal/apps/notifications"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// TestFix_C43_ApprovalWithInvoiceClosesBooking (مراجعة الهجوم — الحجوزات ٥.٢ + الأموال ١.٢) الاعتماد برقم فاتورة يسكّر الحجز بنفس المعاملة:
// ما يبقى «منجز بلا فاتورة» بالورق الناقص وفحص الأرقام. الآجل/المجاني (١.٢ بلا رقم) يتسكّر «بالحسابات» — بلا رقم مزيّف،
// ويبقى «منجز» بعين الأموال (ما يطلع «انعاد فتحه» بطابور الاعتماد، وسحب اعتماده يمشي).
func TestFix_C43_ApprovalWithInvoiceClosesBooking(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		notifications.Mount(rt, notifications.NewService(e.DB))
		finance.Mount(rt, finance.New(e.DB, nil, nil))
	})
	O := e.Owner
	u := e.Unit("admin_accounts")
	pos := func(kind, code string, rank int) string {
		return e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": u["admin_accounts"], "kindCode": kind, "code": code, "nameAr": "منصب " + code, "authorityRank": rank, "allowsMultiple": true})["id"].(string)
	}
	headPos, accPos := pos("unit_manager", "acc_head", 60), pos("employee", "accountant", 10)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := func(code string, acts ...string) string {
		return e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": code, "nameAr": "دور " + code, "actions": acts})["id"].(string)
	}
	for p, r := range map[string]string{headPos: role("head", "finance.approve"), accPos: role("acc", "finance.audit")} {
		e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": p, "roleId": r, "scope": "unit"})
	}
	head, headTok := e.Staff("head", "رئيس الحسابات")
	acc, accTok := e.Staff("acc", "محاسب")
	leader, _ := e.Staff("leader", "ليدر")
	for a, p := range map[string]string{head: headPos, acc: accPos} {
		e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": a, "positionId": p, "startDate": apptest.Day(0)})
	}
	owner := e.OwnerActor().ID
	var cust, kind, svc, item, price string
	tx, _ := e.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	tx.QueryRow(`INSERT INTO settings_items (kind, code, name_ar) VALUES ('booking_kinds', 'new', 'جديد') RETURNING id`).Scan(&kind)
	tx.QueryRow(`INSERT INTO customers (kind, name, phone) VALUES ('person', 'علي حسن كاظم جواد', '07701234567') RETURNING id`).Scan(&cust)
	tx.QueryRow(`INSERT INTO services (code, name_ar, category) VALUES ('cam', 'كاميرات', 'cctv') RETURNING id`).Scan(&svc)
	tx.QueryRow(`INSERT INTO service_price_items (service_id, code, name_ar, mode) VALUES ($1, 'install', 'تنصيب', 'fixed') RETURNING id`, svc).Scan(&item)
	tx.QueryRow(`INSERT INTO service_prices (item_id, params, valid_from, reason) VALUES ($1, '{"price":100000}', current_date, 'أول سعر') RETURNING id`, item).Scan(&price)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	done := func() string {
		t.Helper()
		var id string
		tx, _ := e.DB.Begin()
		tx.Exec(`SET LOCAL session_replication_role = replica`)
		if err := tx.QueryRow(`INSERT INTO bookings (customer_id, kind_id, status, appointment, shift, start_min, duration_minutes, done_at)
			VALUES ($1, $2, 'done', current_date, 'morning', 600, 60, now()) RETURNING id`, cust, kind).Scan(&id); err != nil {
			t.Fatal(err)
		}
		tx.Exec(`INSERT INTO booking_lines (booking_id, service_id, item_code, item_name, qty, price_id, total, added_by) VALUES ($1, $2, 'install', 'تنصيب', 1, $3, 100000, $4)`, id, svc, price, owner)
		tx.Exec(`INSERT INTO booking_crew (booking_id, account_id, role, assigned_by) VALUES ($1, $2, 'leader', $3)`, id, leader, owner)
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		return id
	}
	normal, credit := done(), done()
	e.Must(accTok, 200, "PUT", "/api/v1/finance/audits/"+normal, map[string]any{"verdict": "match", "received": 100000})
	e.Must(accTok, 200, "PUT", "/api/v1/finance/audits/"+credit, map[string]any{"verdict": "match", "kind": "credit", "received": 40000})
	e.Must(headTok, 200, "POST", "/api/v1/finance/audits/"+normal+"/approve", map[string]any{"invoiceNo": "INV-9001"})
	e.Must(headTok, 200, "POST", "/api/v1/finance/audits/"+credit+"/approve", map[string]any{})
	var st, inv string
	e.DB.QueryRow(`SELECT status, COALESCE(invoice_no, '') FROM bookings WHERE id = $1`, normal).Scan(&st, &inv)
	if st != "closed" || inv != "INV-9001" {
		t.Errorf("TestFix_C43_ApprovalWithInvoiceClosesBooking: %s %q", st, inv)
	}
	var ev int
	e.DB.QueryRow(`SELECT count(*) FROM booking_events WHERE booking_id = $1 AND to_status = 'closed'`, normal).Scan(&ev)
	if ev != 1 {
		t.Errorf("التسكير بقصة الحجز: %d", ev)
	}
	var res string
	e.DB.QueryRow(`SELECT status, COALESCE(invoice_no, ''), COALESCE(resolution, '') FROM bookings WHERE id = $1`, credit).Scan(&st, &inv, &res)
	if st != "closed" || inv != "" || res != "finance" {
		t.Errorf("TestFix_C43_CreditApprovalClosesBooking: %s %q %q", st, inv, res)
	}
	for _, x := range e.Must(accTok, 200, "GET", "/api/v1/finance/audits?list=approval", nil)["list"].([]any) {
		if x.(map[string]any)["bookingId"] == credit {
			t.Errorf("TestFix_C43_CreditClosedNotStale: الآجل المسكّر طلع بطابور الاعتماد كأنه انعاد فتحه %v", x)
		}
	}
	// فحص «منجز بلا فاتورة» ما يطلع المعتمد برقم
	found := false
	for _, g := range e.Must(O, 200, "GET", "/api/v1/finance/checks", nil)["list"].([]any) {
		m := g.(map[string]any)
		if m["key"] != "done_no_invoice" {
			continue
		}
		found = true
		if items, _ := m["items"].([]any); len(items) != 0 { // ولا الآجل
			t.Errorf("TestFix_C43_NotInDoneNoInvoice: %v", items)
		}
	}
	if !found {
		t.Error("فحص «منجز بلا فاتورة» مو موجود")
	}
	// سحب اعتماد الآجل المسكّر يمشي (التدقيق مو «قديم»)
	e.Must(headTok, 200, "POST", "/api/v1/finance/audits/"+credit+"/withdraw", map[string]any{"reason": "المبلغ لازم يتراجع"})
}
