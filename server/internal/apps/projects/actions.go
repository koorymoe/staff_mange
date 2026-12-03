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
	// ٥.١ إدارة الكوادر: توافق على زيارات الكادر وتعيّن الفنيين.
	ActCrew = core.Define(core.ActionDef{Code: "projects.crew", LabelAr: "يوافق على طلبات كادر المشاريع ويعيّن الفنيين (بفحص التعارض)", Unscoped: noUnit})
	// ٦.٢ المراقبة: تشوف المشاريع وتحط مهلة أو تصعّد — بلا نقاط.
	ActMonitor  = core.Define(core.ActionDef{Code: "projects.monitor", LabelAr: "يتابع المشاريع: الواكف، المهلة، التصعيد، «المراقب متابع» (بلا نقاط)", Unscoped: noUnit})
	ActSettings = core.Define(core.ActionDef{Code: "projects.settings", LabelAr: "إعدادات المشاريع: حد العرض والعقد وأيام الواكف", GlobalOnly: true})
)

const ContractFlow = "projects.contract_change"

var (
	StageAr  = map[int]string{1: "اتصال", 2: "كشف", 3: "عرض سعر", 4: "عقد", 5: "تجهيز المنتجات", 6: "التنفيذ", 7: "التسليم والاستلام", 8: "مكتمل"}
	StatusAr = map[string]string{"active": "ماشي", "hold": "⏸️ بانتظار الزبون", "rejected": "مرفوض", "done": "مكتمل"}
	VisitAr  = map[string]string{"pending": "قيد الانتظار", "approved": "موافق", "rejected": "مرفوض", "done": "تمت التلبية", "cancelled": "ملغية"}
	ReportAr = map[string]string{"visit": "تقرير زيارة", "survey": "استمارة كشف", "note": "ملاحظة"}
)
