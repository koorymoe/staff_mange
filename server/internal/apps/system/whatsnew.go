package system

import (
	_ "embed"
	"net/http"
	"regexp"
	"strings"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// «شنو الجديد» (طلب الوكيل اللي وافق عليه المالك 11-10: «سجل تحديثات النظام… يفيد المالك والكادر يعرفون التحديثات»).
// الملف مكتوب باليد بلغة الموظف ومدموج بالبرنامج — نفس النسخة اللي شغالة.

//go:embed whatsnew.md
var whatsNewMD string

// SelfOnly: لكل موظف تلقائياً ويطلع بصلاحياته (حتى الصفحة تبين) — الملف نفسه للكل، ماكو بيانات أشخاص.
var ActWhatsNew = core.Define(core.ActionDef{Code: "system.whats_new", LabelAr: "يشوف «شنو الجديد» بالنظام", Kinds: []core.Kind{core.Staff}, SelfOnly: true})

type NewsDay struct {
	Date  string   `json:"date"`
	Items []string `json:"items"`
}

var dayRe = regexp.MustCompile(`^## (\d{4}-\d{2}-\d{2})\s*$`)

// WhatsNew يقرا الملف: «## التاريخ» وتحته «- سطر». الأحدث أول (مثل ما مكتوب).
func WhatsNew() []NewsDay {
	out := []NewsDay{}
	for _, line := range strings.Split(whatsNewMD, "\n") {
		line = strings.TrimRight(line, " \r")
		if m := dayRe.FindStringSubmatch(line); m != nil {
			out = append(out, NewsDay{Date: m[1], Items: []string{}})
			continue
		}
		if strings.HasPrefix(line, "- ") && len(out) > 0 {
			out[len(out)-1].Items = append(out[len(out)-1].Items, strings.TrimPrefix(line, "- "))
		}
	}
	return out
}

func MountWhatsNew(rt *core.Router) {
	rt.Handle("GET /api/v1/whats-new", ActWhatsNew, func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, http.StatusOK, map[string]any{"list": WhatsNew()})
	})
}
