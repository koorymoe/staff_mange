package model

import "testing"

// (ع 12-16) «الحجوزات الي اسمائهن تبدا كلية او جامعه او مؤسسه او شركة او سوق… اشياء جبيرة
// وليست منازل او اسماء زبائن عاديه».
func TestMatchBigClient(t *testing.T) {
	kw := DefaultBigClientKeywords
	cases := map[string]string{
		"كلية المأمون الجامعة":        "كلية",
		"كليه بغداد للعلوم":           "كلية", // تاء مربوطة بالهاء
		"الجامعة المستنصرية":          "جامعة", // «ال» بأول الاسم
		"جامعه التكنولوجيا":           "جامعة",
		"مؤسسة الشهداء":               "مؤسسة",
		"موسسه الامل":                 "مؤسسة", // بلا همزة
		"شركة الأماني المتحدة":        "شركة",
		"شركه زين":                    "شركة",
		"سوق الشورجة":                 "سوق",
		"  السوق   المركزي ":          "سوق",
		"شركة":                        "شركة",
		"شَرِكَة النور":               "شركة", // تشكيل
		"سوقي علي":                    "", // جزء كلمة مو كلمة كاملة
		"محمد علي حسين":               "",
		"بيت ابو احمد":                "",
		"ام كلية":                     "", // الكلمة لازم بالأول
		"":                            "",
		"علي شركة":                    "",
		"الكليات الأهلية (فرع الكرخ)": "",
	}
	for name, want := range cases {
		if got := MatchBigClient(name, kw); got != want {
			t.Errorf("%q: %q، المتوقع %q", name, got, want)
		}
	}
	// كلمة من كلمتين، والأطول تغلب
	if got := MatchBigClient("مستشفى الأهلي التخصصي", []string{"مستشفى", "مستشفى الاهلي"}); got != "مستشفى الاهلي" {
		t.Errorf("الأطول: %q", got)
	}
	if got := MatchBigClient("شركة", nil); got != "" {
		t.Errorf("بلا كلمات: %q", got)
	}
}

func TestCleanBigClientKeyword(t *testing.T) {
	if got := CleanBigClientKeyword("  مستشفى   أهلي "); got != "مستشفى أهلي" {
		t.Errorf("%q", got)
	}
}

// (ع 12-18) «اريد اعرف الخدمه الي طالعين يشتغلوها كامرات شبكات طاقه شمسيه… خليها تضاف الى الاشعار».
func TestSiteServiceLabel(t *testing.T) {
	str := func(s string) *string { return &s }
	n := func(i int) *int { return &i }
	cases := []struct {
		name string
		in   SiteService
		want string
	}{
		{"خدمتين", SiteService{SvcNames: str("كاميرات مراقبة، شبكات"), BookingType: "REGULAR"}, "كاميرات مراقبة، شبكات"},
		{"عدد الأجهزة", SiteService{SvcNames: str("كاميرات مراقبة"), BookingType: "REGULAR", DeviceCount: n(8)}, "كاميرات مراقبة · 8 أجهزة"},
		{"جهاز واحد", SiteService{SvcNames: str("GPS"), BookingType: "REGULAR", DeviceCount: n(1)}, "GPS · جهاز واحد"},
		{"صفر أجهزة ما ينكتب", SiteService{SvcNames: str("شبكات"), BookingType: "REGULAR", DeviceCount: n(0)}, "شبكات"},
		{"شمسية بلا خدمة", SiteService{BookingType: "SOLAR"}, "طاقة شمسية"},
		{"شمسية بسعة", SiteService{BookingType: "SOLAR", SolarCapacity: str("10KW")}, "طاقة شمسية (منظومة 10KW)"},
		{"صيانة بخدمة", SiteService{SvcNames: str("كاميرات مراقبة"), BookingType: "MAINTENANCE"}, "صيانة — كاميرات مراقبة"},
		{"صيانة بخدمات الزبون", SiteService{SvcCustomer: str("GPS، كاميرات"), BookingType: "MAINTENANCE"}, "صيانة — GPS، كاميرات"},
		{"صيانة بس", SiteService{BookingType: "MAINTENANCE"}, "صيانة"},
		{"كشف", SiteService{SvcNames: str("شبكات"), BookingType: "SURVEY"}, "كشف — شبكات"},
		{"بلا خدمة", SiteService{BookingType: "REGULAR", DeviceCount: n(4)}, ""},
	}
	for _, c := range cases {
		if got := c.in.Label(); got != c.want {
			t.Errorf("%s: %q، المتوقع %q", c.name, got, c.want)
		}
	}
	for i, want := range map[int]string{2: "جهازين", 10: "10 أجهزة", 11: "11 جهاز", 25: "25 جهاز"} {
		if got := DevicesCountAr(i); got != want {
			t.Errorf("%d: %q", i, got)
		}
	}
}
