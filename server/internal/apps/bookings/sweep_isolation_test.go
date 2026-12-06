package bookings_test

import (
	"context"
	"testing"

	"alamani/internal/apps/bookings"
	"alamani/internal/apps/customers"
	"alamani/internal/apps/files"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/services"
	"alamani/internal/apps/settings"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// مراجعة الهجوم L20: حجز واحد تفشل أرشفته ما يرجّع أرشفة الباقين (كل حجز بمعاملته)، والخطأ يطلع.
func TestFix_L20_SweepOneBadBookingDoesNotBlockOthers(t *testing.T) {
	var bk *bookings.Service
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		notifications.Mount(rt, notifications.NewService(e.DB))
		settings.Mount(rt, &settings.Service{DB: e.DB})
		customers.Mount(rt, customers.New(e.DB, wf))
		bk = bookings.New(e.DB, wf, files.New(e.DB, t.TempDir()))
		bookings.Mount(rt, bk)
	})
	O, ctx := e.Owner, context.Background()
	kind := e.Must(O, 201, "POST", "/api/v1/settings/manage/booking_kinds", map[string]any{"code": "new", "nameAr": "جديد"})["id"].(string)
	sv, own := services.New(e.DB), e.OwnerActor()
	svc, _ := sv.Create(ctx, own, services.SvcIn{Code: "cctv", NameAr: "كاميرات", Category: "cctv", SLAHours: 24})
	item, _ := sv.AddItem(ctx, own, svc, services.ItemIn{Code: "install", NameAr: "تنصيب", Mode: "fixed"})
	if _, err := sv.SetPrice(ctx, own, item, services.PriceIn{Params: services.Params{Amount: 50000}, From: apptest.Day(0), Reason: "سعر"}); err != nil {
		t.Fatal(err)
	}
	cust := e.Must(O, 201, "POST", "/api/v1/customers", map[string]any{"kind": "person", "name": "أحمد علي حسين كاظم", "phone": "07701234567"})["id"].(string)
	var waiting []string
	for _, addr := range []string{"بيت ١", "بيت ٢"} {
		id := e.Must(O, 201, "POST", "/api/v1/bookings", map[string]any{"customerId": cust, "kindId": kind, "address": map[string]string{"text": addr},
			"services": []map[string]any{{"serviceId": svc, "lines": []map[string]any{{"item": "install", "qty": 1}}}}})["id"].(string)
		e.Must(O, 200, "POST", "/api/v1/bookings/"+id+"/wait", map[string]any{"reason": "ما يرد"})
		waiting = append(waiting, id)
	}
	tx, _ := e.DB.Begin()
	tx.Exec(`SET LOCAL session_replication_role = replica`)
	if _, err := tx.Exec(`UPDATE bookings SET waiting_since = waiting_since - interval '6 days' WHERE id = ANY($1::uuid[])`, "{"+waiting[0]+","+waiting[1]+"}"); err != nil {
		t.Fatal(err)
	}
	tx.Commit()
	// الحجز الأول أرشفته تفشل (مثل خطأ بصف وحده)
	if _, err := e.DB.Exec(`CREATE FUNCTION test_break_one() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN IF NEW.id = '` + waiting[0] + `' AND NEW.status = 'cancelled' THEN RAISE EXCEPTION 'عطل تجربة'; END IF; RETURN NEW; END $$;
		CREATE TRIGGER test_break_one BEFORE UPDATE ON bookings FOR EACH ROW EXECUTE FUNCTION test_break_one()`); err != nil {
		t.Fatal(err)
	}
	r, err := bk.Sweep(ctx)
	if err == nil {
		t.Error("فشل الحجز الأول لازم يطلع بالخطأ")
	}
	var st0, st1 string
	e.DB.QueryRow(`SELECT status FROM bookings WHERE id = $1`, waiting[0]).Scan(&st0)
	e.DB.QueryRow(`SELECT status FROM bookings WHERE id = $1`, waiting[1]).Scan(&st1)
	if st0 != "waiting" || st1 != "cancelled" || r.Archived != 1 {
		t.Errorf("TestFix_L20: الأول %s، الثاني %s، انأرشف %d", st0, st1, r.Archived)
	}
}
