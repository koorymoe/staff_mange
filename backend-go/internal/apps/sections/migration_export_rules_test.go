package sections

import (
	"testing"

	"staffmange-api/internal/core"
)

// (دازاي 12-06) تصدير كل البيانات للنقل للجديد: المالك وحده — حتى مدير النظام
// وصاحب صلاحية الرواتب ما يوصلون (404).
func TestMigrationExportOwnerOnly(t *testing.T) {
	p := core.NewPolicies()
	for _, a := range New() {
		for act, r := range a.Policies() {
			p.Register(act, r)
		}
	}
	owner := &core.Actor{ID: "o", Role: "OWNER"}
	others := []*core.Actor{
		nil,
		{ID: "a", Role: "ADMIN"},
		{ID: "c", Role: "TECHNICIAN", Perms: map[string]bool{"company_costs": true}},
		{ID: "m", Role: "MONITOR", Perms: map[string]bool{"monitoring": true}},
	}
	for _, act := range []core.Action{"owner.get_migration_export", "owner.get_migration_manifest", "owner.get_migration_file"} {
		r, ok := p.Rule(act)
		if !ok || !r.OwnerOnly {
			t.Fatalf("%s: لازم OwnerOnly (%+v)", act, r)
		}
		if !p.Simulate(owner, act) {
			t.Errorf("%s: المالك لازم يعبر", act)
		}
		for _, a := range others {
			if p.Simulate(a, act) {
				t.Errorf("%s: %+v لازم يترفض", act, a)
			}
		}
	}
}
