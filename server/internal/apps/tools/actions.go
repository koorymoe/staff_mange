package tools

import "alamani/internal/core"

const noUnit = "عُدد الشركة كلها — مخزن الأدوات واحد"

var (
	// الموظف: عدته، جرده، نواقصه، طلباته، وعهدته — لنفسه بس.
	ActMine = core.Define(core.ActionDef{Code: "tools.my", LabelAr: "عدته وجرده اليومي، طلب أداة، وعهدة أداة من المخزن (لنفسه)", Kinds: []core.Kind{core.Staff}, SelfOnly: true})
	// العُدد والمركبات: الأدوات والعدة القياسية لكل منصب، ومتابعة الجرد والنواقص.
	ActKits = core.Define(core.ActionDef{Code: "tools.kits", LabelAr: "يدير الأدوات والعدة القياسية لكل نوع منصب، ويتابع الجرد والنواقص", Unscoped: noUnit})
	// المخزن (سلاسل التوريد): الرصيد، الصرف، تدقيق إرجاع العهدة.
	ActStore = core.Define(core.ActionDef{Code: "tools.store", LabelAr: "مخزن الأدوات: الاستلام والتسوية، صرف الطلبات الموافَق عليها، وتدقيق إرجاع العهدة", Unscoped: noUnit})
)

const RequestFlow = "tools.request"

var ReasonAr = map[string]string{"damaged": "تالفة", "lost": "ضايعة", "consumed": "مستهلكة", "stolen": "مسروقة", "none": "ما عندي", "extra": "نسخة إضافية", "other": "سبب آخر"}
