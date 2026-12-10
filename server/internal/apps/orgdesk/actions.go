package orgdesk

import "alamani/internal/core"

var (
	// مكتب الإدارة (نقل من القديم 12-09). الرفض = 404.
	ActView      = core.Define(core.ActionDef{Code: "orgdesk.view", LabelAr: "يفتح مكتب إدارته: المشاكل والخطط والفريق وجدول الصلاحيات، ويبلّغ عن مشكلة ويعلّق", Kinds: []core.Kind{core.Staff}})
	ActManage    = core.Define(core.ActionDef{Code: "orgdesk.manage", LabelAr: "مدير الإدارة: يغيّر حالة مشاكل إدارته ويكتب خطة حلها", Kinds: []core.Kind{core.Staff}})
	ActAuthority = core.Define(core.ActionDef{Code: "orgdesk.authority", LabelAr: "يعدّل جدول الصلاحيات (DOA) للإدارات: شنو يقرر المدير لحاله وشنو يرفعه وسقفه", GlobalOnly: true, Kinds: []core.Kind{core.Staff}})
	// التوجيهات: كل موظف يشوف توجيهات إدارته ووحدته والشركة ويقرّ إنه قراها — لنفسه بس.
	ActMyDirectives = core.Define(core.ActionDef{Code: "orgdesk.my_directives", LabelAr: "يشوف التوجيهات الموجهة إله (الشركة وإدارته ووحدته) ويقرّ إنه قراها", SelfOnly: true, Kinds: []core.Kind{core.Staff}})
)
