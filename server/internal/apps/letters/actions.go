package letters

import (
	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

var (
	// LETTERS.md ٣ — الرفض = 404.
	ActSend   = core.Define(core.ActionDef{Code: "letters.send", LabelAr: "كتاب رسمي للإدارة: يقدّم ويشوف الجواب ويطبع الموافق عليه", Kinds: []core.Kind{core.Staff}, SelfOnly: true})
	ActDecide = core.Define(core.ActionDef{Code: "letters.decide", LabelAr: "صندوق الكتب الرسمية: يوافق أو يرفض بسبب", Kinds: []core.Kind{core.Staff}, GlobalOnly: true})
)

func init() {
	profile.RegisterMenu(profile.MenuItem{Key: "letters", LabelAr: "كتاب رسمي", Icon: "mail", Path: "/me/letters", Order: 29, Action: ActSend})
}
