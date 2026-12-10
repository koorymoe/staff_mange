package oldui_test

import (
	"context"
	"testing"

	"alamani/internal/apps/bookings"
	"alamani/internal/apps/customers"
	"alamani/internal/apps/files"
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
	role := e.Must(O, 201, "POST", "/api/v1/authz/roles", map[string]any{"code": "bk_m", "nameAr": "دور الحجوزات", "actions": []string{"bookings.view", "bookings.manage", "customers.view", "customers.manage"}})["id"].(string)
	e.Must(O, 201, "POST", "/api/v1/authz/position-roles", map[string]any{"positionId": member, "roleId": role, "scope": "unit"})
	omar, tok := e.Staff("omar", "عمر")
	e.Must(O, 201, "POST", "/api/v1/org/assignments", map[string]any{"accountId": omar, "positionId": member, "startDate": apptest.Day(0)})
	_, techTok := e.Staff("tech", "فني")

	e.Must(O, 201, "POST", "/api/v1/settings/manage/booking_kinds", map[string]any{"code": "install", "nameAr": "تنصيب جديد"})
	sv, own := services.New(e.DB), e.OwnerActor()
	one, _ := sv.Create(ctx, own, services.SvcIn{Code: "cam", NameAr: "كاميرات", Category: "gps"})
	it, _ := sv.AddItem(ctx, own, one, services.ItemIn{Code: "install", NameAr: "تنصيب", Mode: "per_unit"})
	sv.SetPrice(ctx, own, it, services.PriceIn{Params: services.Params{Amount: 25000}, From: apptest.Day(0), Reason: "سعر الاختبار"})
	two, _ := sv.Create(ctx, own, services.SvcIn{Code: "net", NameAr: "شبكات", Category: "gps"})
	for _, c := range []string{"a", "b"} {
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

	// الحجز: الخدمة اللي إلها بند واحد تاخذه، والنص ينحفظ بالملاحظات
	b := e.Must(tok, 201, "POST", "/api/v1/old/bookings", map[string]any{"customerId": c["id"], "serviceIds": []string{one}, "address": "بيت جده", "bookingType": "REGULAR", "priority": "URGENT"})
	if b["status"] != "PENDING" || b["priority"] != "URGENT" || b["notes"] != "العنوان: بيت جده" {
		t.Errorf("TestRule_OldUI_BookingCreate: %v", b)
	}
	// خدمة بأكثر من بند: ما نختار عن المنسّق — v2 يطلب البند
	e.Expect(tok, 400, "POST", "/api/v1/old/bookings", map[string]any{"customerId": c["id"], "serviceIds": []string{two}}, "TestRule_OldUI_NoGuessedItem")
	e.Expect(techTok, 404, "POST", "/api/v1/old/bookings", map[string]any{"customerId": c["id"], "serviceIds": []string{one}}, "الفني ما يسجل حجز")

	p := e.Must(tok, 200, "GET", "/api/v1/old/bookings/paged?bucket=pending", nil)
	if p["total"].(float64) != 1 {
		t.Errorf("محطة بانتظار التثبيت: %v", p)
	}
	cnt := e.Must(tok, 200, "GET", "/api/v1/old/bookings/station-counts", nil)
	if cnt["pending"].(float64) != 1 || cnt["all"].(float64) != 1 {
		t.Errorf("العدّادات: %v", cnt)
	}
}
