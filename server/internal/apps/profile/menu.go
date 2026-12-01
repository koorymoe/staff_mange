package profile

import (
	"sort"
	"sync"

	"alamani/internal/core"
)

// ═══ القائمة الدائرية للبروفايل ═══
// الضغط على صورة الموظف يفتح دائرة خيارات. كل تطبيق يسجّل خياراته هنا ويا الفعل
// المطلوب، والسيرفر يرجع بس اللي الشخص يملكه — الواجهة ما تقرر شي.

type MenuItem struct {
	Key     string      `json:"key"`
	LabelAr string      `json:"label"`
	Icon    string      `json:"icon"` // اسم أيقونة (الواجهة تختار الرسم)
	Path    string      `json:"path"` // مسار الصفحة بالواجهة
	Order   int         `json:"order"`
	Action  core.Action `json:"-"` // فاضي = للكل
}

var (
	menuMu sync.Mutex
	menu   []MenuItem
)

// RegisterMenu يضيف خيار للدائرة. الترتيب ثابت (Order) — الصلاحية تخفي بس، ما تغيّر الترتيب.
func RegisterMenu(m MenuItem) {
	menuMu.Lock()
	defer menuMu.Unlock()
	for _, x := range menu {
		if x.Key == m.Key {
			panic("profile: خيار مكرر بالقائمة: " + m.Key)
		}
	}
	menu = append(menu, m)
	sort.SliceStable(menu, func(i, j int) bool { return menu[i].Order < menu[j].Order })
}

// Menu الخيارات اللي يملكها (has يجاوب: هل يملك الفعل؟).
func Menu(has func(core.Action) bool) []MenuItem {
	menuMu.Lock()
	defer menuMu.Unlock()
	out := []MenuItem{}
	for _, m := range menu {
		if m.Action == "" || has(m.Action) {
			out = append(out, m)
		}
	}
	return out
}

func init() {
	for _, m := range []MenuItem{
		{Key: "profile", LabelAr: "ملفي", Icon: "user", Path: "/me", Order: 10, Action: "profile.view_own"},
		{Key: "positions", LabelAr: "مناصبي", Icon: "badge", Path: "/me/positions", Order: 20, Action: "org.my_positions"},
		{Key: "capabilities", LabelAr: "صلاحياتي", Icon: "shield", Path: "/me/capabilities", Order: 30, Action: "authz.my_capabilities"},
		{Key: "password", LabelAr: "كلمة السر", Icon: "key", Path: "/me/password", Order: 40, Action: "accounts.change_own_password"},
		{Key: "theme", LabelAr: "الوضع الليلي", Icon: "moon", Path: "#theme", Order: 50, Action: "profile.update_own"},
		{Key: "logout", LabelAr: "خروج", Icon: "logout", Path: "#logout", Order: 99, Action: "accounts.logout"},
	} {
		RegisterMenu(m)
	}
}
