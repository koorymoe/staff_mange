package attendance

import (
	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

var (
	ActMine      = core.Define(core.ActionDef{Code: "attendance.my", LabelAr: "يشوف دوامه هو (يوم يوم، والشهر)", Kinds: []core.Kind{core.Staff}, SelfOnly: true})
	ActCheckIn   = core.Define(core.ActionDef{Code: "attendance.check_in", LabelAr: "يسجّل حضوره من شبكة الشركة (تلقائي أول ما يفتح النظام)", Kinds: []core.Kind{core.Staff}, SelfOnly: true})
	ActView      = core.Define(core.ActionDef{Code: "attendance.view", LabelAr: "يشوف دوام الموظفين بوحداته (نفس أرقام الموظف)"})
	ActSchedules = core.Define(core.ActionDef{Code: "attendance.manage_schedules", LabelAr: "يحط جداول دوام الموظفين بوحداته (شفت، ساعات، أيام، أو مرن)"})
	ActCalendar  = core.Define(core.ActionDef{Code: "attendance.manage_calendar", LabelAr: "يحدد العطل الرسمية وشبكة الشركة", GlobalOnly: true})
)

func init() {
	profile.RegisterMenu(profile.MenuItem{Key: "attendance", LabelAr: "دوامي", Icon: "clock", Path: "/me/attendance", Order: 15, Action: ActMine})
}
