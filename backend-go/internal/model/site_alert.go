package model

import (
	"fmt"
	"strings"
	"time"
	"unicode"
)

// ═══ 📸 تنبيهات ماتركس للميدان (ع 12-16) ═══
//
// «اريد صلاحيه انطيها لموظف… لازم ماتركس يدز اشعارات صوتيه واشعارات بارزة… يبلغ الموظف المعني
// انو هذا الكادر حاليا طالع يشتغل مشروع لهذا الحجز الان هوه بالموقع اطلب منهم صور… بنفس الوقت
// لازم ماتركس يقيم الحجوزات… الي اسمائهن تبدا كلية او جامعه او مؤسسه او شركة او سوق… لازم
// يفرزهن النظام وايضا يدز بيهن اشعار».
//
// ⚠️ الفرز بالقواعد مو بالذكاء الخارجي: اسم الزبون ما يطلع لأي مزوّد (قاعدة دازاي).

const (
	SiteAlertOnSite    = "ON_SITE"
	SiteAlertBigClient = "BIG_CLIENT"
)

// SiteAlert تنبيه واحد كما يطلع بالشاشة وبالتنبيه البارز.
type SiteAlert struct {
	ID        string     `db:"id" json:"id"`
	BookingID string     `db:"bookingId" json:"bookingId"`
	Kind      string     `db:"kind" json:"kind"`
	Day       string     `db:"day" json:"day"`
	SignalAt  *time.Time `db:"signalAt" json:"signalAt"`
	Crew      *string    `db:"crew" json:"crew"`
	LeaderID  *string    `db:"leaderId" json:"leaderId"`
	Keyword   *string    `db:"keyword" json:"keyword"`
	CreatedAt time.Time  `db:"createdAt" json:"createdAt"`
	HandledAt *time.Time `db:"handledAt" json:"handledAt"`
	HandledBy *string    `db:"handledByName" json:"handledByName"`
	Note      *string    `db:"handledNote" json:"handledNote"`

	// من الحجز (وقت العرض، مو منسوخة)
	Code         string     `db:"code" json:"code"`
	Customer     *string    `db:"customer" json:"customer"`
	Address      *string    `db:"address" json:"address"`
	ScheduledAt  *time.Time `db:"scheduledAt" json:"scheduledAt"`
	Status       string     `db:"status" json:"status"`
	LeaderName   *string    `db:"leaderName" json:"leaderName"`
	LeaderPhone  *string    `db:"leaderPhone" json:"leaderPhone"`
	PhotosToday  int        `db:"photosToday" json:"photosToday"`
	PhotosTotal  int        `db:"photosTotal" json:"photosTotal"`
	LastPhotoAt  *time.Time `db:"lastPhotoAt" json:"lastPhotoAt"`
	CrewContacts []SiteCrew `db:"-" json:"crewContacts"`

	// شنو طالعين يشتغلون (ع 12-18) — من الحجز وقت العرض، و Service هي الجملة الجاهزة
	SiteService
	Service string `db:"-" json:"service"`
}

// SiteService تفاصيل خدمة الحجز كما تنقرا من القاعدة (siteServiceSQL بالمستودع) — Label يركّبها.
type SiteService struct {
	SvcNames      *string `db:"svcNames" json:"-"`
	SvcCustomer   *string `db:"svcCustomer" json:"-"`
	BookingType   string  `db:"bookingType" json:"bookingType"`
	DeviceCount   *int    `db:"deviceCount" json:"deviceCount"`
	SolarCapacity *string `db:"solarCapacity" json:"-"`
}

// Label «شنو الخدمة الي طالعين يشتغلوها» — (ع 12-18): «اريد اعرف الخدمه الي طالعين يشتغلوها
// كامرات شبكات طاقه شمسيه… خليها تضاف الى الاشعار». نفس ترتيب bookingServiceLabel.ts بالواجهة:
//   ١. خدمات الحجز (الرئيسية أول) بـ«، ».
//   ٢. حجز طاقة شمسية بلا خدمة ← «طاقة شمسية»، وتنلحق سعة المنظومة إذا معروفة.
//   ٣. صيانة/كشف/شكوى تتقدّم الخدمة (الكادر طالع يصلّح مو ينصّب)، والصيانة بلا خدمة تاخذ خدمات الزبون.
//   ٤. عدد الأجهزة إذا مسجّل.
//
// الفارغ = الحجز ما بيه خدمة محددة (الواجهة تكتب «⚠️ بلا خدمة» حتى تنشاف وتتصلّح).
func (s SiteService) Label() string {
	names := strings.TrimSpace(derefSite(s.SvcNames))
	switch s.BookingType {
	case "SOLAR":
		if names == "" {
			names = "طاقة شمسية"
		}
		if c := strings.TrimSpace(derefSite(s.SolarCapacity)); c != "" {
			names += " (منظومة " + c + ")"
		}
	case "MAINTENANCE":
		if names == "" {
			names = strings.TrimSpace(derefSite(s.SvcCustomer))
		}
		names = siteJoinKind("صيانة", names)
	case "SURVEY":
		names = siteJoinKind("كشف", names)
	case "COMPLAINT":
		names = siteJoinKind("شكوى", names)
	case "DECOR":
		if names == "" {
			names = "ديكور"
		}
	}
	if names != "" && s.DeviceCount != nil && *s.DeviceCount > 0 {
		names += " · " + DevicesCountAr(*s.DeviceCount)
	}
	return names
}

