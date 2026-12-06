package sections

import (
	"reflect"
	"testing"

	"staffmange-api/internal/core"
)

// (دازاي 12-06 + بلاغ #73) تفاصيل الشفتات ولكل موظف بنفس قاعدة ترتيب الفلوس بالضبط،
// وتحويل «عمل داخلي للديكور» بنفس حارس تغيير نوع الحجز.
func TestShiftDetailsRulesMatchMoneyRanking(t *testing.T) {
	apps := New()
	p := core.NewPolicies()
	for _, a := range apps {
		for act, r := range a.Policies() {
			p.Register(act, r)
		}
	}
	rule := func(act core.Action) core.Rule {
		r, ok := p.Rule(act)
		if !ok {
			t.Fatalf("%s مو مسجّل", act)
		}
		r.Label = ""
		return r
	}
	same := func(a, b core.Action) {
		ra, rb := rule(a), rule(b)
		if ra.Check != nil || rb.Check != nil || !reflect.DeepEqual(ra, rb) {
			t.Errorf("%s ≠ %s: %+v / %+v", a, b, ra, rb)
		}
	}
	same("employee_stats.get_money_ranking_shift_details", "employee_stats.get_money_ranking")
	same("employee_stats.get_money_ranking_employee_details", "employee_stats.get_money_ranking")
	same("bookings.put_by_id_internal_decor", "bookings.put_by_id_type")

	tech := &core.Actor{ID: "t", Role: "TECHNICIAN", Perms: map[string]bool{"bookings": true}}
	stats := &core.Actor{ID: "s", Role: "TECHNICIAN", Perms: map[string]bool{"employee_stats": true}}
	admin := &core.Actor{ID: "a", Role: "ADMIN"}
	owner := &core.Actor{ID: "o", Role: "OWNER"}
	for _, act := range []core.Action{"employee_stats.get_money_ranking_shift_details", "employee_stats.get_money_ranking_employee_details"} {
		if p.Simulate(tech, act) {
			t.Errorf("%s: بلا employee_stats لازم يترفض (404)", act)
		}
		if p.Simulate(nil, act) {
			t.Errorf("%s: بلا دخول لازم يترفض", act)
		}
		for _, a := range []*core.Actor{stats, admin, owner} {
			if !p.Simulate(a, act) {
				t.Errorf("%s: %s لازم يعبر", act, a.ID)
			}
		}
	}
	if p.Simulate(stats, "bookings.put_by_id_internal_decor") || p.Simulate(tech, "bookings.put_by_id_internal_decor") {
		t.Error("التحويل للديكور للمالك ومدير النظام بس")
	}
	if !p.Simulate(admin, "bookings.put_by_id_internal_decor") || !p.Simulate(owner, "bookings.put_by_id_internal_decor") {
		t.Error("المالك ومدير النظام يحوّلون")
	}
}
