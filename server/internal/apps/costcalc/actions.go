package costcalc

import "alamani/internal/core"

const noUnit = "حاسبة كلفة — أسعار الشركة كلها، ما مربوطة بوحدة"

var (
	// الحاسبات (نقل «حساب الكلفة» القديم 12-10): كلفة الشبكات وكلفة الكاميرات — تحسب بالسيرفر وما تحفظ شي.
	ActUse = core.Define(core.ActionDef{Code: "costcalc.use", LabelAr: "يستعمل حاسبات الكلفة (الشبكات والكاميرات) — رقم تقريبي، ما ينحفظ", Kinds: []core.Kind{core.Staff}, Unscoped: noUnit})
	// أسعار الشبكات: إضافة وتعديل وإيقاف فقرات التسعيرة (بلا حذف).
	ActPrices = core.Define(core.ActionDef{Code: "costcalc.prices", LabelAr: "يدير أسعار حاسبة الشبكات: يضيف فقرة ويعدّلها ويوقفها بسبب", Kinds: []core.Kind{core.Staff}, GlobalOnly: true})
)

// معادلات التسعير (طلب المالك 12-10): يكتب معادلة بأسلوب الإكسل تحوّل الكلفة لسعر الزبون، ويجرّبها، ويطفيها بسبب.
var ActFormulas = core.Define(core.ActionDef{Code: "costcalc.formulas", LabelAr: "يكتب معادلات التسعير (الكلفة ← سعر الزبون) بأسلوب الإكسل ويجرّبها ويطفيها", Kinds: []core.Kind{core.Staff}, GlobalOnly: true})
