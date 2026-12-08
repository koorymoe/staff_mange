package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// قبول النظام 12-08 — الحجوزات والزبائن: فحوص الواجهة.

// TestAccept_Bookings_ListPager قائمة الحجوزات بصفحات: الواجهة ترسل offset وبيها «السابق / اللي بعده»،
// وحجم صفحتها نفس حد السيرفر (bookings.List) — الأقدم من 100 ما يبين إلا بالبحث قبل.
func TestAccept_Bookings_ListPager(t *testing.T) {
	src := webFile(t, "admin/Bookings.tsx")
	for _, want := range []string{"'&offset=' + offset", ">السابق</button>", ">اللي بعده</button>", "disabled={list.data.length < PAGE}", "setOffset(0)"} {
		if !strings.Contains(src, want) {
			t.Errorf("TestAccept_Bookings_ListPager: ناقص %q بـadmin/Bookings.tsx", want)
		}
	}
	svc, err := os.ReadFile("../../internal/apps/bookings/service.go")
	if err != nil {
		t.Fatal(err)
	}
	server := regexp.MustCompile(`ORDER BY b\.created_at DESC, b\.id DESC LIMIT (\d+) OFFSET`).FindStringSubmatch(string(svc))
	web := regexp.MustCompile(`const PAGE = (\d+)`).FindStringSubmatch(src)
	if server == nil || web == nil || server[1] != web[1] {
		t.Errorf("TestAccept_Bookings_ListPager: حجم الصفحة بالواجهة %v لازم يساوي حد السيرفر %v (وترتيب ثابت بالـid)", web, server)
	}
	if routeActions()["GET /api/v1/bookings"] != "bookings.view" {
		t.Error("TestAccept_Bookings_ListPager: مسار القائمة تغيّر فعله — راجع الفحص")
	}
}

// TestAccept_Bookings_PartnerGovernoratesRoute قائمة المحافظات للشريك بنفس فعل واجهة الشريك (مفتاحه)، وصفحة الإعدادات تشرح الربط.
func TestAccept_Bookings_PartnerGovernoratesRoute(t *testing.T) {
	if routeActions()["GET /api/v1/partner/governorates"] != "bookings.partner" {
		t.Error("TestAccept_Bookings_PartnerGovernoratesRoute: GET /api/v1/partner/governorates مو تحت bookings.partner")
	}
	if !strings.Contains(webFile(t, "admin/BookingSettings.tsx"), "/api/v1/partner/governorates") {
		t.Error("TestAccept_Bookings_PartnerGovernoratesRoute: إعدادات الحجوزات ما تشرح للشريك منين ياخذ المحافظات")
	}
}

// TestAccept_Bookings_FieldPhotoButtonArabic صور «بعد الشغل» بزر كاميرا عربي — مو حقل الملف الخام («Choose Files / No file chosen»).
func TestAccept_Bookings_FieldPhotoButtonArabic(t *testing.T) {
	src := webFile(t, "pages/MyBookings.tsx")
	if regexp.MustCompile(`<input className="input" type="file"`).MatchString(src) || !regexp.MustCompile(`<label className="btn[^"]*">📷[^<]*<input type="file"[^>]* hidden`).MatchString(src) {
		t.Error("TestAccept_Bookings_FieldPhotoButtonArabic: «حجوزاتي» تستعمل حقل الملف الخام بالإنگليزي")
	}
}

// TestAccept_Customers_FileShowsHistory (٢.٥) ملف الزبون يعرض «سجل التعديلات» اللي يرجع ويا التفاصيل.
func TestAccept_Customers_FileShowsHistory(t *testing.T) {
	src := webFile(t, "admin/Customers.tsx")
	for _, want := range []string{"history: Change[]", "c.history.map(", "سجل التعديلات"} {
		if !strings.Contains(src, want) {
			t.Errorf("TestAccept_Customers_FileShowsHistory: ناقص %q", want)
		}
	}
}
