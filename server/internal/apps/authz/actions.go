package authz

import "alamani/internal/core"

var (
	// للمالك بس: إدارة الصلاحيات نفسها ما تنعطى لأحد (ماحد يوسّع صلاحياته بنفسه)
	ActManage  = core.Define(core.ActionDef{Code: "authz.manage", LabelAr: "يدير الأدوار وصلاحياتها، وأدوار المناصب، والمنح المباشرة", OwnerOnly: true})
	ActInspect = core.Define(core.ActionDef{Code: "authz.inspect", LabelAr: "يشوف الأدوار والمنح، ومعاينة صلاحيات أي موظف", OwnerOnly: true})
	// سجلاته هو: الواجهة تبني القائمة والأزرار من هذا (ما تنادي شي مو مسموح)
	ActMine = core.Define(core.ActionDef{Code: "authz.my_capabilities", LabelAr: "يشوف صلاحياته هو ونطاقها", Kinds: []core.Kind{core.Staff, core.Agent}, SelfOnly: true})
)
