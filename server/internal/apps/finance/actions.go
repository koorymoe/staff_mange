package finance

import "alamani/internal/core"

const noUnit = "حسابات الشركة كلها — صندوق واحد"

var (
	// ١.١ / ٢ المحاسب: التدقيق اليومي، بلاغاته هو، والآجل ودفعاته.
	ActAudit = core.Define(core.ActionDef{Code: "finance.audit", LabelAr: "يدقق الحجوزات المنجزة (الحكم والمستلم)، ويتابع الآجل ودفعاته", Unscoped: noUnit})
	// ١.٢ رئيس الحسابات: الاعتماد برقم الفاتورة وسحبه بسبب.
	ActApprove = core.Define(core.ActionDef{Code: "finance.approve", LabelAr: "يعتمد التدقيق المطابق (برقم الفاتورة) ويسحب الاعتماد بسبب", Unscoped: noUnit})
	// ١.٤ المراقبة: كل البلاغات (غير مطابق، خطأ بالسعر) ويا اسم الليدر.
	ActMonitor = core.Define(core.ActionDef{Code: "finance.monitor", LabelAr: "صندوق بلاغات التدقيق: غير المطابق وخطأ السعر ويا اسم الليدر", Unscoped: noUnit})
	// ٦.١ تقرير الإيراد (المقبوض فعلاً).
	ActRevenue  = core.Define(core.ActionDef{Code: "finance.revenue", LabelAr: "يشوف الإيراد: المقبوض فعلاً من الحجوزات والآجل ودفعات المشاريع", Unscoped: noUnit})
	ActSettings = core.Define(core.ActionDef{Code: "finance.settings", LabelAr: "إعدادات الأموال: أيام تأخر الآجل", GlobalOnly: true})
)

var (
	VerdictAr = map[string]string{"match": "مطابق", "mismatch": "غير مطابق", "price_error": "خطأ بالسعر"}
	KindAr    = map[string]string{"normal": "عادي", "credit": "آجل", "free": "مجاني"}
)
