// Package access — الصلاحيات نفسها على «ون بيس» (منو يگدر يوصل لوين).
// أخطر قسم بالنظام: كلها لمدير النظام، إلا صلاحيات الموظف نفسه (يشوفها هو ومشرفه).
package access

import "staffmange-api/internal/core"

func New() *core.SetApp {
	admin := core.AdminRule
	return core.NewSetApp("access", map[core.Action]core.Rule{
		"access.list":           admin("يطّلع على كل الصلاحيات"),
		"access.audit_defaults": admin("يدقق الصلاحيات الافتراضية للأدوار"),
		"access.role_defaults":  {Label: "يطّلع على الصلاحيات الافتراضية لكل دور (للواجهة)", Anyone: true},
		"access.holders":        admin("يطّلع على من لديه صلاحية معيّنة"),
		"access.employee_view":  {Label: "يطّلع على صلاحيات موظف — نفسه أو مشرفه (requireSelfOrSupervisor بالمعالج)", Anyone: true},
		"access.employee_set":   admin("يغيّر صلاحيات موظف (صلاحيات المالك للمالك فقط — legacyPermLock)"),
		"access.employee_reset": admin("يُرجع صلاحيات موظف للافتراضي"),
		"access.reset_all":      admin("يُرجع صلاحيات الكل للافتراضي"),
		"access.catalog":        admin("يطّلع على دليل الصلاحيات"),
		"access.role_drift":     admin("يطّلع على الموظفين الذين تخرج صلاحياتهم عن دورهم"),
		"access.role_drift_fix": admin("يُرجع موظف لصلاحيات دوره"),
		"access.exception_add":  admin("يضيف استثناء صلاحية"),
		"access.exception_del":  admin("يزيل استثناء صلاحية"),
		// (المرحلة ١أ — 12-10) صلاحيات v2 بوضع الظل: التقرير وسدّ الفجوات للمالك بس
		"access.positions_shadow":           {OwnerOnly: true, Label: "يطّلع على مطابقة الصلاحيات بالمناصب والمنح المباشرة (من يخسر ماذا إذا انقلب المصدر)"},
		"access.positions_shadow_reconcile": {OwnerOnly: true, Label: "يسدّ فجوات المطابقة: منحة مباشرة لكل صلاحية حالية ما إلها مصدر"},
		// (المرحلة ١ج — 12-10) الأدوار وأدوار المناصب والمنح المباشرة مثل v2: للمالك بس،
		// حتى ماحد يوسّع صلاحياته بنفسه
		"access.v2_roles":        {OwnerOnly: true, Label: "يطّلع على الأدوار ومناصبها ومن يشغلها"},
		"access.v2_role_save":    {OwnerOnly: true, NoDelegate: true, Label: "ينشئ دوراً أو يعدّل صلاحياته"},
		"access.v2_role_retire":  {OwnerOnly: true, NoDelegate: true, Label: "يوقف دوراً (لا يُحذف)"},
		"access.v2_role_attach":  {OwnerOnly: true, NoDelegate: true, Label: "يربط دوراً بمنصب"},
		"access.v2_role_detach":  {OwnerOnly: true, NoDelegate: true, Label: "يفك دوراً عن منصب بسبب"},
		"access.v2_grants":       {OwnerOnly: true, Label: "يطّلع على المنح المباشرة السارية (تقرير الاستثناءات)"},
		"access.v2_grant":        {OwnerOnly: true, NoDelegate: true, Label: "يمنح موظفاً صلاحية مباشرة بسبب ومدة"},
		"access.v2_grant_revoke": {OwnerOnly: true, NoDelegate: true, Label: "يسحب منحة مباشرة بسبب"},
		// (المرحلة ١ج+ — 12-10) تنظيف المنح المكررة: المنصب يصير مصدر الصلاحية
		"access.v2_grants_adopt": {OwnerOnly: true, NoDelegate: true, Label: "يعتمد المنصب مصدراً للمنح التي يغطيها (تُسحب المنحة ويبقى الوصول)"},
		"access.v2_scope_report": {OwnerOnly: true, Label: "يعاين نطاق البيانات: من تنحصر صلاحيته بوحدته لو تفعّل النطاق (قراءة فقط)"},
		"access.audit_log":       {OwnerOnly: true, NoDelegate: true, Label: "يطّلع على سجل تغييرات الصلاحيات (المالك فقط — دازاي 11-22)"},
	})
}
