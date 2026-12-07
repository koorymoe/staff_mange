package agents

import "alamani/internal/core"

// كل أفعال الذكاء للمالك بس (AI-PORT ٤.٦ — «كل agents.* للمالك، فالقسم يختفي لغيره»).
// والوكيل نفسه ممنوع منها بالكود (core.AgentForbidden: «agents.» = صلاحيات).
var (
	ActView    = core.Define(core.ActionDef{Code: "agents.view", LabelAr: "🧠 الذكاء: يشوف الوكلاء ودرجاتهم وآخر أفعالهم وصرفهم وطلبات تحديثهم", OwnerOnly: true})
	ActManage  = core.Define(core.ActionDef{Code: "agents.manage", LabelAr: "يدير الوكلاء: يجهّز الفريق، السقوف، الإيقاف، الذاكرة، طلبات التحديث، والتراجع عن فعل وكيل", OwnerOnly: true})
	ActPromote = core.Define(core.ActionDef{Code: "agents.promote", LabelAr: "يرقّي وكيل أو ينزّله بسلّم التطوير (يقترح ← ينفّذ لحاله) بسبب", OwnerOnly: true})
)
