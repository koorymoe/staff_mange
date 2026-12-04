package training

import (
	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

var (
	// TRAINING.md ٤ — الرفض = 404.
	ActManage = core.Define(core.ActionDef{Code: "training.manage", LabelAr: "وحدة التدريب: الماتشينغ — يشوف منو يحتاج تدريب وعلى شنو، يبدي التدريب ويكتب التقرير ويقيّم الموظف", Unscoped: "التدريب للشركة كلها — الحاجة تطلع من أي وحدة"})
	ActMine   = core.Define(core.ActionDef{Code: "training.mine", LabelAr: "يشوف تدريباته هو (الموضوع والموعد والتقرير)", Kinds: []core.Kind{core.Staff}, SelfOnly: true})
)

func init() {
	profile.RegisterMenu(profile.MenuItem{Key: "training", LabelAr: "تدريبي", Icon: "school", Path: "/me/training", Order: 41, Action: ActMine})
}
