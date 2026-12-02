package notifications

import (
	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

var (
	ActInbox = core.Define(core.ActionDef{Code: "notifications.my_inbox", LabelAr: "يشوف تبليغاته هو",
		Kinds: []core.Kind{core.Staff, core.Customer, core.Agent}, SelfOnly: true})
	ActRead = core.Define(core.ActionDef{Code: "notifications.read", LabelAr: "يأشّر تبليغاته كمقروءة",
		Kinds: []core.Kind{core.Staff, core.Customer, core.Agent}, SelfOnly: true})
)

func init() {
	profile.RegisterMenu(profile.MenuItem{Key: "notifications", LabelAr: "إشعاراتي", Icon: "bell", Path: "/me/notifications", Order: 25, Action: ActInbox})
}
