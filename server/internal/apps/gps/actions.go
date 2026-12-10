package gps

import (
	"alamani/internal/apps/profile"
	"alamani/internal/core"
)

const noUnit = "اشتراكات الـGPS للشركة كلها — مو مربوطة بوحدة"

var (
	// ٦ الصلاحيات (GPS.md): رفض الصلاحية = 404 مثل الباقي.
	ActRequest  = core.Define(core.ActionDef{Code: "gps.request", LabelAr: "يسجّل بيع جهاز GPS أو تجديد أو صيانة باسمه ويتابع طلباته، ويشوف أسعار الاشتراك", Kinds: []core.Kind{core.Staff}, Unscoped: noUnit})
	ActManage   = core.Define(core.ActionDef{Code: "gps.manage", LabelAr: "مسؤول الـGPS: يكمّل الأجهزة (فحص، تفعيل، تسليم)، يوافق التجديد، يدير الشرائح والصيانة", Unscoped: noUnit})
	ActFollowup = core.Define(core.ActionDef{Code: "gps.followup", LabelAr: "متابعة الاشتراكات المنتهية: قائمة المستحق والاتصال بالزبون وتسجيل النتيجة (الجودة)", Unscoped: noUnit})
	ActPrices   = core.Define(core.ActionDef{Code: "gps.prices", LabelAr: "يحدد سعر كل نوع اشتراك بتاريخ سريان", GlobalOnly: true})
)

func init() {
	profile.RegisterMenu(profile.MenuItem{Key: "gps", LabelAr: "طلبات الـGPS مالتي", Icon: "satellite", Path: "/me/gps", Order: 37, Action: ActRequest})
}

// تكاليف الشد (نقل من القديم 12-10): تقرير فلوس (شهر × كادر) — للحسابات، مو لكل مسؤول GPS.
var ActInstallCosts = core.Define(core.ActionDef{Code: "gps.install_costs", LabelAr: "يشوف تقرير تكاليف شد أجهزة الـGPS: شهر × كادر (الحسابات)", Kinds: []core.Kind{core.Staff}, Unscoped: noUnit})
