package contracts

import "alamani/internal/core"

const noUnit = "عقود الصيانة للشركة كلها — مو مربوطة بوحدة"

var (
	// MAINTENANCE.md ٤ الصلاحيات — رفض الصلاحية = 404 مثل الباقي.
	ActView   = core.Define(core.ActionDef{Code: "contracts.view", LabelAr: "يشوف عقود الصيانة الدورية وزياراتها", Unscoped: noUnit})
	ActManage = core.Define(core.ActionDef{Code: "contracts.manage", LabelAr: "يسجّل عقد صيانة دوري، يعدّله، يوقفه أو يرجّعه", Unscoped: noUnit})
)
