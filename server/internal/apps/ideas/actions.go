package ideas

import (
	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

var (
	// IDEAS.md ٤ — الرفض = 404.
	ActSubmit = core.Define(core.ActionDef{Code: "ideas.submit", LabelAr: "«عندي فكرة»: يقترح تحسين لشغله ويشوف الرد", Kinds: []core.Kind{core.Staff}, SelfOnly: true})
	ActReview = core.Define(core.ActionDef{Code: "ideas.review", LabelAr: "يرد على أفكار موظفين وحداته خلال 48 ساعة: نطبقها / نجربها / لا وليش", Kinds: []core.Kind{core.Staff}})
)

func init() {
	profile.RegisterMenu(profile.MenuItem{Key: "ideas", LabelAr: "عندي فكرة", Icon: "lightbulb", Path: "/me/ideas", Order: 28, Action: ActSubmit})
}
