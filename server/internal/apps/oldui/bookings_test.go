package oldui_test

import (
	"context"
	"testing"

	"alamani/internal/apps/bookings"
	"alamani/internal/apps/customers"
	"alamani/internal/apps/files"
	_ "alamani/internal/apps/gps" // جدول الأجهزة (عدّاد GPS بصفحة الزبائن)
	"alamani/internal/apps/oldui"
	"alamani/internal/apps/services"
	"alamani/internal/apps/settings"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// الحجز والزبون من الشاشة القديمة: يمرون بخدمات v2 نفسها (القواعد والرسائل نفسها).
func TestOldUIBookings(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		settings.Mount(rt, &settings.Service{DB: e.DB})
		customers.Mount(rt, customers.New(e.DB, wf))
		services.Mount(rt, services.New(e.DB))
		bookings.Mount(rt, bookings.New(e.DB, wf, files.New(e.DB, t.TempDir())))
		oldui.Mount(rt, oldui.New(e.DB, e.Eng))
	})
	O, ctx := e.Owner, context.Background()
	u := e.Unit("bookings")
	member := e.Must(O, 201, "POST", "/api/v1/org/positions", map[string]any{"unitId": u["bookings"], "kindCode": "coordinator", "code": "bk", "nameAr": "منسق", "authorityRank": 10, "allowsMultiple": true})["id"].(string)
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "bk_m", "nameAr": "دور الحجوزات", "actions": []string{"bookings.view", "bookings.manage", "bookings.coordinate", "customers.view", "customers.manage"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": member, "roleId": role, "scope": "unit"})
	omar, tok := e.Staff("omar", "عمر")
	e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "bk_c", "nameAr": "تنسيق", "actions": []string{"bookings.coordinate"}})
	e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": omar, "positionId": member, "startDate": apptest.Day(0)})
	tech, techTok := e.Staff("tech", "فني")

	e.Must(O, 201, "POST", "/api/v1/settings/manage/booking_kinds", map[string]any{"code": "install", "nameAr": "تنصيب جديد"})
	sv, own := services.New(e.DB), e.OwnerActor()
	one, _ := sv.Create(ctx, own, services.SvcIn{Code: "cam", NameAr: "كاميرات", Category: "gps"})
	it, _ := sv.AddItem(ctx, own, one, services.ItemIn{Code: "install", NameAr: "تنصيب", Mode: "per_unit"})
	sv.SetPrice(ctx, own, it, services.PriceIn{Params: services.Params{Amount: 25000}, From: apptest.Day(0), Reason: "سعر الاختبار"})
	two, _ := sv.Create(ctx, own, services.SvcIn{Code: "net", NameAr: "شبكات", Category: "gps"})
	for _, c := range []string{"aa", "bb"} {
		x, _ := sv.AddItem(ctx, own, two, services.ItemIn{Code: c, NameAr: "بند " + c, Mode: "per_unit"})
		sv.SetPrice(ctx, own, x, services.PriceIn{Params: services.Params{Amount: 1000}, From: apptest.Day(0), Reason: "سعر"})
	}

	// الزبون: قاعدة v2 (الاسم الرباعي) توصل للشاشة القديمة كما هي
	e.Expect(tok, 400, "POST", "/api/v1/old/customers", map[string]any{"name": "علي", "phone": "07701234567", "location": "قرب الجسر"}, "TestRule_OldUI_CustomerV2Rules")
	c := e.Must(tok, 201, "POST", "/api/v1/old/customers", map[string]any{"name": "أحمد علي حسين كاظم", "phone": "07701234567", "location": "قرب الجسر"})
	if c["location"] != "قرب الجسر" || c["code"] == nil {
		t.Errorf("الزبون بشكل القديم: %v", c)
	}
	if l := e.Must(tok, 200, "GET", "/api/v1/old/customers/lookup?phone=07701234567", nil); l["id"] != c["id"] {
		t.Errorf("البحث بالهاتف: %v", l)
	}
	e.Expect(techTok, 404, "POST", "/api/v1/old/customers", map[string]any{"name": "أحمد علي حسين كاظم", "phone": "07801234567"}, "الفني ما يضيف زبون")
	pg := e.Must(tok, 200, "GET", "/api/v1/old/customers/page?q=كاظم&page=1&perPage=20", nil)
	if pg["total"].(float64) != 1 || pg["all"].(float64) < 1 || len(pg["rows"].([]any)) != 1 || pg["rows"].([]any)[0].(map[string]any)["location"] != "قرب الجسر" {
		t.Errorf("TestRule_OldUI_CustomersPage: %v", pg)
	}
	if pg = e.Must(tok, 200, "GET", "/api/v1/old/customers/page?claim=false&page=1&perPage=20", nil); pg["total"].(float64) != 0 {
		t.Errorf("TestRule_OldUI_NoFalseClaimsInV2 (ما نخترع بلاغات): %v", pg)
	}
	e.Expect(techTok, 404, "GET", "/api/v1/old/customers/page?page=1&perPage=20", nil, "الفني ما يشوف صفحة الزبائن")

	// الحجز: الخدمة اللي إلها بند واحد تاخذه، والنص ينحفظ بالملاحظات
	b := e.Must(tok, 201, "POST", "/api/v1/old/bookings", map[string]any{"customerId": c["id"], "serviceIds": []string{one}, "address": "بيت جده", "bookingType": "REGULAR", "priority": "URGENT"})
	if b["status"] != "PENDING" || b["priority"] != "URGENT" || b["notes"] != "العنوان: بيت جده" {
		t.Errorf("TestRule_OldUI_BookingCreate: %v", b)
	}
	// خدمة بأكثر من بند: ما نختار عن المنسّق — v2 يطلب البند
	e.Expect(tok, 400, "POST", "/api/v1/old/bookings", map[string]any{"customerId": c["id"], "serviceIds": []string{two}}, "TestRule_OldUI_NoGuessedItem")
	// الفورم يعرض البنود (أكثر من بند) والموظف يختار — v2 يحسب السعر منه (قرار دازاي 12-10)
	var items []any
	for _, x := range e.Must(tok, 200, "GET", "/api/v1/old/services", nil)["list"].([]any) {
		if x.(map[string]any)["id"] == two {
			items = x.(map[string]any)["v2Items"].([]any)
		}
	}
	if len(items) != 2 {
		t.Fatalf("TestRule_OldUI_ServiceItemsShown: %v", items)
	}
	b2 := e.Must(tok, 201, "POST", "/api/v1/old/bookings", map[string]any{"customerId": c["id"], "serviceIds": []string{two}, "v2Lines": map[string]any{two: []any{map[string]any{"item": "bb", "qty": 3}}}})
	var total int64
	e.DB.QueryRow(`SELECT COALESCE(sum(l.total), 0) FROM booking_lines l WHERE l.booking_id = $1`, b2["id"]).Scan(&total)
	if total != 3000 {
		t.Errorf("TestRule_OldUI_PickedItemPriced (3 × 1000): %d", total)
	}
	e.Expect(techTok, 404, "POST", "/api/v1/old/bookings", map[string]any{"customerId": c["id"], "serviceIds": []string{one}}, "الفني ما يسجل حجز")

	p := e.Must(tok, 200, "GET", "/api/v1/old/bookings/paged?bucket=pending", nil)
	if p["total"].(float64) != 2 {
		t.Errorf("محطة بانتظار التثبيت: %v", p)
	}
	cnt := e.Must(tok, 200, "GET", "/api/v1/old/bookings/station-counts", nil)
	if cnt["pending"].(float64) != 2 || cnt["all"].(float64) != 2 {
		t.Errorf("العدّادات: %v", cnt)
	}

	// ── التنسيق خطوة خطوة: تثبيت ← موعد ← ليدر = تثبيت v2 بخطوة وحدة ──
	id := b["id"].(string)
	cb := e.Must(tok, 200, "PUT", "/api/v1/old/bookings/"+id+"/confirm", map[string]any{"confirmedByName": "عمر", "adminNotes": "(تجربة)", "transferToProjects": false})
	if cb["status"] != "CONFIRMED" || cb["confirmedAt"] == nil {
		t.Errorf("TestRule_OldUI_ConfirmDraft (بالقديم يطلع مثبّت): %v", cb["status"])
	}
	var v2st string
	e.DB.QueryRow(`SELECT status FROM bookings WHERE id = $1`, id).Scan(&v2st)
	if v2st != "new" {
		t.Errorf("v2 ما يثبّت بلا موعد وكادر: %s", v2st)
	}
	if p := e.Must(tok, 200, "GET", "/api/v1/old/bookings/paged?bucket=confirmed", nil); p["total"].(float64) != 1 {
		t.Errorf("محطة تم التثبيت — بحاجة لكادر: %v", p)
	}
	e.Must(tok, 200, "PUT", "/api/v1/old/bookings/"+id+"/schedule", map[string]any{"scheduledAt": apptest.Day(2) + "T10:00"})
	e.Expect(techTok, 404, "PUT", "/api/v1/old/bookings/"+id+"/assign", map[string]any{"employeeId": tech, "role": "TECH_1"}, "الفني ما ينسّق")
	code, out := e.Call(tok, "PUT", "/api/v1/old/bookings/"+id+"/assign", map[string]any{"employeeId": tech, "role": "TECH_1"})
	e.DB.QueryRow(`SELECT status FROM bookings WHERE id = $1`, id).Scan(&v2st)
	if code == 200 {
		if v2st != "confirmed" || out["status"] != "CONFIRMED" || len(out["assignments"].([]any)) != 1 {
			t.Errorf("TestRule_OldUI_ApplyOnComplete (كمل = تثبيت v2): %s %v", v2st, out)
		}
		var applied bool
		e.DB.QueryRow(`SELECT applied_at IS NOT NULL FROM oldui_coord_drafts WHERE booking_id = $1`, id).Scan(&applied)
		if !applied {
			t.Error("المسودة لازم تتأشّر منطبقة")
		}
	} else if v2st != "new" || out["error"] == nil {
		t.Errorf("رفض v2 يوصل برسالته والمسودة تبقى: %d %v", code, out)
	}
	if _, err := e.DB.Exec(`DELETE FROM oldui_coord_drafts`); err == nil {
		t.Error("TestRule_OldUI_DraftNoDelete")
	}

	// قصة الحجز من أحداث v2، وطلب الحذف = إلغاء v2 بسبب
	h := e.Must(tok, 200, "GET", "/api/v1/old/bookings/"+id+"/history", nil)["list"].([]any)
	if len(h) == 0 || h[0].(map[string]any)["text"] == "" {
		t.Errorf("TestRule_OldUI_HistoryFromEvents: %v", h)
	}
	if tl := e.Must(tok, 200, "GET", "/api/v1/old/bookings/"+id+"/timeline", nil); tl["code"] == "" || len(tl["events"].([]any)) == 0 {
		t.Errorf("timeline: %v", tl)
	}
	e.Expect(techTok, 404, "POST", "/api/v1/old/bookings/"+b2["id"].(string)+"/delete-request", map[string]any{"reason": "الزبون ما يريد", "requestType": "CUSTOMER_CANCEL", "channel": "CALL_CENTER"}, "الفني ما يلغي")
	e.Must(tok, 200, "POST", "/api/v1/old/bookings/"+b2["id"].(string)+"/delete-request", map[string]any{"reason": "الزبون ما يريد", "requestType": "CUSTOMER_CANCEL", "channel": "CALL_CENTER"})
	var cr string
	e.DB.QueryRow(`SELECT status || ':' || cancel_reason FROM bookings WHERE id = $1`, b2["id"]).Scan(&cr)
	if cr != "cancelled:الزبون ألغى: الزبون ما يريد" {
		t.Errorf("TestRule_OldUI_DeleteIsCancel: %q", cr)
	}
}
