package workflow

import (
	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

var (
	ActMine = core.Define(core.ActionDef{Code: "workflow.my_requests", LabelAr: "يشوف طلبات الموافقة اللي فتحها هو ويسحبها",
		Kinds: []core.Kind{core.Staff}, SelfOnly: true})
	// القرار مربوط بالكرسي: اللي ماسك منصب الخطوة اليوم (أصلي أو وكيل) يقرر. فما يحتاج دور.
	ActDecide = core.Define(core.ActionDef{Code: "workflow.decide", LabelAr: "يقرر على الطلبات اللي بانتظار كرسيه: يوافق، يرفض، أو يرفع للأعلى",
		Kinds: []core.Kind{core.Staff}, SelfOnly: true})
	ActMonitor = core.Define(core.ActionDef{Code: "workflow.monitor", LabelAr: "يتابع طلبات الموافقة بوحداته (قراءة بس)"})
	ActLimits  = core.Define(core.ActionDef{Code: "workflow.manage_limits", LabelAr: "يدير حدود القرار (DOA): منو يقرر لحد شكد بكل مسار", GlobalOnly: true})
)

func init() {
	profile.RegisterMenu(profile.MenuItem{Key: "approvals", LabelAr: "موافقاتي", Icon: "check", Path: "/me/approvals", Order: 26, Action: ActMine})
}
