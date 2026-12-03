package services

import (
	"alamani/internal/apps/settings"
	"alamani/internal/core"
)

const noUnit = "كتالوج الشركة — مو مربوط بوحدة"

var (
	// الكتالوج بيانات مرجعية (الحجز وعرض السعر وتطبيق الزبون يختارون منه).
	ActView = core.Define(core.ActionDef{Code: "services.view", LabelAr: "يشوف الخدمات وأسعارها الحالية (بيانات مرجعية)", Kinds: []core.Kind{core.Staff, core.Agent, core.Customer, core.Partner}, Authenticated: true})
	// ١.٢ العضو يدير الخدمات، والأسعار للرئيس والنائب.
	ActManage = core.Define(core.ActionDef{Code: "services.manage", LabelAr: "يضيف ويعدّل الخدمات وإعداداتها وبنود أسعارها (بلا الأسعار نفسها)", Unscoped: noUnit})
	ActPrices = core.Define(core.ActionDef{Code: "services.manage_prices", LabelAr: "يحط أسعار الخدمات (بتاريخ سريان) — رئيس ونائب التقنيين والخدمات", Unscoped: noUnit})
)

func init() {
	settings.RegisterList(settings.List{Kind: "skills", App: "services", LabelAr: "مهارات الفنيين"})
}
