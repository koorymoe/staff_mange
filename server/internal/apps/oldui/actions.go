package oldui

import "alamani/internal/core"

var (
	// ActMe «منو أنا» بشكل الواجهة القديمة: الدور، وصلاحيات القديم مترجمة من صلاحياته الحية بـv2 (منصب + يدوي).
	ActMe = core.Define(core.ActionDef{Code: "oldui.me", LabelAr: "يشوف حسابه وصلاحياته بشكل الواجهة القديمة (مترجمة من منصبه وصلاحياته اليدوية)",
		Kinds: []core.Kind{core.Staff}, SelfOnly: true})
)
