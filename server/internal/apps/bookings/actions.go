package bookings

import (
	"alamani/internal/apps/settings"
	"alamani/internal/core"
)

const noUnit = "حجوزات الشركة كلها بوحدة «الحجوزات والتنسيق» — مو مقسومة على وحدات"

var (
	// ٨.١ العضو يسجل وينسق؛ الرئيس يوافق التأجيل الطويل (بمحرك الموافقات). ٨.٣ مراقبة الوحدات توافق «مكرر» (مسار يرسمه الأدمن).
	ActView   = core.Define(core.ActionDef{Code: "bookings.view", LabelAr: "يشوف الحجوزات وقصة كل حجز", Unscoped: noUnit})
	ActManage = core.Define(core.ActionDef{Code: "bookings.manage", LabelAr: "يسجل حجز ويعدّل بنوده، بانتظار الزبون، يلغي بسبب، يطلب «مكرر»، يأكد الرجعة", Unscoped: noUnit})
	// ٨.٢ الكادر: الليدر يسجل المراحل والصور والتقرير لحجوزاته بس، والفني يشوف حجوزاته بس (المعالج يفلتر بالكادر).
	ActMine  = core.Define(core.ActionDef{Code: "bookings.my", LabelAr: "يشوف الحجوزات اللي هو بكادرها", Kinds: []core.Kind{core.Staff}, SelfOnly: true})
	ActField = core.Define(core.ActionDef{Code: "bookings.field", LabelAr: "الليدر: يسجل مراحل الميدان والصور وتقرير العمل لحجوزاته", Kinds: []core.Kind{core.Staff}, SelfOnly: true})
	// ٥.٤ إعادة فتح حجز منجز/مسكّر: عضو التدقيق، بسبب.
	ActReopen = core.Define(core.ActionDef{Code: "bookings.reopen", LabelAr: "يعيد فتح حجز منجز أو مسكّر (بسبب) — وحدة التدقيق", Unscoped: noUnit})
	// ٧.٣ التقنيين: يستلمون المرحّل ويقررون (بالتلفون / زيارة / طاقم).
	ActTechnicians = core.Define(core.ActionDef{Code: "bookings.technicians", LabelAr: "التقنيين: يشوف الحجوزات المرحّلة إلهم ويقرر (انحلّت بالتلفون، زيارة، يحتاج طاقم)", Unscoped: noUnit})
	// إعدادات الحجوزات: موقع الشركة ومفاتيح الشركاء (البروشور).
	ActSettings = core.Define(core.ActionDef{Code: "bookings.settings", LabelAr: "إعدادات الحجوزات: موقع الشركة ومفاتيح شركاء البروشور", Unscoped: noUnit})
	// ٢.٦ البروشور: بلا دخول — المعالج يفحص X-Partner-Key، وحد بالدقيقة، وحقل فخ.
	ActPartner    = core.Define(core.ActionDef{Code: "bookings.partner", LabelAr: "واجهة الشريك (البروشور): الخدمات وطلب حجز — بلا دخول، بمفتاح X-Partner-Key يتفحص بالمعالج", Public: true})
	ActCoordinate = core.Define(core.ActionDef{Code: "bookings.coordinate", LabelAr: "ينسّق: يعيّن الكادر ويثبّت الموعد ويأجل لحد 3 أيام (أكثر بموافقة)", Unscoped: noUnit})
)

const (
	PostponeFlow  = "bookings.postpone"
	DuplicateFlow = "bookings.duplicate"
	MaxPostpone   = 3 // ٣.٥ أيام
	LateNewDays   = 2 // ٧.١ (ب) جديد صارله يومين وما تثبّت
	WaitArchive   = 5 // ١.٦ بانتظار الزبون 5 أيام ← «استفسار فقط»
	SLAWarnHours  = 6 // ٧.٢ «قرب»
)

func init() {
	settings.RegisterList(settings.List{Kind: "booking_kinds", App: "bookings", LabelAr: "أنواع الحجز (جديد، تجديد، صيانة…)"})
}
