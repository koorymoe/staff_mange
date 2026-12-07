package agents

import (
	"time"

	"alamani/internal/core"
)

// ═══ الفريق (AI-PORT ٤.٧ — الوكلاء القدامى ← فريق v2) ═══
// التعريف هنا بالكود، و«جهّز الفريق» يفتح الناقص منهم حسابات agent **موقوفة**.
// السقف اليومي من القديم (config.go): ماتركس 0.5$ (ينقسم شغله على أربعة — دماغه الداخلي 2$)،
// ايريس/كمال 0.5$، الجودة 0.2$، الحجوزات 0.2$. الشهري = اليومي × 30.
// «مراجع الحسابات» ما ينفتح: شغله كله فلوس وهي ممنوعة على الوكيل (سؤال ٦).

type Member struct {
	Code     string  `json:"code"`
	NameAr   string  `json:"nameAr"`
	JobAr    string  `json:"jobAr"`
	Color    string  `json:"color"`
	Brain    string  `json:"brain"` // internal · external
	Legacy   string  `json:"legacy"`
	DailyUSD float64 `json:"dailyUsd"`
	Sort     int     `json:"sort"`
}

var Team = []Member{
	{"coordinator", "المنسق", "يقترح كادر وموعد كل حجز، ويكلّف كادر باچر اللي ما انحدد، وينبّه على الحجز بلا كادر", "#2563eb", "internal", "MATRIX", 0.5, 10},
	{"auditor", "المدقق", "عيون الرقابة: الورق الناقص والتأخير — يبلّغ بس، والفواتير والفلوس للبشر", "#7c3aed", "internal", "MATRIX", 0.5, 20},
	{"performance", "مراقب الأداء", "يجمع دليل الأداء (التوقعات، «راقب فلان») — التقييم يحسبه تطبيق التقييم بقواعده", "#0d9488", "internal", "MATRIX", 0.5, 30},
	{"gm", "المدير العام", "رسالة الصبح وصندوق القرارات وأوامر المالك — يقترح وما ينفّذ إلا بموافقة", "#ea580c", "internal", "MATRIX", 0.5, 40},
	{"kamal", "كمال", "سكرتير المالك: يجاوب ويحضّر مسودات ما تنرسل إلا بتأكيد — الوحيد اللي ممكن يشوف الأسماء (بقرار المالك)", "#db2777", "internal", "IRIS", 0.5, 50},
	{"quality", "الجودة", "يتابع الزبون بعد الشغل (واتساب) — يشتغل بالمرحلة ٦", "#16a34a", "external", "QUALITY", 0.2, 60},
	{"customer_service", "خدمة الزبائن", "ياخذ تفاصيل الحجز من الزبون ويثبّت (واتساب ومكالمات) — يشتغل بالمرحلة ٦", "#0891b2", "external", "BOOKING", 0.2, 70},
}

// KamalCode الوكيل الوحيد اللي القاعدة تسمح له يشوف الأسماء.
const KamalCode = "kamal"

// ═══ أنواع الأفعال (السلّم لكل وكيل × نوع) ═══
// Action = فعل الخدمة اللي ينفّذه النوع («» = إشعار بس، بلا كتابة على بيانات أحد).
// النوع اللي فعله ممنوع على الوكيل (core.AgentForbidden) = «ممنوع» — ماكو درجة فوگ «مطفي».

type Kind struct {
	Code    string      `json:"code"`
	LabelAr string      `json:"labelAr"`
	Action  core.Action `json:"action"`
	Agents  []string    `json:"agents"` // الوكلاء اللي يخصهم (للشاشة)
}

var Kinds = []Kind{
	{"reminder", "تذكير تلقائي (إشعار بس)", "", []string{"coordinator", "auditor", "gm"}},
	{"escalate", "تصعيد للمدير بعد ٤٨ ساعة (إشعار)", "", []string{"auditor", "gm"}},
	{"crew_tomorrow", "تكليف كادر حجز باچر اللي ما انحدد", "bookings.coordinate", []string{"coordinator"}},
	{"complaint_followup", "متابعة شكوى: ملاحظة واتصال", "quality.handle", []string{"quality"}},
	{"invoice_audit", "تدقيق فاتورة الحجز", "finance.audit", []string{"auditor"}},
	{"rate_staff", "تقييم موظف بنجوم", "evaluation.monitor", []string{"performance"}},
	{"assign_position", "تعيين موظف بمنصب", "org.assign_position", []string{"gm"}},
	{"grant_permission", "منح صلاحية", "authz.manage", []string{"gm"}},
}

