package legacy

import "alamani/internal/core"

// MIGRATION-CSV ٧.١: فعل وحيد للمالك بس — غير المالك = 404 بكل المسارات (والرواتب ويّاها).
var ActImport = core.Define(core.ActionDef{Code: "legacy.import", LabelAr: "يستورد بيانات النظام القديم من ملفات CSV (فحص قبل التطبيق) ويشوف تقرير المطابقة والأرشيف", OwnerOnly: true})
