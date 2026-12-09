package ear

import "alamani/internal/core"

var (
	// ActManage قاموس الأذن: كلمات الشغل واللهجة اللي الأذن (تفريغ الصوت) لازم تكتبها صح — للشركة كلها.
	ActManage = core.Define(core.ActionDef{Code: "ear.manage", LabelAr: "يشوف ويعلّم «قاموس الأذن»: كلمات الشغل واللهجة وتصحيحات الصوت", GlobalOnly: true})
)
