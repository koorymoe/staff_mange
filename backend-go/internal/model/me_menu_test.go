package model

import (
	"slices"
	"testing"
)

// (دازاي 12-11) الافتراضي = ما يظهر اليوم: «دوامي» و«تقييمي» للمدير والمراقب فقط، والمالك لا شيء.
func TestMeMenuDefaults(t *testing.T) {
	if len(MeMenuPermissions) != 20 {
		t.Fatalf("بنود «أنا» = %d، المتوقع 20", len(MeMenuPermissions))
	}
	names := map[string]bool{}
	for _, p := range DefaultPermissions {
		names[p.Name] = true
	}
	for _, n := range MeMenuPermissions {
		if !names[n] {
			t.Errorf("%s ليست بـDefaultPermissions", n)
		}
	}
	if d := MeMenuDefaults("OWNER"); len(d) != 0 {
		t.Errorf("المالك ياخذ %v", d)
	}
	tech := MeMenuDefaults("TECHNICIAN")
	if len(tech) != 18 || slices.Contains(tech, "me_attendance") || slices.Contains(tech, "me_my_rating") {
		t.Errorf("الفني: %v", tech)
	}
	for _, r := range []string{"ADMIN", "MONITOR"} {
		if d := MeMenuDefaults(r); len(d) != 20 {
			t.Errorf("%s ياخذ %d", r, len(d))
		}
	}
}
