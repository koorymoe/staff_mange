package projects

import "alamani/internal/core"

const noUnit = "المشاريع للشركة كلها — الدرجة (مشاريعه / الكل) تحدد شنو يشوف"

var (
	// ٢.١ عضو إدارة المشاريع: يسوي مشروع ويدير مشاريعه (أساس كل درجات المشاريع).
	ActOwn = core.Define(core.ActionDef{Code: "projects.own", LabelAr: "يسوي مشروع ويدير مشاريعه: المراحل، العرض والعقد، الدفعات، الموجّه إلهم، واستلام الحجوزات", Unscoped: noUnit})
	// ٢.١ الرئيس والنائب: كل المشاريع، ويوجّهون المشروع لعضو (فوگ projects.own).
	ActAll = core.Define(core.ActionDef{Code: "projects.all", LabelAr: "كل مشاريع الشركة، ويوجّه المشروع لعضو (الرئيس والنائب)", Unscoped: noUnit})
	// ٢.١ الموجّه إله مشروع (مهندس أو غيره): يشوفه ويرفع صور وتقارير — لمشاريعه بس.
	ActAssigned = core.Define(core.ActionDef{Code: "projects.assigned", LabelAr: "يشوف المشاريع الموجّهة إله ويرفع صور وتقارير", Kinds: []core.Kind{core.Staff}, SelfOnly: true})
	// ٤.٤ تأكيد الدفعات (للمحاسب — لحد ما ينبني تطبيق الأموال).
	ActPayments = core.Define(core.ActionDef{Code: "projects.confirm_payments", LabelAr: "يأكد دفعات المشاريع أو يلغيها بسبب (المحاسب)", Unscoped: noUnit})
	ActSettings = core.Define(core.ActionDef{Code: "projects.settings", LabelAr: "إعدادات المشاريع: حد العرض والعقد وأيام الواكف", GlobalOnly: true})
)

const ContractFlow = "projects.contract_change"

var (
	StageAr  = map[int]string{1: "اتصال", 2: "كشف", 3: "عرض سعر", 4: "عقد", 5: "تجهيز المنتجات", 6: "التنفيذ", 7: "التسليم والاستلام", 8: "مكتمل"}
	StatusAr = map[string]string{"active": "ماشي", "hold": "⏸️ بانتظار الزبون", "rejected": "مرفوض", "done": "مكتمل"}
	ReportAr = map[string]string{"visit": "تقرير زيارة", "survey": "استمارة كشف", "note": "ملاحظة"}
)
