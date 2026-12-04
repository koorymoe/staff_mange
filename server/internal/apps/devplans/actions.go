package devplans

import "alamani/internal/core"

var (
	// DEVPLANS.md ٤ — الرفض = 404. الاثنين بنطاق وحدة (يمنحن لمنصب مدير الوحدة / مدير الإدارة بـ«صلاحيات المناصب»).
	ActWrite  = core.Define(core.ActionDef{Code: "devplans.write", LabelAr: "مدير الوحدة: يكتب خطة تطوير وحدته الشهرية (المشاكل وحلها، والتطوير) ويرفعها لمدير إدارته", Kinds: []core.Kind{core.Staff}})
	ActReview = core.Define(core.ActionDef{Code: "devplans.review", LabelAr: "مدير الإدارة: يعتمد خطط وحداته أو يرجّعها بملاحظة", Kinds: []core.Kind{core.Staff}})
)
