package accounts

import "alamani/internal/core"

var (
	// عامة: الدخول بس. والحماية: حد بالدقيقة لكل IP، وقفل الحساب بعد 5 محاولات غلط.
	ActLogin = core.Define(core.ActionDef{Code: "accounts.login", LabelAr: "تسجيل الدخول (عام: لازم قبل أي شي، ومحمي بحد محاولات وقفل)", Public: true})

	// سجلاته هو: أي داخل (موظف، زبون، وكيل) على حسابه بس
	ActLogout   = core.Define(core.ActionDef{Code: "accounts.logout", LabelAr: "تسجيل الخروج من جلسته", Kinds: []core.Kind{core.Staff, core.Customer, core.Agent}, SelfOnly: true})
	ActMe       = core.Define(core.ActionDef{Code: "accounts.me", LabelAr: "يشوف حسابه هو", Kinds: []core.Kind{core.Staff, core.Customer, core.Agent}, SelfOnly: true})
	ActOwnEmail = core.Define(core.ActionDef{Code: "accounts.change_own_email", LabelAr: "يضيف إيميله هو أو يغيّره (القديم: «الموظف يضيفه بنفسه»)", Kinds: []core.Kind{core.Staff}, SelfOnly: true})
	ActPassword = core.Define(core.ActionDef{Code: "accounts.change_own_password", LabelAr: "يغيّر كلمة سره هو (يحتاج القديمة)", Kinds: []core.Kind{core.Staff, core.Customer}, SelfOnly: true})

	// إدارة حسابات الموظفين — بالمحرك (النطاق يجي ويا authz)
	ActList      = core.Define(core.ActionDef{Code: "accounts.list", LabelAr: "يشوف قائمة حسابات الموظفين", GlobalOnly: true})
	ActCreate    = core.Define(core.ActionDef{Code: "accounts.create_staff", LabelAr: "يفتح حساب موظف جديد (للمالك بس — STRUCTURE: ما تدخل بأي منصب أو دور)", OwnerOnly: true})
	ActSetActive = core.Define(core.ActionDef{Code: "accounts.set_active", LabelAr: "يوقف حساب موظف أو يرجعه (بسبب، وما ينحذف) — للمالك بس", OwnerOnly: true})
	ActContact   = core.Define(core.ActionDef{Code: "accounts.edit_contact", LabelAr: "يعدّل اسم الموظف الظاهر وهاتفه وإيميله (بالسجل — اسم الدخول ما يتغير)", GlobalOnly: true})
	ActReset     = core.Define(core.ActionDef{Code: "accounts.reset_password", LabelAr: "يعيّن كلمة سر جديدة لموظف (تنقطع كل جلساته)", GlobalOnly: true})
)
