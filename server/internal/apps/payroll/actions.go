package payroll

import "alamani/internal/core"

var (
	// ٧.١ المالك بس: الراتب والسلف والكشف — ما ينعطى لأي دور (التسريب بالقديم).
	ActManage = core.Define(core.ActionDef{Code: "payroll.manage", LabelAr: "الرواتب: الراتب الثابت، السلف، الإضافات، والكشف الشهري واعتماده والإكسل", OwnerOnly: true})
	// ٧.١ الموظف يشوف راتبه وكشوفه هو، ويطلب سلفة.
	ActMine = core.Define(core.ActionDef{Code: "payroll.my", LabelAr: "يشوف راتبه وكشوفه المقفولة وهدفه ووين وصل الفريق (بلا أسماء)، ويطلب سلفة", Kinds: []core.Kind{core.Staff}, SelfOnly: true})
	// ٧.١ المحاسب: مجموع الرواتب بالشهر بلا أسماء.
	ActTotals = core.Define(core.ActionDef{Code: "payroll.totals", LabelAr: "يشوف مجموع رواتب الشهر (بلا أسماء ولا رواتب أحد)", Unscoped: "مجموع الشركة كلها — رقم واحد"})
)

// UnpaidDivisor (٧.٧) يوم «بلا راتب» = الراتب ÷ 30.
const UnpaidDivisor = 30

// HoursPerDay الإجازة الزمنية «بلا راتب» تنحسب بالساعات ÷ 8 (الدوام المرن ٨ ساعات — الدوام ٤.٣).
const HoursPerDay = 8

// MaxInstallments (٧.٨) أقساط السلفة لحد 12.
const MaxInstallments = 12

var KindAr = map[string]string{"bonus": "مكافأة", "overtime": "دوام إضافي", "remote_extra": "ساعات بيت فوگ الخطة", "correction": "تصحيح شهر سابق"}

var AdvanceAr = map[string]string{"requested": "ينتظر موافقتك", "active": "فعّالة", "rejected": "مرفوضة", "withdrawn": "مسحوبة", "settled": "مسددة"}
