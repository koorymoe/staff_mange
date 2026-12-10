package backups

import "alamani/internal/core"

// النسخ الاحتياطية للمالك وحده (شرط القديم: مدير النظام ما يشوفها ولا يعرف بيها) — ما تنعطى بدور.
var ActView = core.Define(core.ActionDef{Code: "backups.view", LabelAr: "يشوف حالة النسخ الاحتياطية وسجل تشغيلها (للمالك بس)", OwnerOnly: true})
