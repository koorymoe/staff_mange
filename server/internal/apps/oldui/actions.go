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

// ActRelay مسار توافق يوزّع على أكثر من فعل v2 (مثلاً قائمة الموردين: مدير الموردين ومسؤول المشتريات).
// المسار نفسه ما يفتح شي: كل نداء يروح لمسار v2 الأصلي ويتفحص بفعله ونطاقه، والما عنده ولا واحد = 404.
var ActRelay = core.Define(core.ActionDef{Code: "oldui.relay", LabelAr: "مسار توافق يوزّع على أفعال v2 الأصلية (كل نداء يتفحص بفعله، والما عنده ولا واحد يطلعله 404)",
	Kinds: []core.Kind{core.Staff}, Authenticated: true})