func siteJoinKind(kind, names string) string {
	if names == "" {
		return kind
	}
	return kind + " — " + names
}

func derefSite(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// DevicesCountAr عدد الأجهزة بالعربي الصحيح: جهاز واحد، جهازين، ٣-١٠ أجهزة، ١١ فأكثر جهاز.
func DevicesCountAr(n int) string {
	switch {
	case n == 1:
		return "جهاز واحد"
	case n == 2:
		return "جهازين"
	case n >= 3 && n <= 10:
		return fmt.Sprintf("%d أجهزة", n)
	default:
		return fmt.Sprintf("%d جهاز", n)
	}
}

// SiteCrew عضو كادر برقمه — حتى صاحب الصلاحية يتصل أو يراسل بضغطة.
type SiteCrew struct {
	BookingID string  `db:"bookingId" json:"-"`
	ID        string  `db:"id" json:"id"`
	Name      string  `db:"name" json:"name"`
	Phone     *string `db:"phone" json:"phone"`
	IsLeader  bool    `db:"isLeader" json:"isLeader"`
}

// BigBooking حجز جهة كبيرة بقائمة الفرز.
type BigBooking struct {
	ID          string     `db:"id" json:"id"`
	Code        string     `db:"code" json:"code"`
	Customer    string     `db:"customer" json:"customer"`
	Status      string     `db:"status" json:"status"`
	ScheduledAt *time.Time `db:"scheduledAt" json:"scheduledAt"`
	CreatedAt   time.Time  `db:"createdAt" json:"createdAt"`
	Address     *string    `db:"address" json:"address"`
	OnSiteToday bool       `db:"onSiteToday" json:"onSiteToday"`
	Keyword     string     `db:"-" json:"keyword"`
}

// DefaultBigClientKeywords البداية من طلب (ع) نصاً — القائمة الفعلية بجدول BigClientKeyword.
var DefaultBigClientKeywords = []string{"كلية", "جامعة", "مؤسسة", "شركة", "سوق"}

// NormalizeArabicName يوحّد الكتابة حتى «جامعه» = «جامعة» و«مؤسسه» = «موسسة» و«الكلية» = «كلية»:
// يشيل التشكيل والتطويل، يوحّد الألف والهمزات والتاء المربوطة والياء، ويشيل «ال» من أول كلمة.
func NormalizeArabicName(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		switch {
		case r == 'ـ' || unicode.Is(unicode.Mn, r): // تطويل وتشكيل
			continue
		case r == 'أ' || r == 'إ' || r == 'آ' || r == 'ٱ':
			r = 'ا'
		case r == 'ة':
			r = 'ه'
		case r == 'ى':
			r = 'ي'
		case r == 'ؤ':
			r = 'و'
		case r == 'ئ':
			r = 'ي'
		case unicode.IsSpace(r) || r == '-' || r == '_' || r == '/' || r == '،' || r == ',' || r == '.' || r == '(' || r == ')':
			r = ' '
		}
		b.WriteRune(unicode.ToLower(r))
	}
	out := strings.Join(strings.Fields(b.String()), " ")
	if strings.HasPrefix(out, "ال") && len([]rune(out)) > 4 {
		out = string([]rune(out)[2:])
	}
	return out
}

// MatchBigClient يرجّع الكلمة الي يبدي بيها الاسم (كلمة كاملة، مو جزء كلمة: «سوق» ✓ «سوقي» ✗)،
// أو "" إذا الاسم عادي. الكلمة ممكن تكون أكثر من كلمة («معمل», «مستشفى الأهلي»).
func MatchBigClient(name string, keywords []string) string {
	n := NormalizeArabicName(name)
	if n == "" {
		return ""
	}
	best := ""
	bestLen := 0
	for _, k := range keywords {
		nk := NormalizeArabicName(k)
		if nk == "" {
			continue
		}
		if n == nk || strings.HasPrefix(n, nk+" ") {
			if l := len([]rune(nk)); l > bestLen {
				best, bestLen = strings.TrimSpace(k), l
			}
		}
	}
	return best
}

// CleanBigClientKeyword ينظّف كلمة قبل الحفظ — فراغات زايدة وطول معقول.
func CleanBigClientKeyword(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 40 {
		s = string(r[:40])
	}
	return s
}
