package evaluation

import "alamani/internal/core"

var (
	// الموظف: يقيّم كادر حجوزاته (الليدر لفنيينه، المنسّق لليدر)، يكمّل مهامه، تقريره اليومي، عذر تأخيره، ويسجّل مشكلة.
	ActMine = core.Define(core.ActionDef{Code: "evaluation.my", LabelAr: "يقيّم كادر حجوزاته بعد الإنجاز، ويتابع مهامه وتقريره اليومي وعذر تأخيره، ويسجّل مشكلة", Kinds: []core.Kind{core.Staff}, SelfOnly: true})
	// المسؤول: تقييم دوري لموظفين وحدته، المهام، تقييم التقرير اليومي، الشغل الإضافي، وأعذار التأخير.
	ActTeam = core.Define(core.ActionDef{Code: "evaluation.team", LabelAr: "يقيّم موظفين وحداته دورياً، ويكلّفهم بمهام ويأكدها، ويقيّم تقاريرهم، ويعطي شغل إضافي، ويحسم أعذار التأخير"})
	// ٠.٥ مدير الإدارة أو نائبه: يأكد السلبي (النجوم السيئة) ويحكم بمشاكل الزملاء.
	ActConfirm = core.Define(core.ActionDef{Code: "evaluation.confirm", LabelAr: "يأكد التقييم السلبي لموظفين وحداته (أو يقبل مبرره) ويحكم بمشاكل الزملاء"})
	// المراقب يقيّم أي موظف.
	ActMonitor = core.Define(core.ActionDef{Code: "evaluation.monitor", LabelAr: "المراقب: يقيّم أي موظف (نجوم بسبب)", Unscoped: "المراقب يقيّم الشركة كلها"})
	// ٠.٨ المدير يشوف تقييمات موظفين وحداته بالتفصيل (بنطاق عام = «كل التقييمات»).
	ActView = core.Define(core.ActionDef{Code: "evaluation.view", LabelAr: "يشوف تقييمات موظفين وحداته بالتفصيل (كل بند وحسبته ودليله)"})
	// ٠.٣ الأوزان (بتاريخ سريان) ومجموعة كل موظف — المالك.
	ActWeights = core.Define(core.ActionDef{Code: "evaluation.weights", LabelAr: "بنود التقييم: أوزان كل مجموعة من شهر، ومجموعة كل موظف", OwnerOnly: true})
	// ٥.٦ الوقت القياسي — المالك.
	ActStandard = core.Define(core.ActionDef{Code: "evaluation.standard_times", LabelAr: "الأوقات القياسية للخدمات: يعدّلها أو يرجّعها للمتعلَّم", OwnerOnly: true})
)

var SourceAr = map[string]string{"crew": "الليدر بعد الحجز", "leader": "المنسّق بعد الحجز", "manager": "المسؤول", "monitor": "المراقب", "owner": "المالك", "report": "التقرير اليومي"}

// LearnDays / LearnMin (٥.٦) الوقت المتعلَّم: وسيط آخر 90 يوم، ويحتاج 5 حجوزات.
const (
	LearnDays = 90
	LearnMin  = 5
)
