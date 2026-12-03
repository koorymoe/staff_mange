package customers

import "alamani/internal/core"

const noUnit = "الزبون للشركة كلها — مو مربوط بوحدة"

var (
	ActView    = core.Define(core.ActionDef{Code: "customers.view", LabelAr: "يشوف الزبائن ويبحث (اسم، هاتف، كود) ويفتح ملف الزبون", Unscoped: noUnit})
	ActManage  = core.Define(core.ActionDef{Code: "customers.manage", LabelAr: "يضيف زبون ويعدّل بياناته ويوقفه (بسبب)", Unscoped: noUnit})
	ActMerge   = core.Define(core.ActionDef{Code: "customers.request_merge", LabelAr: "يطلب دمج زبون مكرر بالأصلي (بموافقة)", Unscoped: noUnit})
	ActVIP     = core.Define(core.ActionDef{Code: "customers.request_vip", LabelAr: "يقترح زبون شخصية مهمة (VIP) أو يشيلها (بموافقة)", Unscoped: noUnit})
	ActUnmerge = core.Define(core.ActionDef{Code: "customers.undo_merge", LabelAr: "يفك دمج زبونين (بسبب) — كلشي يرجع لمكانه", Unscoped: noUnit})
)
