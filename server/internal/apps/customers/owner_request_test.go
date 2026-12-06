package customers_test

import (
	"testing"

	"alamani/internal/apps/customers"
	"alamani/internal/apps/notifications"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// مراجعة الهجوم L41: المالك (بلا كرسي) يدمج ويقترح VIP — ينحسم بنفس اللحظة، مو «ما ماسك كرسي».
func TestFix_L41_OwnerRequestsWithoutSeat(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		notifications.Mount(rt, notifications.NewService(e.DB))
		customers.Mount(rt, customers.New(e.DB, wf))
	})
	O := e.Owner
	u := e.Unit("bookings")
	e.Must(O, 200, "POST", "/api/v1/org/versions/"+u["_version"]+"/activate", nil)
	cust := func(name, phone string) string {
		return e.Must(O, 201, "POST", "/api/v1/customers", map[string]any{"kind": "person", "name": name, "phone": phone})["id"].(string)
	}
	orig, dup := cust("أحمد علي حسين كاظم", "07701111111"), cust("احمد علي حسين كاظم", "07701111112")
	e.Expect(O, 201, "POST", "/api/v1/customers/"+dup+"/merge", map[string]string{"into": orig, "reason": "نفس الشخص"}, "TestFix_L41_OwnerMerge")
	e.Expect(O, 201, "POST", "/api/v1/customers/"+orig+"/vip", map[string]any{"add": true, "title": "وزير", "reason": "شخصية مهمة"}, "TestFix_L41_OwnerVIP")
	var merged, vip bool
	e.DB.QueryRow(`SELECT merged_into IS NOT NULL FROM customers WHERE id = $1`, dup).Scan(&merged)
	e.DB.QueryRow(`SELECT vip FROM customers WHERE id = $1`, orig).Scan(&vip)
	if !merged || !vip {
		t.Errorf("TestFix_L41: طلب المالك ينحسم بنفس اللحظة — مدموج %v، VIP %v", merged, vip)
	}
}
