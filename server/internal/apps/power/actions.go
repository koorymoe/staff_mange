package power

import (
	"alamani/internal/apps/profile"
	"alamani/internal/apps/settings"
	"alamani/internal/core"
)

const noUnit = "المولدات واللوحات بمواقعها — مو مربوطة بوحدة بالهيكل"

// قوائم settings (القاعدة ١٤): فئات الأعطال — المدير يضيف ويوقف من «القوائم المرجعية».
const (
	KindGenFaults  = "power_gen_faults"
	KindElecFaults = "power_elec_faults"
)

var (
	// POWER.md §١٠ الصلاحيات. الرفض = 404.
	ActView     = core.Define(core.ActionDef{Code: "power.view", LabelAr: "يشوف المولدات والكهرباء: الأجهزة، المهام والتقارير، الأعطال، الوقود والكلف، ولوحة الذكاء (قراءة)", Unscoped: noUnit})
	ActManage   = core.Define(core.ActionDef{Code: "power.manage", LabelAr: "يدير المولدات والكهرباء: المواقع والمولدات واللوحات والقواطع، قوائم الفحص، خطط الإدامة والصيانة، ومهارات الكادر", Unscoped: noUnit})
	ActDispatch = core.Define(core.ActionDef{Code: "power.dispatch", LabelAr: "مشرف المولدات: يفتح المهام ويوزّعها (أو يغيّر توزيع الذكاء)، ويقبل التقارير أو يرجّعها، ويسكّر الأعطال", Unscoped: noUnit})
	ActField    = core.Define(core.ActionDef{Code: "power.field", LabelAr: "الفني الميداني: يستلم مهامه، يأشّر وصوله، يعبّي قائمة الفحص ويرفع التقرير بالصور، ويسجّل القراءات والوقود والأعطال وحركات القواطع", Kinds: []core.Kind{core.Staff}, Unscoped: noUnit})
	ActSupply   = core.Define(core.ActionDef{Code: "power.supply", LabelAr: "سلاسل توريد المولدات: الموردين والفنيين المصلحين، طلبات القطع والوقود والشغل، ومخزن القطع", Unscoped: noUnit})
)

func init() {
	settings.RegisterList(settings.List{Kind: KindGenFaults, App: "power", LabelAr: "فئات أعطال المولدات"})
	settings.RegisterList(settings.List{Kind: KindElecFaults, App: "power", LabelAr: "فئات الأعطال الكهربائية"})
	profile.RegisterMenu(profile.MenuItem{Key: "power", LabelAr: "مهامي بالمولدات", Icon: "bolt", Path: "/me/power", Order: 36, Action: ActField})
}
