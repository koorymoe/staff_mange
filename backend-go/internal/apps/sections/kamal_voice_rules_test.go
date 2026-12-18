package sections

import (
	"testing"

	"staffmange-api/internal/core"
)

// (ع 12-18) شاشة «الصوت» بكمال: المالك بس — المدير والموظف وبلا دخول يترفضون (404).
func TestKamalVoiceSettingsOwnerOnly(t *testing.T) {
	p := core.NewPolicies()
	for _, a := range New() {
		for act, r := range a.Policies() {
			p.Register(act, r)
		}
	}
	tech := &core.Actor{ID: "t", Role: "TECHNICIAN", Perms: map[string]bool{"secretary": true}}
	admin := &core.Actor{ID: "a", Role: "ADMIN"}
	owner := &core.Actor{ID: "o", Role: "OWNER"}
	for _, act := range []core.Action{"secretary.get_voice_settings", "secretary.put_voice_settings", "secretary.get_voices", "secretary.get_voices_by_id_preview", "secretary.post_voice_test"} {
		r, ok := p.Rule(act)
		if !ok {
			t.Fatalf("%s مو مسجّل", act)
		}
		if !r.OwnerOnly || r.Label == "" {
			t.Errorf("%s لازم OwnerOnly بوصف: %+v", act, r)
		}
		if p.Simulate(tech, act) || p.Simulate(nil, act) || p.Simulate(admin, act) {
			t.Errorf("%s: غير المالك لازم يترفض", act)
		}
		if !p.Simulate(owner, act) {
			t.Errorf("%s: المالك يعبر", act)
		}
	}
}
