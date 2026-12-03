package bookings

import (
	"alamani/internal/apps/settings"
	"alamani/internal/core"
)

const noUnit = "حجوزات الشركة كلها بوحدة «الحجوزات والتنسيق» — مو مقسومة على وحدات"

var (
	// ٨.١ العضو يسجل وينسق؛ الرئيس يوافق التأجيل الطويل (بمحرك الموافقات). ٨.٣ مراقبة الوحدات توافق «مكرر» (مسار يرسمه الأدمن).
	ActView       = core.Define(core.ActionDef{Code: "bookings.view", LabelAr: "يشوف الحجوزات وقصة كل حجز", Unscoped: noUnit})
	ActManage     = core.Define(core.ActionDef{Code: "bookings.manage", LabelAr: "يسجل حجز ويعدّل بنوده، بانتظار الزبون، يلغي بسبب، يطلب «مكرر»، يأكد الرجعة", Unscoped: noUnit})
	ActCoordinate = core.Define(core.ActionDef{Code: "bookings.coordinate", LabelAr: "ينسّق: يعيّن الكادر ويثبّت الموعد ويأجل لحد 3 أيام (أكثر بموافقة)", Unscoped: noUnit})
)

const (
	PostponeFlow  = "bookings.postpone"
	DuplicateFlow = "bookings.duplicate"
	MaxPostpone   = 3 // ٣.٥ أيام
)

func init() {
	settings.RegisterList(settings.List{Kind: "booking_kinds", App: "bookings", LabelAr: "أنواع الحجز (جديد، تجديد، صيانة…)"})
}
