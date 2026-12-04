package requests

import (
	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

var (
	// rules/REQUESTS.md ٣ — الرفض = 404.
	ActSend  = core.Define(core.ActionDef{Code: "requests.send", LabelAr: "يرفع طلب أو ملاحظة للمدير ويتابع ردّه", Kinds: []core.Kind{core.Staff}, SelfOnly: true})
	ActInbox = core.Define(core.ActionDef{Code: "requests.inbox", LabelAr: "صندوق طلبات الموظفين للمدير: يقرا ويرد (انعمل / مرفوض بسبب)", GlobalOnly: true})
)

func init() {
	profile.RegisterMenu(profile.MenuItem{Key: "manager_request", LabelAr: "طلب للمدير", Icon: "send", Path: "/me/requests", Order: 27, Action: ActSend})
}
