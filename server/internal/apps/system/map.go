package system

import (
	"net/http"
	"regexp"
	"sort"
	"strings"

	"alamani/internal/core"
	"alamani/internal/platform/db"
	"alamani/internal/platform/httpx"
)

// ═══ «خريطة النظام» (PLAN ز١ — دازاي 12-03: «نظام من أدخله أعرف أني شنو مسوي») ═══
// تنبني من الكود نفسه: الجداول من الترحيلات، والأفعال من الكتالوج. الوصف والحالة بس مكتوبين هنا.

var ActMap = core.Define(core.ActionDef{Code: "system.map", LabelAr: "خريطة النظام: كل تطبيق وشنو بيه (جداوله، صلاحياته، صفحاته، قواعده) وحالته", OwnerOnly: true})

type appMeta struct {
	Name   string
	Group  string // الأساس · الدوام · الزبون والحجز · المواد · المشاريع والفلوس · التقييم
	Status string // ready · partial
	What   string
	Rules  string
	Later  string // اللي مؤجل
}

var meta = map[string]appMeta{
	"system":        {"النظام", "الأساس", "ready", "صحة السيرفر، كتالوج الأفعال، وهاي الخريطة", "", ""},
	"accounts":      {"الحسابات", "الأساس", "ready", "الموظفين ودخولهم وكلمات السر", "STRUCTURE.md", ""},
	"org":           {"الهيكل", "الأساس", "ready", "الوحدات والمناصب والتعيينات بنسخ", "STRUCTURE.md", ""},
	"authz":         {"الصلاحيات", "الأساس", "ready", "الأدوار والمنح ومعاينة صلاحيات أي موظف — المالك بس", "STRUCTURE.md", ""},
	"audit":         {"سجل التدقيق", "الأساس", "ready", "كل تغيير ينسجل وما ينمحي، وشاشة بفلاتر (منو، شنو، أي سجل، النتيجة، التاريخ) — الرواتب وأفعال المالك للمالك بس", "", ""},
	"workflow":      {"الموافقات", "الأساس", "ready", "مسارات «يقرر/يرفع» لكل طلب وحدود القرار", "STRUCTURE.md", ""},
	"notifications": {"الإشعارات", "الأساس", "ready", "إشعارات النظام لكل موظف", "", ""},
	"files":         {"الملفات", "الأساس", "ready", "المرفقات الخاصة (إيصالات، عقود، صور)", "", ""},
	"settings":      {"الإعدادات", "الأساس", "ready", "القوائم (أنواع المصاريف، أنواع الحجز…)", "", ""},
	"profile":       {"الملف الشخصي", "الأساس", "ready", "ملفي، والوضع، والدائرة", "", ""},
	"geo":           {"المناطق", "الأساس", "ready", "المحافظات والمناطق", "", ""},
	"attendance":    {"الحضور", "الدوام", "ready", "الجداول والعطل والبصمة وحالة اليوم والإكسل", "ATTENDANCE.md", "الوقت المهدور (DEFERRED ١)"},
	"leaves":        {"الإجازات", "الدوام", "ready", "الأنواع والقواعد والأرصدة والموافقة", "ATTENDANCE.md", ""},
	"remotehours":   {"ساعات البيت", "الدوام", "ready", "العدّاد والخطة وسعر الساعة (المالك)", "ATTENDANCE.md", ""},
	"customers":     {"الزبائن", "الزبون والحجز", "ready", "الزبائن والهواتف وVIP", "CUSTOMERS.md", "تطبيق الزبون"},
	"quality":       {"الشكاوى", "الزبون والحجز", "ready", "الشكاوى ومتابعتها، متابعة ما بعد الحجز، والصيانة الوقائية", "CUSTOMERS.md", ""},
	"solar":         {"الطاقة الشمسية", "الزبون والحجز", "ready", "الاستفسار: أسئلة المكالمة والتقدير التقريبي، التقني خلال يوم، وأبو الجودة يتأكد", "SOLAR.md", "القواعد مسودة (ت٥٧) · المرحلة ب: المنظومات بأسعار المخزن، التنصيب — تنتظر قرارك"},
	"design":        {"صيت التصاميم", "المشاريع والفلوس", "ready", "تصاميم المشروع بالتخصصات: مصمم وموعد، يرفع ويرسل، ورئيس التصميم يعتمد أو يرجّع — والمعتمد بموعده بند تقييم", "DESIGN-WORK.md", "القواعد مسودة (ت٥٩) · أدوات التصميم والنماذج (القديم) — تنتظر قرارك"},
	"training":      {"التدريب (الماتشينغ)", "التقييم", "ready", "منو يحتاج تدريب وعلى شنو: إلزامي من تقييم الليدر السيئ (7 أيام) أو اقتراح، ووحدة التدريب تدرّب وتكتب التقرير للمالك", "TRAINING.md", "القواعد مسودة (ت٦١) · المنهج ونقص المهارات بالخدمة — تنتظر قرارك"},
	"devplans":      {"تطوير الوحدة", "التقييم", "ready", "مدير الوحدة يرفع تشخيصه وخطة تطوير وحدته الشهرية (مشكلة بخطة حل، وتطوير — بموعد ومسؤول) لمدير إدارته، اللي يعتمدها أو يرجّعها بملاحظة، والمعتمدة تتابع تقدّمها", "DEVPLANS.md", "القواعد مسودة (ت٧٠)"},
	"ideas":         {"عندي فكرة", "التقييم", "ready", "الموظف يقترح تحسين، مسؤول وحدته يرد خلال 48 ساعة (نطبقها/نجربها/لا وليش) وإلا تصعد للمالك، واللي تنطبق شغل إضافي", "IDEAS.md", "القواعد مسودة (ت٦٢)"},
	"letters":       {"الكتب الرسمية", "الدوام", "ready", "الموظف يقدّم كتاب رسمي لجهة بالإدارة، والإدارة توافق أو ترفض بسبب، والموافق عليه ينطبع بترويسة", "LETTERS.md", "القواعد مسودة (ت٦٣)"},
	"itassets":      {"أجهزة تقنية المعلومات", "المواد", "ready", "جرد الحاسبات والشبكة والطابعات ومنو ماسكها، وسجل العطل والتصليح والكلفة، والموظف يبلّغ عن عطل بجهازه", "IT-ASSETS.md", "القواعد مسودة (ت٦٤)"},
	"announcements": {"الإعلانات", "الأساس", "ready", "الإدارة تنشر للكل أو لوحدة بانتهاء، والمهم يحتاج «قريت» وتشوف منو قرا", "ANNOUNCEMENTS.md", "القواعد مسودة (ت٦٥)"},
	"media":         {"الإعلام", "المشاريع والفلوس", "ready", "المشروع يتحوّل للتصوير من صفحته؛ الإعلام يحدد الموعد ويصوّر وينشر ويا الرابط، والمهندس يتبلّغ", "MEDIA.md", "القواعد مسودة (ت٦٨) · المعارض والمواد الترويجية — تنتظر قرارك"},
	"regulations":   {"لائحة العمل", "الأساس", "ready", "خمس مواد بعشرين فقرة بنص دازاي الرسمي، وكل موظف يوافق على النص الحالي — أي تعديل يطلب موافقة جديدة", "REGULATIONS.md", "المادة السادسة مسودة مطفية (بيها غرامات — تتعارض ويا «ماكو غرامات») — تنتظر قرارك"},
	"requests":      {"طلب للمدير", "الدوام", "ready", "أي موظف يرفع ملاحظة أو نقص أو طلب للمدير والمدير يرد — وبلا رد 48 ساعة يتذكّر", "REQUESTS.md", "القواعد مسودة (ت٥٨) · الطلب يروح لمسؤوله بالهيكل لو للمدير؟ ينتظر قرارك"},
	"contracts":     {"عقود الصيانة", "الزبون والحجز", "ready", "زيارة كل كم شهر — الحجز ينفتح لحاله قبل الموعد بأسبوع", "MAINTENANCE.md", "القواعد مسودة (ت٥٤) · سعر العقد السنوي وتذكير الزبون ومدة العقد تنتظر دازاي"},
	"services":      {"الخدمات والأسعار", "الزبون والحجز", "ready", "الكتالوج والأسعار بتاريخ سريان", "SERVICES.md", "ربط فاتورة الشبكات (DEFERRED ٣)"},
	"bookings":      {"الحجوزات", "الزبون والحجز", "ready", "التسجيل والكادر والمراحل والإنجاز والورق والمتابعة", "BOOKINGS.md", ""},
	"quotations":    {"عروض الأسعار", "الزبون والحجز", "ready", "العرض ونسخه وPDF", "QUOTATIONS.md", ""},
	"tools":         {"العُدد", "المواد", "ready", "عدّة الموظف والجرد والنواقص والعهدة", "INVENTORY.md", ""},
	"stock":         {"المخزن", "المواد", "ready", "المواد والحركات والحد الأدنى", "INVENTORY.md", ""},
	"purchasing":    {"المشتريات", "المواد", "ready", "الموردين وطلبات المواد والرقابة والتقرير", "INVENTORY.md", ""},
	"fleet":         {"السيارات", "المواد", "ready", "السيارات وورقها، المشاوير بالعداد، الوقود بوصل والزيت والصيانة، التقييم اليومي، الحجز المسبق، تقييم المشوار، الأعطال والحوادث، القطع، الغسل، اقتراح الاستبدال، والتنبيهات", "FLEET.md", "القواعد مسودة (ت٣٤، ت٥٥، ت٥٦) · باقي: عُدّة السيارة، بطاقات الوقود، السوّاق المخوّل، وأسئلة ❓"},
	"projects":      {"المشاريع", "المشاريع والفلوس", "ready", "المراحل والعقد والدفعات والكادر والكلفة والمتابعة", "PROJECTS.md", "الواجهة تنتقل لمركز القيادة (PLAN ز٢)"},
	"finance":       {"الأموال", "المشاريع والفلوس", "ready", "التدقيق والآجل والإيراد والمصاريف والدوّار والسندات وفحص الأرقام", "FINANCE.md", "الخطأ الفني (٨.١)"},
	"employment":    {"عقود الموظفين", "الدوام", "ready", "بداية ونهاية عقد كل موظف (تجربة، محدد، مفتوح)، التجديد بلا تداخل، والغلط يلغى بسبب؛ تنبيه قبل الانتهاء بشهر وأسبوعياً اللي بلا عقد — بلا رواتب", "EMPLOYMENT.md", "القواعد مسودة (ت٧١)"},
	"repairs":       {"صيانة الأجهزة", "الزبون والحجز", "ready", "جهاز الزبون (كاميرا، إنذار، بصمة…) بالورشة: تسجيل بموعد ← استلام ← تسليم ويا شنو انسوى، أو إلغاء بسبب؛ اللي صار له أسبوع عندنا متأخر", "REPAIRS.md", "القواعد مسودة (ت٧٢)"},
	"gps":           {"اشتراكات الـGPS", "الزبون والحجز", "ready", "بيع الجهاز، الشرائح، التجديد بسعر بتاريخ، متابعة المنتهي، والصيانة", "GPS.md", "القواعد مسودة (ت٣٣) · ربط التجديد بالإيراد ينتظر دازاي · صور المستمسكات"},
	"payroll":       {"الرواتب", "المشاريع والفلوس", "ready", "الراتب والسلف والكشف الشهري والأهداف وصافي الربح — المالك", "FINANCE.md", ""},
	"legacy":        {"الاستيراد من القديم", "الأساس", "partial", "المالك يرفع ملفات CSV (أو ZIP «كل البيانات») من النظام القديم: فحص قبل التطبيق يگول «راح ناخذ» ويا الأخطاء بالسطر، والتطبيق آمن يتكرر (يحدّث ما يكرر)، والتاريخ ينحفظ أرشيف — الصلاحيات وكلمات السر ما تنتقل", "", "العقد docs/MIGRATION-CSV.md · الملفات اللي للحين أرشيف بس (الآجل، المشاريع، العروض، الدوّار، الإجازات، العُدد، باقي السيارات والـGPS، عقود الصيانة، التقييم…) — نقلها للحي بالنسخة الجاية"},
	"evaluation":    {"التقييم", "التقييم", "ready", "النجوم والمهام والمشاكل والتقرير اليومي والحسبة الشهرية والاعتراض", "EVALUATION.md", "السيارات، الرقابة العامة، الخطط، محطات التقني — وتعريفات DELEGATED.md تنتظر مراجعتك"},
}

