package elecdesign

import "alamani/internal/core"

const noUnit = "تصميم الكهرباء للشركة كلها — مشاريع كل الوحدات"

var (
	// rules/ELEC-DESIGN.md ٥ — الرفض = 404. كلها لموظف بس: المساعد يقترح بالقواعد ومحد ينطيه قرار.
	ActWork     = core.Define(core.ActionDef{Code: "elecdesign.work", LabelAr: "مصمم الكهرباء: يفتح تصميم، يكتب الأحمال والمنتجات بإيده، يشغّل المساعد ويقبل أو يرفض اقتراحاته، ويرسل للاعتماد", Kinds: []core.Kind{core.Staff}, Unscoped: noUnit})
	ActReview   = core.Define(core.ActionDef{Code: "elecdesign.review", LabelAr: "رئيس التصميم الكهربائي: يشوف كل التصاميم ويعتمد أو يرجّع بملاحظة", Kinds: []core.Kind{core.Staff}, Unscoped: noUnit})
	ActCalc     = core.Define(core.ActionDef{Code: "elecdesign.calc", LabelAr: "حاسبة الطاقة الشمسية: السعة والألواح والبطارية والكلفة — كل رقم يدوي، ما ينحفظ", Kinds: []core.Kind{core.Staff}, Unscoped: noUnit})
	ActSettings = core.Define(core.ActionDef{Code: "elecdesign.settings", LabelAr: "يعدّل افتراضيات حاسبة الطاقة الشمسية (ساعات الشمس، اللوح، أسعار الكيلوواط…)", Kinds: []core.Kind{core.Staff}, GlobalOnly: true})
)
