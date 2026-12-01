package org

import "alamani/internal/core"

var (
	ActView     = core.Define(core.ActionDef{Code: "org.view", LabelAr: "يشوف الهيكل والوحدات والمناصب ومنو ماسكها"})
	ActManage   = core.Define(core.ActionDef{Code: "org.manage_structure", LabelAr: "يبني الهيكل: نسخ، وحدات، مناصب، أنواع مناصب (ما ينحذف شي)", OwnerOnly: true})
	ActActivate = core.Define(core.ActionDef{Code: "org.activate_version", LabelAr: "يفعّل نسخة هيكل جديدة (القديمة تتأرشف والتعيينات تنتقل)", OwnerOnly: true})
	ActAssign   = core.Define(core.ActionDef{Code: "org.assign_position", LabelAr: "يعيّن موظف بمنصب أو ينهي تعيينه أو يلغيه (بسبب) — بنطاقه وبرتبة ≤ رتبته"})
	ActMine     = core.Define(core.ActionDef{Code: "org.my_positions", LabelAr: "يشوف مناصبه هو", Kinds: []core.Kind{core.Staff}, SelfOnly: true})
)
