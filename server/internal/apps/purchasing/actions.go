package purchasing

import "alamani/internal/core"

const noUnit = "المشتريات للشركة كلها — وحدة وحدة تشتري"

var (
	// ٣.٩ أي موظف يطلب مواد ويتابع طلباته — لنفسه بس.
	ActMine = core.Define(core.ActionDef{Code: "purchasing.my", LabelAr: "يطلب مواد (للزبون أو احتياج) ويتابع طلباته", Kinds: []core.Kind{core.Staff}, SelfOnly: true})
	// ٣.٨ عضو المشتريات: كل الطلبات، التسعير، الرفض، و«تم».
	ActHandle = core.Define(core.ActionDef{Code: "purchasing.handle", LabelAr: "يشوف طلبات المواد ويسعّرها (والعروض) ويرفضها ويأشّر «تم» ويقيّم المورد", Unscoped: noUnit})
	// ٣.١٣ صلاحية لكل نوع موردين.
	ActCompany = core.Define(core.ActionDef{Code: "purchasing.suppliers_company", LabelAr: "يدير موردين الشركة وسجل التواصل وياهم", Unscoped: noUnit})
	ActTech    = core.Define(core.ActionDef{Code: "purchasing.suppliers_tech", LabelAr: "يدير موردين التقنيين وسجل التواصل وياهم", Unscoped: noUnit})
	// الحدّين ونسب الرقابة (٣.٢، ٣.١٥).
	ActSettings = core.Define(core.ActionDef{Code: "purchasing.settings", LabelAr: "يغيّر حد العرضين وحد الموافقة ونسب رقابة الأسعار", GlobalOnly: true})
)

const (
	RequestFlow  = "purchasing.request"
	SupplierFlow = "purchasing.supplier"
)

var (
	StatusAr = map[string]string{"new": "بانتظار التوفير", "approval": "بانتظار الموافقة", "buying": "جاري التوفير", "done": "تم التوفير", "rejected": "مرفوض", "withdrawn": "مسحوب"}
	KindAr   = map[string]string{"company": "الشركة", "technician": "التقنيين"}
)

// kindAction صلاحية إدارة نوع الموردين.
func kindAction(kind string) core.Action {
	if kind == "technician" {
		return ActTech
	}
	return ActCompany
}
