package repairs

import "alamani/internal/core"

const noUnit = "الورشة وحدة للشركة كلها — الجهاز للزبون مو لوحدة"

// REPAIRS.md ٤ — الرفض = 404.
var ActManage = core.Define(core.ActionDef{Code: "repairs.manage", LabelAr: "صيانة الأجهزة: يسجّل جهاز الزبون (كاميرا، إنذار، بصمة…) ويستلمه ويسلّمه بعد التصليح", Kinds: []core.Kind{core.Staff}, Unscoped: noUnit})