// KindByCode النوع برمزه.
func KindByCode(code string) (Kind, bool) {
	for _, k := range Kinds {
		if k.Code == code {
			return k, true
		}
	}
	return Kind{}, false
}

// Forbidden سبب منع النوع على الوكيل (فاضي = مسموح يتدرّج). فعل مو معروف بالكتالوج = ممنوع.
func (k Kind) Forbidden() string {
	if k.Action == "" {
		return ""
	}
	d, ok := core.Lookup(k.Action)
	if !ok {
		return "unknown"
	}
	return core.AgentForbidden(d)
}

// الدرجات بالترتيب.
var levelRank = map[string]int{"off": 0, "read": 1, "suggest": 2, "auto": 3}

var LevelAr = map[string]string{"off": "مطفي", "read": "يشوف بس", "suggest": "يقترح", "auto": "ينفّذ لحاله"}

// Window نافذة البوابة والنزول التلقائي (القديم: 30 يوم).
const Window = 30 * 24 * time.Hour

// MaxPendingLessons حد الدروس اللي يقترحها الوكيل وتنتظر (القديم: 10).
const MaxPendingLessons = 10

// MaxDevPerDay حد طلبات التطوير لكل وكيل باليوم (القديم: 5).
const MaxDevPerDay = 5

// Profile ملف الوكيل ويا صرفه.
type Profile struct {
	ID          string     `json:"id"`
	Code        string     `json:"code"`
	NameAr      string     `json:"nameAr"`
	JobAr       string     `json:"jobAr"`
	Color       string     `json:"color"`
	Brain       string     `json:"brain"`
	Model       string     `json:"model"`
	Legacy      *string    `json:"legacy"`
	SeesNames   bool       `json:"seesNames"`
	DailyUSD    float64    `json:"dailyUsd"`
	MonthlyUSD  float64    `json:"monthlyUsd"`
	Stopped     bool       `json:"stopped"`
	StopReason  *string    `json:"stopReason"`
	StoppedAt   *time.Time `json:"stoppedAt"`
	SpentToday  float64    `json:"spentToday"`
	SpentMonth  float64    `json:"spentMonth"`
	Levels      []Level    `json:"levels"`
	LastAction  *time.Time `json:"lastAction"`
	PendingReqs int        `json:"pendingRequests"`
}

// Config الإعدادات العامة.
type Config struct {
	DailyUSD    float64    `json:"dailyUsd"`
	MonthlyUSD  float64    `json:"monthlyUsd"`
	Stopped     bool       `json:"stopped"`
	StopReason  *string    `json:"stopReason"`
	StoppedAt   *time.Time `json:"stoppedAt"`
	KamalNames  string     `json:"kamalNames"`
	GateDecided int        `json:"gateDecided"`
	GatePct     int        `json:"gatePct"`
	AutoPerDay  int        `json:"autoPerDay"`
	DemoteAfter int        `json:"demoteAfter"`
	SpentToday  float64    `json:"spentToday"`
	SpentMonth  float64    `json:"spentMonth"`
}

// Level درجة وكيل بنوع فعل، ويا البوابة.
type Level struct {
	Kind      string     `json:"kind"`
	LabelAr   string     `json:"labelAr"`
	Level     string     `json:"level"`
	Forbidden string     `json:"forbidden,omitempty"` // سبب المنع بالكود
	Decided   int        `json:"decided"`
	Accepted  int        `json:"accepted"`
	Pct       int        `json:"pct"`
	Bad       int        `json:"bad"` // رفض وتراجع بالنافذة
	Eligible  bool       `json:"eligible"`
	ChangedAt *time.Time `json:"changedAt"`
	Reason    *string    `json:"reason"`
}
