package regulations

import (
	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

var (
	// REGULATIONS.md ٣ — الرفض = 404.
	ActRead   = core.Define(core.ActionDef{Code: "regulations.read", LabelAr: "يقرا لائحة العمل ويوافق على نصها الحالي", Kinds: []core.Kind{core.Staff}, SelfOnly: true})
	ActManage = core.Define(core.ActionDef{Code: "regulations.manage", LabelAr: "يعدّل نص لائحة العمل (فقرات ومواد) ويشوف منو وافق — أي تعديل يطلب موافقة جديدة من الكل", Kinds: []core.Kind{core.Staff}, GlobalOnly: true})
)

func init() {
	profile.RegisterMenu(profile.MenuItem{Key: "regulations", LabelAr: "لائحة العمل", Icon: "book", Path: "/me/regulations", Order: 44, Action: ActRead})
}
