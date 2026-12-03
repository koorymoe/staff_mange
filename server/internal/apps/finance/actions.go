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
	ActSettings = core.Define(core.ActionDef{Code: "finance.settings", LabelAr: "إعدادات الأموال: أيام تأخر الآجل وسقف المصروف والسند", GlobalOnly: true})
	// ٣.١ الموظف: مصاريفه هو.
	ActExpenseMine = core.Define(core.ActionDef{Code: "finance.my_expenses", LabelAr: "يرفع مصروف بإيصال ويتابع مصاريفه", Kinds: []core.Kind{core.Staff}, SelfOnly: true})
	// ٤ الدوّار: رئيس الحسابات يفتح الصناديق ويحدد مبلغها ويسوّي ويعبّي ويطلب التصفية · الماسك يصرف من صندوقه.
	ActPetty     = core.Define(core.ActionDef{Code: "finance.petty", LabelAr: "الصناديق الدوّارة: فتح ومبلغ وتسوية وتعبئة وطلب تصفية (مو لصندوقه)", Unscoped: noUnit})
	ActPettyHold = core.Define(core.ActionDef{Code: "finance.my_petty", LabelAr: "يصرف من صندوقه الدوّار ببيان", Kinds: []core.Kind{core.Staff}, SelfOnly: true})
	// ٥ السندات.
	ActVoucher = core.Define(core.ActionDef{Code: "finance.vouchers", LabelAr: "يصدر سندات الصرف ويلغيها بسبب (فوگ السقف موافقة الإدارة)", Unscoped: noUnit})
	// ٦.٣ فحص الأرقام — للمالك.
	ActChecks = core.Define(core.ActionDef{Code: "finance.checks", LabelAr: "فحص الأرقام: منجز بلا فاتورة، مكرر، الفاتورة أكبر من المستلم، بلا كادر، دفعات ملغية", OwnerOnly: true})
)

const (
	ExpenseFlow    = "finance.expense"
	VoucherFlow    = "finance.voucher"
	PettyCloseFlow = "finance.petty_close"
)

var (
	VerdictAr = map[string]string{"match": "مطابق", "mismatch": "غير مطابق", "price_error": "خطأ بالسعر"}
	KindAr    = map[string]string{"normal": "عادي", "credit": "آجل", "free": "مجاني"}
)
