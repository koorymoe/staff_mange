package plansets

import "alamani/internal/core"

const noUnit = "سيت المخططات للشركة كلها — مشاريع كل الوحدات"

var (
	// rules/PLAN-SETS.md ٤ — الرفض = 404.
	ActView   = core.Define(core.ActionDef{Code: "plansets.view", LabelAr: "يشوف سيتات المخططات وملفاتها ويطبع الحزمة (المخططات + عرض السعر بهوية الشركة)", Kinds: []core.Kind{core.Staff}, Unscoped: noUnit})
	ActManage = core.Define(core.ActionDef{Code: "plansets.manage", LabelAr: "يفتح سيت مخططات لمشروع، يرفع المخططات بأقسامها، يشيل ملف بسبب، ويأرشف", Kinds: []core.Kind{core.Staff}, Unscoped: noUnit})
)
