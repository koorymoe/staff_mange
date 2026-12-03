package stock

import (
	"alamani/internal/apps/settings"
	"alamani/internal/core"
)

const noUnit = "كتالوج المنتجات للشركة كلها"

var (
	// كتالوج المنتجات (الاسم والموديل والوحدة والسعر الافتراضي) — بيانات مرجعية لعروض الأسعار. الرصيد مو هنا.
	ActCatalog = core.Define(core.ActionDef{Code: "stock.catalog", LabelAr: "يشوف كتالوج المنتجات (بلا الرصيد) — بيانات مرجعية لعروض الأسعار", Kinds: []core.Kind{core.Staff}, Authenticated: true})
	ActView    = core.Define(core.ActionDef{Code: "stock.view", LabelAr: "يشوف رصيد المخزن بكل المواقع وحركاته", Unscoped: noUnit})
	ActManage  = core.Define(core.ActionDef{Code: "stock.products", LabelAr: "يدير المنتجات والمواد والمواقع (ماكو حذف — إيقاف بسبب)", Unscoped: noUnit})
	// ٢.٣ صلاحية الموقع بالدور: الحركة مربوطة بوحدة الموقع، والنطاق من المنحة.
	ActMove = core.Define(core.ActionDef{Code: "stock.move", LabelAr: "يسجل حركات المخزن (استلام، صرف، إرجاع، نقل، تسوية) بمواقع وحدته"})
)

func init() {
	settings.RegisterList(settings.List{Kind: "product_categories", App: "stock", LabelAr: "أصناف المنتجات والمواد"})
}