type MapAction struct {
	Code  string `json:"code"`
	Label string `json:"label"`
	Kind  string `json:"kind"` // owner · self · global · company · unit · public · login · direct
}

type MapApp struct {
	App     string      `json:"app"`
	Name    string      `json:"name"`
	Group   string      `json:"group"`
	Status  string      `json:"status"`
	What    string      `json:"what"`
	Rules   string      `json:"rules"`
	Later   string      `json:"later"`
	Tables  []string    `json:"tables"`
	Actions []MapAction `json:"actions"`
	Steps   int         `json:"migrations"`
}

var createRe = regexp.MustCompile(`(?i)CREATE TABLE (\w+)`)

func kindOf(d core.ActionDef) string {
	switch {
	case d.Public:
		return "public"
	case d.OwnerOnly:
		return "owner"
	case d.SelfOnly:
		return "self"
	case d.Authenticated:
		return "login"
	case d.GlobalOnly:
		return "global"
	case d.DirectOnly != "":
		return "direct"
	case d.Unscoped != "":
		return "company"
	}
	return "unit"
}

// BuildMap الخريطة من الكود.
func BuildMap() ([]MapApp, error) {
	ms, err := db.All()
	if err != nil {
		return nil, err
	}
	by := map[string]*MapApp{}
	get := func(app string) *MapApp {
		if a := by[app]; a != nil {
			return a
		}
		m, ok := meta[app]
		if !ok {
			m = appMeta{Name: app, Group: "أخرى", Status: "partial"}
		}
		a := &MapApp{App: app, Name: m.Name, Group: m.Group, Status: m.Status, What: m.What, Rules: m.Rules, Later: m.Later, Tables: []string{}, Actions: []MapAction{}}
		by[app] = a
		return a
	}
	for _, mg := range ms {
		a := get(mg.App)
		a.Steps++
		for _, t := range createRe.FindAllStringSubmatch(mg.SQL, -1) {
			a.Tables = append(a.Tables, t[1])
		}
	}
	for _, d := range core.Catalog() {
		app, _, _ := strings.Cut(string(d.Code), ".")
		get(app).Actions = append(get(app).Actions, MapAction{Code: string(d.Code), Label: d.LabelAr, Kind: kindOf(d)})
	}
	order := map[string]int{"الأساس": 0, "الدوام": 1, "الزبون والحجز": 2, "المواد": 3, "المشاريع والفلوس": 4, "التقييم": 5, "أخرى": 6}
	out := make([]MapApp, 0, len(by))
	for _, a := range by {
		sort.Strings(a.Tables)
		out = append(out, *a)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if order[out[i].Group] != order[out[j].Group] {
			return order[out[i].Group] < order[out[j].Group]
		}
		return out[i].App < out[j].App
	})
	return out, nil
}

func MountMap(rt *core.Router) {
	rt.Handle("GET /api/v1/system/map", ActMap, func(w http.ResponseWriter, r *http.Request) {
		v, err := BuildMap()
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, map[string]any{"list": v})
	})
}
