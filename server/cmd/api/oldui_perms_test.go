package main

import (
	"testing"

	"alamani/internal/apps/oldui"
	"alamani/internal/core"
)

// TestRule_OldUI_NoPermForEveryone: صلاحية قديمة ما تنفتح بفعل ينطي لكل موظف (SelfOnly/Authenticated) —
// وإلا الشاشة تطلع للكل (چان «مكتب الجودة» يطلع لكل موظف من «يسجّل شكوى»).
func TestRule_OldUI_NoPermForEveryone(t *testing.T) {
	for perm, acts := range oldui.PermActions() {
		for _, a := range acts {
			d, ok := core.Lookup(core.Action(a))
			if !ok {
				t.Errorf("%s ← %s: فعل مو معروف", perm, a)
				continue
			}
			if d.SelfOnly || d.Authenticated {
				t.Errorf("%s ← %s: فعل لكل موظف — يفتح الشاشة للكل", perm, a)
			}
		}
	}
}
