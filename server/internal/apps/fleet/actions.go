package fleet

import (
	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

const noUnit = "سيارات الشركة كلها — مو مربوطة بوحدة"

var (
	// ٧ الصلاحيات (FLEET.md). الرفض = 404.
	ActUse     = core.Define(core.ActionDef{Code: "fleet.use", LabelAr: "يبدي مشواره بسيارة الشركة وينهيه، ويسجّل تعبئة الوقود بوصل", Kinds: []core.Kind{core.Staff}, Unscoped: noUnit})
	ActManage  = core.Define(core.ActionDef{Code: "fleet.manage", LabelAr: "إداري السيارات: السيارات وورقها، الصيانة والزيت، التقييم اليومي، وبدء مشوار بسيارة صيانتها فايتة بسبب", Unscoped: noUnit})
	ActWash    = core.Define(core.ActionDef{Code: "fleet.wash", LabelAr: "عامل الغسل: يأشّر «تم الغسل» للسيارة مرة باليوم (والتراجع بنفس اليوم)", Unscoped: noUnit})
	ActMonitor = core.Define(core.ActionDef{Code: "fleet.monitor", LabelAr: "يشوف السيارات والمشاوير والسجل والتنبيهات (قراءة بس — المراقب)", Unscoped: noUnit})
)

func init() {
	profile.RegisterMenu(profile.MenuItem{Key: "trips", LabelAr: "مشاويري", Icon: "car", Path: "/me/trips", Order: 38, Action: ActUse})
}
