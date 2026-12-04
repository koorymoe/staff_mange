package solar

import (
	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

const noUnit = "استفسارات الطاقة الشمسية للشركة كلها — مو مربوطة بوحدة"

var (
	// SOLAR.md ٥ — الرفض = 404.
	ActInquiry  = core.Define(core.ActionDef{Code: "solar.inquiry", LabelAr: "يسجّل استفسار طاقة شمسية (أسئلة المكالمة والتقدير التقريبي) ويتابع اللي سجّلها", Kinds: []core.Kind{core.Staff}, Unscoped: noUnit})
	ActTech     = core.Define(core.ActionDef{Code: "solar.tech", LabelAr: "تقني الطاقة الشمسية: يستلم الاستفسار ويتصل بالزبون ويسجّل النتيجة", Unscoped: noUnit})
	ActVerify   = core.Define(core.ActionDef{Code: "solar.verify", LabelAr: "أبو الجودة: يتصل بالزبون ويتأكد من التقني ويسكّر الاستفسار", Unscoped: noUnit})
	ActSettings = core.Define(core.ActionDef{Code: "solar.settings", LabelAr: "جدول استهلاك الأجهزة وأسعار المنظومات حسب الحجم", GlobalOnly: true})
)

func init() {
	profile.RegisterMenu(profile.MenuItem{Key: "solar", LabelAr: "استفسار طاقة شمسية", Icon: "sun", Path: "/me/solar", Order: 39, Action: ActInquiry})
}
