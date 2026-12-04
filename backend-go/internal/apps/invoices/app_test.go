package invoices

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"staffmange-api/internal/core"
)

// (12-04 بلاغ #69) الفني الي صار ليدر حجز (ليدر مهمته — مو ليدر عام) يسوي فاتورة
// **هذا الحجز** وكلفتها، وحجز غيره لا. چان يطلعله «باقي عليك الفاتورة» و٤٠٣ عند الحفظ.
func TestBookingLeaderPaperwork(t *testing.T) {
	app := New(Deps{
		IsBookingManager: func(e, b string) (bool, error) { return e == "sm" && b == "b1", nil },
		IsBookingLeader:  func(e, b string) (bool, error) { return e == "tech" && b == "b1", nil },
	})
	pol := core.NewPolicies()
	for act, r := range app.Policies() {
		pol.Register(act, r)
	}
	allowed := func(a *core.Actor, act core.Action, body string) bool {
		r := httptest.NewRequest(http.MethodPost, "/api/leader-invoices", strings.NewReader(body))
		return pol.Allowed(a, act, r)
	}
	tech := &core.Actor{ID: "tech", Role: "TECHNICIAN", Perms: map[string]bool{}}
	other := &core.Actor{ID: "x", Role: "TECHNICIAN", Perms: map[string]bool{}}
	sm := &core.Actor{ID: "sm", Role: "SERVICE_MANAGER", Perms: map[string]bool{}}
	coord := &core.Actor{ID: "c", Role: "TECHNICIAN", Perms: map[string]bool{"invoice_internal": true}}
	coster := &core.Actor{ID: "k", Role: "TECHNICIAN", Perms: map[string]bool{"execution_cost": true}}
	b1, b2 := `{"bookingId":"b1","items":[]}`, `{"bookingId":"b2","items":[]}`
	cases := []struct {
		name string
		a    *core.Actor
		act  core.Action
		body string
		want bool
	}{
		{"TestRule_69_LeaderOfBookingInvoices (ليدر هذا الحجز يفوتره)", tech, "invoices.create", b1, true},
		{"TestRule_69_OnlyThisBooking (وحجز ثاني لا)", tech, "invoices.create", b2, false},
		{"فني غريب ما يفوتر", other, "invoices.create", b1, false},
		{"مسؤول خدمة الحجز (مثل قبل)", sm, "invoices.create", b1, true},
		{"TestRule_69_LeaderOfBookingEstimates (ليدر الحجز يحسب كلفته)", tech, "invoices.estimate", b1, true},
		{"الحساب لحجز ثاني لا", tech, "invoices.estimate", b2, false},
		{"الحساب بلا حجز لفني عادي لا", other, "invoices.estimate", `{"items":[]}`, false},
		{"صاحب صلاحية الكلفة يحسب بلا حجز (مثل قبل)", coster, "invoices.estimate", `{"items":[]}`, true},
		{"TestRule_69_LeaderOfInternalBooking (ليدر الحجز الداخلي يفوتره)", tech, "invoices.create_internal", b1, true},
		{"الداخلي لحجز ثاني لا", tech, "invoices.create_internal", b2, false},
		{"صاحب الفاتورة الداخلية (مثل قبل)", coord, "invoices.create_internal", b2, true},
	}
	for _, c := range cases {
		if got := allowed(c.a, c.act, c.body); got != c.want {
			t.Errorf("%s: %v (المتوقع %v)", c.name, got, c.want)
		}
	}
}
