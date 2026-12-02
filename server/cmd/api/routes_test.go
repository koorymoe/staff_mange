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
	const maxPublic = 2 // ارفعه بس ويا سبب مكتوب بوصف الفعل
	if public > maxPublic {
		t.Errorf("مسارات عامة %d > %d", public, maxPublic)
	}
}
