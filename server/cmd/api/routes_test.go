package main

import (
	"testing"

	"alamani/internal/core"
)

// كل مسار بالنظام لازم إله فعل متعرّف بوصف عربي، والعام لازم يكون قليل ومقصود.
func TestEveryRouteHasAnAction(t *testing.T) {
	rt := core.NewRouter(nil, nil)
	mount(rt, build(nil, ""))
	public := 0
	for _, r := range rt.Routes() {
		d, ok := core.Lookup(r.Action)
		if !ok {
			t.Errorf("%s على فعل مو متعرّف", r.Pattern)
		}
		if d.Public {
			public++
		}
	}
	// ارفعه بس ويا سبب مكتوب بوصف الفعل. 2 → 4 (12-03): واجهة شريك البروشور (bookings.partner) — بلا دخول، بس المفتاح يتفحص بالمعالج ويا حد بالدقيقة.
	// 4 → 5 (قبول 12-08): GET /api/v1/partner/governorates — نفس واجهة الشريك ونفس المفتاح والحد، يعطي رموز المحافظات.
	const maxPublic = 5
	if public > maxPublic {
		t.Errorf("مسارات عامة %d > %d", public, maxPublic)
	}
}
