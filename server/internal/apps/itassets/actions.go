package itassets

import (
	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

var (
	// IT-ASSETS.md ٤ — الرفض = 404.
	ActManage = core.Define(core.ActionDef{Code: "itassets.manage", LabelAr: "تقنية المعلومات: جرد الأجهزة (حاسبات، شبكة، طابعات…) وسجل صيانتها ومنو ماسكها", Unscoped: "أجهزة الشركة كلها — مو مربوطة بوحدة"})
	ActMine   = core.Define(core.ActionDef{Code: "itassets.mine", LabelAr: "يشوف الأجهزة اللي بعهدته ويبلّغ عن عطل", Kinds: []core.Kind{core.Staff}, SelfOnly: true})
)

func init() {
	profile.RegisterMenu(profile.MenuItem{Key: "devices", LabelAr: "أجهزتي", Icon: "laptop", Path: "/me/devices", Order: 42, Action: ActMine})
}
