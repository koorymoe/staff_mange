package quotations

import "alamani/internal/core"

// مراجعة 12-04 (١.٣): الوكيل ما يعطي سعر — الأفعال للموظفين بس
var staffOnly = []core.Kind{core.Staff}

const noUnit = "عروض الأسعار للشركة كلها — الدرجة (يسوي / عروضه / الكل) هي اللي تحدد شنو يشوف"

var (
	// ١.١ ثلاث درجات: الدخول على العروض يحتاج create دائماً؛ own وall تكبّر شنو يگدر يسوي ويشوف (الخدمة تفحصها).
	ActCreate   = core.Define(core.ActionDef{Code: "quotations.create", LabelAr: "يسوي عرض سعر ويشوف اللي سواه بس (أساس كل درجات العروض)", Kinds: staffOnly, Unscoped: noUnit})
	ActOwn      = core.Define(core.ActionDef{Code: "quotations.own", LabelAr: "يدير عروضه: نسخ جديدة، قبول، رفض، سحب، تحويل لحجز", Kinds: staffOnly, Unscoped: noUnit})
	ActAll      = core.Define(core.ActionDef{Code: "quotations.all", LabelAr: "كل عروض الشركة (الرئيس والنائب)", Kinds: staffOnly, Unscoped: noUnit})
	ActSettings = core.Define(core.ActionDef{Code: "quotations.settings", LabelAr: "إعدادات العروض: الصلاحية، حد الخصم، الضريبة، اسم الشركة، قوالب الشروط", Kinds: staffOnly, Unscoped: noUnit})
)

const DiscountFlow = "quotations.discount" // ٢.٣ الخصم فوگ الحد
