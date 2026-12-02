package leaves

import "alamani/internal/core"

var (
	ActMine       = core.Define(core.ActionDef{Code: "leaves.my", LabelAr: "يطلب إجازته ويتابعها ويسحبها، ويشوف رصيده", Kinds: []core.Kind{core.Staff}, SelfOnly: true})
	ActRequestFor = core.Define(core.ActionDef{Code: "leaves.request_for", LabelAr: "يقدّم إجازة بالنيابة عن موظف بوحداته (مثلاً تلفونه مطفي)"})
	ActView       = core.Define(core.ActionDef{Code: "leaves.view", LabelAr: "يشوف إجازات الموظفين بوحداته (بلا موافقة — الموافقة من المسار)"})
	ActManage     = core.Define(core.ActionDef{Code: "leaves.manage", LabelAr: "يدير الإجازات: الأنواع وقواعدها، ومسار كل نوع، والأرصدة", GlobalOnly: true})
)
