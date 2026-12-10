package oldui

import "alamani/internal/core"

var (
	// ActMe «منو أنا» بشكل الواجهة القديمة: الدور، وصلاحيات القديم مترجمة من صلاحياته الحية بـv2 (منصب + يدوي).
	ActMe = core.Define(core.ActionDef{Code: "oldui.me", LabelAr: "يشوف حسابه وصلاحياته بشكل الواجهة القديمة (مترجمة من منصبه وصلاحياته اليدوية)",
		Kinds: []core.Kind{core.Staff}, SelfOnly: true})
)

// ActPeople دليل الموظفين للقوائم المنسدلة بالواجهة القديمة (نفس القديم: أي داخل يشوف الاسم والدور واللقب).
// الهاتف والشفت بس لأدوار الإدارة والمراقبة (نفس قيد القديم)، والراتب ما يطلع أبداً.
var ActPeople = core.Define(core.ActionDef{Code: "oldui.people", LabelAr: "دليل الموظفين بالواجهة القديمة: الاسم والدور واللقب (بيانات مرجعية للقوائم)، والهاتف لأدوار الإدارة بس",
	Kinds: []core.Kind{core.Staff}, Authenticated: true})
