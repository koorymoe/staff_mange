package employment

import "alamani/internal/core"

// EMPLOYMENT.md ٤ — الرفض = 404.
var ActManage = core.Define(core.ActionDef{Code: "employment.manage", LabelAr: "يسجّل عقود الموظفين (البداية والنهاية والتجديد) ويتابع اللي تنتهي — بلا رواتب", Kinds: []core.Kind{core.Staff}, GlobalOnly: true})
