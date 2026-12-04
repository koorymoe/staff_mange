package announcements

import "alamani/internal/core"

var (
	// ANNOUNCEMENTS.md ٣ — الرفض = 404.
	ActView   = core.Define(core.ActionDef{Code: "announcements.view", LabelAr: "يشوف إعلانات الشركة بالرئيسية ويأشّر «قريت» على المهم", Kinds: []core.Kind{core.Staff}, SelfOnly: true})
	ActManage = core.Define(core.ActionDef{Code: "announcements.manage", LabelAr: "ينشر إعلان للكل أو لوحدة، يخفيه، ويشوف منو قرا المهم", Kinds: []core.Kind{core.Staff}, GlobalOnly: true})
)
