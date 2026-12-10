package oldui_test

import (
	"context"
	"testing"

	"alamani/internal/apps/bookings"
	"alamani/internal/apps/files"
	"alamani/internal/apps/finance"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/oldui"
	"alamani/internal/apps/services"
	"alamani/internal/apps/settings"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// فاتورة الليدر من الشاشة القديمة = إفادة: نفس معادلة القديم بأسعار v2، ليدر الحجز بس، وحكم المحاسب يروح لتدقيق v2.
func TestOldUILeaderStatement(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		notifications.Mount(rt, notifications.NewService(e.DB))
		settings.Mount(rt, &settings.Service{DB: e.DB})
		services.Mount(rt, services.New(e.DB))
		fl := files.New(e.DB, t.TempDir())
		bookings.Mount(rt, bookings.New(e.DB, wf, fl))
		finance.Mount(rt, finance.New(e.DB, wf, fl))
		oldui.Mount(rt, oldui.New(e.DB, e.Eng))
	})
	O, ctx := e.Owner, context.Background()
	own := e.OwnerActor()
	acc, accTok := e.Staff("acct", "محاسب")
	r := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "acct", "nameAr": "محاسب", "actions": []string{"finance.audit"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/grants", map[string]any{"accountId": acc, "roleId": r, "scope": "global", "startDate": apptest.Day(0), "reason": "اختبار"})
	leader, leadTok := e.Staff("lead", "ليدر")
	_, otherTok := e.Staff("other", "فني ثاني")

	sv := services.New(e.DB)
	cam, _ := sv.Create(ctx, own, services.SvcIn{Code: "cctv", NameAr: "كاميرات مراقبة", Category: "cctv"})
	it, _ := sv.AddItem(ctx, own, cam, services.ItemIn{Code: "dome", NameAr: "كاميرا دوم", Mode: "per_unit"})
	sv.SetPrice(ctx, own, it, services.PriceIn{Params: services.Params{Amount: 15000}, From: apptest.Day(0), Reason: "سعر الاختبار"})
	free := e.Must(O, 201, "POST", "/api/v1/settings/manage/free_work_reasons", map[string]any{"code": "warranty", "nameAr": "ضمان"})["id"].(string)

	var cust, kind, bk string
	tx, _ := e.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	if err := tx.QueryRow(`INSERT INTO settings_items (kind, code, name_ar) VALUES ('booking_kinds', 'new', 'جديد') RETURNING id`).Scan(&kind); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(`INSERT INTO customers (kind, name, phone) VALUES ('person', 'زبون تجربة حسن علي', '07701234567') RETURNING id`).Scan(&cust); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(`INSERT INTO bookings (customer_id, kind_id, status, appointment, shift, start_min, duration_minutes, done_at, total)
		VALUES ($1, $2, 'done', current_date, 'morning', 600, 60, now(), 60000) RETURNING id`, cust, kind).Scan(&bk); err != nil {
		t.Fatal(err)
	}
	tx.Exec(`INSERT INTO booking_crew (booking_id, account_id, role, assigned_by) VALUES ($1, $2, 'leader', $3)`, bk, leader, own.ID)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	cat := e.Must(leadTok, 200, "GET", "/api/v1/old/system-price-catalog", nil)["list"].([]any)
	if len(cat) != 1 || cat[0].(map[string]any)["category"] != "install" || cat[0].(map[string]any)["value"].(float64) != 15000 {
		t.Fatalf("TestRule_OldUI_LeaderCatalogFromV2: %v", cat)
	}
	items := []map[string]any{{"systemName": "كاميرات مراقبة", "itemName": "كاميرا دوم", "count": 4, "heightMeters": 6, "key": "x"}}
	est := e.Must(leadTok, 200, "POST", "/api/v1/old/leader-invoices/estimate", map[string]any{"items": items})
	// 4 × 15000 × 1.3 = 78000 (فوگ الحد الأدنى 4 × 14000 = 56000)
	if est["executionCost"].(float64) != 78000 || est["totalDeviceCount"].(float64) != 4 {
		t.Fatalf("TestRule_OldUI_LeaderOldFormula: %v", est)
	}
	body := map[string]any{"bookingId": bk, "systems": []string{"كاميرات مراقبة"}, "items": items,
		"materials": []map[string]any{{"name": "كيبل (تجربة)", "quantity": 10, "unitPrice": 500, "profitPerUnit": 100}}, "discountValue": 4000}
	e.Expect(otherTok, 404, "POST", "/api/v1/old/leader-invoices", body, "TestRule_OldUI_LeaderOnlyOwnBooking")
	st := e.Must(leadTok, 201, "POST", "/api/v1/old/leader-invoices", body)
	if st["netTotal"].(float64) != 78000+6000-4000 || st["status"] != "PENDING" {
		t.Fatalf("TestRule_OldUI_LeaderStatementTotals: %v", st)
	}
	e.Expect(leadTok, 400, "POST", "/api/v1/old/leader-invoices", body, "TestRule_OldUI_LeaderOneStatementPerBooking")
	if _, err := e.DB.Exec(`DELETE FROM oldui_leader_statements`); err == nil {
		t.Error("TestRule_OldUI_LeaderStatementNoDelete")
	}
	if l := e.Must(otherTok, 200, "GET", "/api/v1/old/leader-invoices", nil)["list"].([]any); len(l) != 0 {
		t.Errorf("TestRule_OldUI_LeaderStatementsMine: %v", l)
	}
	e.Expect(leadTok, 404, "GET", "/api/v1/old/leader-invoices/page?tab=ALL&page=1&perPage=20", nil, "TestRule_OldUI_LeaderPageNeedsAudit")
	pg := e.Must(accTok, 200, "GET", "/api/v1/old/leader-invoices/page?tab=AUDIT&page=1&perPage=20", nil)
	if pg["total"].(float64) != 1 {
		t.Fatalf("page: %v", pg)
	}
	// حكم المحاسب = تدقيق v2 على الحجز (المتوقع من بنود الحجز، مو من الإفادة)
	a := e.Must(accTok, 200, "PUT", "/api/v1/old/leader-invoices/"+st["id"].(string)+"/audit", map[string]any{"verdict": "MISMATCH", "note": "المستلم أقل من الإفادة", "auditedAmount": 60000})
	if a["auditVerdict"] != "MISMATCH" || a["auditedAmount"].(float64) != 60000 {
		t.Fatalf("TestRule_OldUI_LeaderVerdictInV2: %v", a)
	}
	var v string
	e.DB.QueryRow(`SELECT verdict FROM booking_audits WHERE booking_id = $1`, bk).Scan(&v)
	if v != "mismatch" {
		t.Errorf("v2 audit: %q", v)
	}

	// المجاني: الصافي صفر وسبب من القائمة
	var bk2 string
	e.DB.QueryRow(`INSERT INTO bookings (customer_id, kind_id, status, appointment, shift, start_min, duration_minutes, done_at) VALUES ($1, $2, 'new', current_date, 'morning', 600, 60, NULL) RETURNING id`, cust, kind).Scan(&bk2)
	tx, _ = e.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	tx.Exec(`UPDATE bookings SET status = 'done', done_at = now() WHERE id = $1`, bk2)
	tx.Exec(`INSERT INTO booking_crew (booking_id, account_id, role, assigned_by) VALUES ($1, $2, 'leader', $3)`, bk2, leader, own.ID)
	tx.Commit()
	body["bookingId"], body["isFree"] = bk2, true
	e.Expect(leadTok, 400, "POST", "/api/v1/old/leader-invoices", body, "TestRule_OldUI_LeaderFreeNeedsReason")
	body["freeReasonId"] = free
	if f := e.Must(leadTok, 201, "POST", "/api/v1/old/leader-invoices", body); f["netTotal"].(float64) != 0 || f["freeReasonLabel"] != "ضمان" {
		t.Errorf("TestRule_OldUI_LeaderFreeZero: %v", f)
	}
}
