package remotehours

import (
	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

var (
	// ٧.١ ما تنعطى بالمنصب — منحة مباشرة لشخص بس (DirectOnly). وبياناتها سجلاته هو بس (Unscoped).
	ActTrack = core.Define(core.ActionDef{Code: "remotehours.track", LabelAr: "يحسب ساعات شغله من البيت (عدّاد)، ويشوف خطته وفلوسها",
		Unscoped: "عدّاد الشخص نفسه — المعالج يشتغل على سجلاته هو بس", DirectOnly: "ساعات البيت ما تنعطى بالمنصب — بصلاحية يدوية (دازاي 11-01)"})
	// المالك بس (STRUCTURE: ساعات البيت للمالك) — بيها سعر الساعة (فلوس).
	ActManage = core.Define(core.ActionDef{Code: "remotehours.manage", LabelAr: "يدير ساعات البيت: الخطة والسعر، الجلسات، موعد سكّة الفترة، والإكسل", OwnerOnly: true})
)

func init() {
	profile.RegisterMenu(profile.MenuItem{Key: "remote", LabelAr: "ساعات البيت", Icon: "home", Path: "/me/remote", Order: 16, Action: ActTrack})
}
