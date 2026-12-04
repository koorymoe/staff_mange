package design

import (
	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

const noUnit = "صيت التصاميم للشركة كلها — المصمم يشتغل على مشاريع كل الوحدات"

var (
	// DESIGN.md ٤ — الرفض = 404.
	ActWork   = core.Define(core.ActionDef{Code: "design.work", LabelAr: "المصمم: يشوف التخصصات المكلّف بيها، يرفع شغله (ملف أو رابط) ويرسله للمراجعة", Kinds: []core.Kind{core.Staff}, Unscoped: noUnit})
	ActManage = core.Define(core.ActionDef{Code: "design.manage", LabelAr: "يفتح صيت تصاميم لمشروع، يختار التخصصات، ويكلّف المصمم بموعد", Unscoped: noUnit})
	ActReview = core.Define(core.ActionDef{Code: "design.review", LabelAr: "رئيس التصميم: يعتمد التخصص أو يرجّعه بملاحظة", Unscoped: noUnit})
)

func init() {
	profile.RegisterMenu(profile.MenuItem{Key: "my_designs", LabelAr: "تصاميمي", Icon: "pen", Path: "/me/designs", Order: 40, Action: ActWork})
}
