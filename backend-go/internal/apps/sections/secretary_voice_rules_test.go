package sections

import (
	"reflect"
	"testing"

	"staffmange-api/internal/core"
)

// (دازاي 12-07) وضع صوت كمال بنفس حارس «اسمع» و«الرسالة»: المدير والمالك بس، والباقي 404.
func TestSecretaryVoiceModeRules(t *testing.T) {
	p := core.NewPolicies()
	for _, a := range New() {
		for act, r := range a.Policies() {
			p.Register(act, r)
		}
	}
	base, ok := p.Rule("secretary.post_speak")
	if !ok {
		t.Fatal("secretary.post_speak مو مسجّل")
	}
	base.Label = ""
	tech := &core.Actor{ID: "t", Role: "TECHNICIAN", Perms: map[string]bool{"secretary": true}}
	admin := &core.Actor{ID: "a", Role: "ADMIN"}
	owner := &core.Actor{ID: "o", Role: "OWNER"}
	for _, act := range []core.Action{"secretary.get_voice_mode", "secretary.put_voice_mode", "secretary.post_speak", "secretary.post_message"} {
		r, ok := p.Rule(act)
		if !ok {
			t.Fatalf("%s مو مسجّل", act)
		}
		r.Label = ""
		if r.Check != nil || !reflect.DeepEqual(r, base) {
			t.Errorf("%s لازم نفس حارس speak: %+v", act, r)
		}
		if p.Simulate(tech, act) || p.Simulate(nil, act) {
			t.Errorf("%s: الموظف أو بلا دخول لازم يترفض (404)", act)
		}
		if !p.Simulate(admin, act) || !p.Simulate(owner, act) {
			t.Errorf("%s: المدير والمالك يعبرون", act)
		}
	}
}
