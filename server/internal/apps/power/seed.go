package power

import (
	"encoding/json"
	"strconv"
	"strings"

	"alamani/internal/platform/db"
)

// قوالب النظام لقوائم الفحص وفئات الأعطال — من البحث (POWER.md §٠):
// NFPA 110 (فحص أسبوعي، تشغيل شهري ≥30٪ حمل لـ30 دقيقة، حمل اصطناعي سنوي 50/75/100٪)،
// صيانة الدهن والفلاتر كل 250 ساعة أو 6 أشهر، NETA MTS/NFPA 70B للقواطع (بصري كل 6 أشهر وكهربائي سنوي)،
// وظروف العراق (العجاج والحر: نظافة الرادييتر، ماء بالديزل).
// القوالب تنحفظ مرة وحدة بالترحيل — بعدها المدير يضيف قوائمه من الشاشة (القديمة ما تتعدل، تتوقف وتنضاف نسخة).

// Item بند بقائمة الفحص: شنو ينفحص، **وطريقة الفحص**، ونوعه ومداه، وإذا حرج (فشله يفتح عطل).
type Item struct {
	Code     string   `json:"code"`
	Label    string   `json:"label"`
	Method   string   `json:"method"`
	Type     string   `json:"type"` // check · number · text
	Unit     string   `json:"unit,omitempty"`
	Min      *float64 `json:"min,omitempty"`
	Max      *float64 `json:"max,omitempty"`
	Critical bool     `json:"critical,omitempty"`
}

type template struct {
	Code, Name, Target, Kind, Ref string
	Photos, Minutes               int
	Items                         []Item
}

func f(v float64) *float64 { return &v }

func ck(code, label, method string, critical bool) Item {
	return Item{Code: code, Label: label, Method: method, Type: "check", Critical: critical}
}
func num(code, label, unit, method string, min, max *float64, critical bool) Item {
	return Item{Code: code, Label: label, Method: method, Type: "number", Unit: unit, Min: min, Max: max, Critical: critical}
}

var templates = []template{
	{Code: "gen_daily", Name: "الفحص اليومي للمولدة", Target: "generator", Kind: "inspection", Photos: 1, Minutes: 10, Ref: "NFPA 110 — الفحص الدوري + كتالوج المصنع", Items: []Item{
		ck("panel_alarms", "لوحة الكنترول والإنذارات", "شوف شاشة الكنترول: ماكو إنذار أحمر أو أصفر، وكل اللمبات طبيعية. صوّر الشاشة.", true),
		ck("leaks", "تسريب دهن أو ماي أو وقود", "دور حول المولدة وتحتها بالضوء: الأرضية، الخراطيم، الوصلات، تحت الكارتير.", true),
		num("fuel_level", "مستوى الوقود", "%", "من مؤشر الخزان أو العصا المدرّجة. أقل من 25٪ = اطلب تعبئة.", f(25), f(100), false),
		ck("oil_level", "مستوى الدهن", "والمحرك طافي من 10 دقايق: اسحب العصا، نظّفها، رجّعها واقرا — لازم بين MIN وMAX.", true),
		ck("coolant_level", "مستوى ماي الرادييتر", "من خزان التمدد والمحرك بارد. لا تفتح غطا الرادييتر وهو حار أبداً.", false),
		num("battery_v", "فولتية البطارية", "فولت", "بالملتيميتر على أقطاب البطارية والمولدة طافية: 12.4–13 (نظام 12) أو 24.8–26 (نظام 24).", f(12.2), f(28.8), false),
		ck("air_filter", "مؤشر فلتر الهوا", "مؤشر الانسداد: أخضر = سليم، أحمر = بدّل الفلتر.", false),
		ck("surroundings", "نظافة المكان والتهوية", "ماكو أغراض تسد فتحات الهوا، وماكو مواد تشتعل قرب العادم.", false),
		num("run_hours", "عداد ساعات التشغيل", "ساعة", "من شاشة الكنترول — اكتبه مثل ما هو.", f(0), f(500000), false),
	}},
	{Code: "gen_weekly", Name: "الفحص الأسبوعي للمولدة", Target: "generator", Kind: "inspection", Photos: 2, Minutes: 20, Ref: "NFPA 110 — الفحص الأسبوعي", Items: []Item{
		ck("belts", "السيورات (الشدّ والتشقق)", "اضغط بالإبهام بنص السير: ينزل 10–15 ملم، وماكو تشقق أو لمعان.", false),
		ck("hoses", "الخراطيم والكلبسات", "اعصر الخراطيم: ماكو انتفاخ أو تشقق أو ليونة زايدة، والكلبسات مشدودة.", false),
		ck("battery_terminals", "أقطاب البطارية", "ماكو أكسدة بيضة/خضرة، والأقطاب ما تتحرك باليد.", false),
		ck("battery_charger", "شاحن البطارية يشتغل", "لمبة الشاحن شغالة وفولتية الشحن 13.2–13.8 (نظام 12).", false),
		ck("exhaust", "العادم والوصلات", "ماكو سخام حول الوصلات (علامة تسريب غاز العادم)، والعازل الحراري سليم.", false),
		ck("radiator_fins", "نظافة الرادييتر", "شوف الزعانف ضد الضوء: الغبار والعجاج يسدها ويرفع الحرارة بالصيف. نظّف بالهوا من الداخل للخارج.", false),
		ck("fuel_water", "ماي أو رواسب بالوقود", "افتح صمام التصريف بفاصل الماي لحد ما يطلع ديزل صافي.", true),
		ck("ats_mode", "مفتاح التحويل على «تلقائي»", "مفتاح الـATS والكنترول على AUTO مو MANUAL أو OFF.", true),
		ck("mounts", "قواعد التثبيت ومخمّدات الاهتزاز", "البراغي مشدودة، والمطاط مو متشقق أو ممعوص.", false),
	}},
	{Code: "gen_monthly_load", Name: "تشغيل شهري تحت الحمل", Target: "generator", Kind: "inspection", Photos: 2, Minutes: 40, Ref: "NFPA 110 §8.4.2 — ≥30٪ من الحمل لـ30 دقيقة", Items: []Item{
		num("load_pct", "نسبة الحمل", "%", "من شاشة الكنترول بعد 10 دقايق تشغيل. أقل من 30٪ يسبب «ترطيب العادم» (wet stacking).", f(30), f(110), false),
		num("run_minutes", "مدة التشغيل", "دقيقة", "من ساعة التشغيل للإطفاء — أقل شي 30 دقيقة.", f(30), f(600), false),
		num("oil_pressure", "ضغط الدهن", "بار", "من العداد والمحرك حار — الطبيعي تقريباً 2–5 بار (راجع الكتالوج).", f(1.5), f(7), true),
		num("coolant_temp", "حرارة الماي", "°م", "من الشاشة بعد ما تستقر — الطبيعي 75–95.", f(60), f(98), true),
		num("voltage", "الفولتية (فاز–نيوترال)", "فولت", "من الشاشة أو بالملتيميتر على كل فاز — الطبيعي 220–240.", f(207), f(253), false),
		num("freq", "التردد", "هرتز", "50 هرتز ± 1.", f(49), f(51), true),
		ck("exhaust_color", "لون الدخان تحت الحمل", "شفاف/رمادي خفيف = طبيعي · أسود = وقود زايد أو هوا قليل · أبيض = ماي أو وقود ما يحترق · أزرق = يحرق دهن.", false),
		ck("vibration_noise", "صوت واهتزاز", "قارن ويا الطبيعي: ماكو طگطگة أو صفير أو اهتزاز زايد.", false),
		ck("ats_transfer", "اختبار التحويل التلقائي", "افصل الوطنية بالقاطع الرئيسي: المولدة لازم تاخذ الحمل خلال 10 ثواني، وترجع بعد رجوع الوطنية.", true),
		ck("shutdowns_armed", "الحمايات مفعّلة بعد الفحص", "تأكد إن كل حمايات الإطفاء والمفتاح رجعت على AUTO.", true),
	}},
	{Code: "gen_service_250", Name: "صيانة 250 ساعة (أو 6 أشهر)", Target: "generator", Kind: "maintenance", Photos: 3, Minutes: 90, Ref: "كتالوج المصنع — دهن وفلاتر كل 250 ساعة أو 6 أشهر أيهما أول", Items: []Item{
		ck("oil_change", "تبديل الدهن", "شغّل 5 دقايق حتى يسخن، طفّي، فرّغ من البلاعة، بدّل الحلقة، وعبّي بالنوع والكمية حسب الكتالوج.", true),
		ck("oil_filter", "تبديل فلتر الدهن", "ادهن حلقة الفلتر الجديد بدهن نظيف، وسدّه باليد ¾ لفة بعد ما يلمس.", true),
		ck("fuel_filters", "تبديل فلاتر الوقود", "الأولي والثانوي — وبعدها نفّس الهوا من المنظومة قبل التشغيل.", false),
		ck("air_filter", "فحص أو تبديل فلتر الهوا", "حسب المؤشر — وبالعجاج أبكر.", false),
		ck("belts", "فحص وشدّ السيورات", "مثل الأسبوعي، وبدّل المتشقق.", false),
		num("oil_liters", "كمية الدهن الجديد", "لتر", "الكمية اللي انصبّت فعلاً.", f(1), f(500), false),
		num("run_hours", "عداد الساعات عند الصيانة", "ساعة", "من الشاشة — منه يبدي حساب الصيانة الجاية.", f(0), f(500000), false),
		{Code: "oil_sample", Label: "عينة دهن للتحليل (اختياري)", Method: "إذا انأخذت: رقم العينة والمختبر.", Type: "text"},
		ck("test_run", "تشغيل تجريبي بعد الصيانة", "ماكو تسريب من الفلاتر، وضغط الدهن طبيعي خلال 10 ثواني.", true),
	}},
	{Code: "gen_annual", Name: "الفحص السنوي والحمل الاصطناعي", Target: "generator", Kind: "maintenance", Photos: 3, Minutes: 240, Ref: "NFPA 110 §8.4.9 — Load bank 50/75/100٪ + NFPA 70B", Items: []Item{
		ck("loadbank_50", "حمل 50٪ لمدة 30 دقيقة", "بجهاز الحمل الاصطناعي (Load bank) — سجّل القراءات كل 10 دقايق.", false),
		ck("loadbank_75", "حمل 75٪ لمدة 60 دقيقة", "نفس الشي — الحرارة والضغط مستقرين.", false),
		ck("loadbank_100", "حمل 100٪ لمدة 120 دقيقة", "الفولتية والتردد ثابتين، وماكو دخان أسود مستمر.", true),
		ck("coolant_test", "فحص سائل التبريد", "نسبة المانع والـpH بالشرائط أو الريفراكتوميتر. التبديل الكامل كل 2–3 سنين.", false),
		ck("fuel_polish", "فحص وتنقية الوقود المخزون", "عينة من قاع الخزان: ماكو ماي أو طحالب أو رواسب.", false),
		ck("thermal_scan", "مسح حراري للوصلات واللوحة", "بكاميرا حرارية والحمل شغال: نقطة أسخن من شبيهاتها بـ10°م = رخاوة أو تآكل.", true),
		ck("torque_check", "شدّ البراغي والوصلات الكهربائية", "بمفتاح العزم حسب جدول المصنع.", false),
		ck("safety_shutdowns", "اختبار حمايات الإطفاء", "ضغط دهن واطي، حرارة عالية، سرعة زايدة، زر الطوارئ — كلها لازم تطفي.", true),
		ck("battery_load", "اختبار البطارية تحت الحمل", "عمرها 3–5 سنين؛ نزول الفولتية تحت 9.6 بالتشغيل = تبديل.", false),
	}},
	{Code: "brk_visual", Name: "فحص القاطع الدوري (بصري وميكانيكي)", Target: "breaker", Kind: "inspection", Photos: 1, Minutes: 10, Ref: "NETA MTS / NFPA 70B — بصري وميكانيكي كل 6 أشهر", Items: []Item{
		ck("loto", "العزل والقفل قبل الفتح (LOTO)", "افصل المصدر، ركّب القفل والبطاقة، وتأكد بالفاحص إن ماكو فولتية.", true),
		ck("heat_marks", "آثار حرارة أو احتراق", "تغيّر لون، ذوبان، ريحة احتراق على القاطع أو الوصلات.", true),
		ck("terminals", "شدّ البراغي والوصلات", "بمفك عازل حسب عزم المصنع — الرخو يسخن ويحرق.", false),
		ck("dust_moisture", "غبار أو رطوبة", "داخل اللوحة وعلى القاطع.", false),
		ck("mechanical_op", "التشغيل الميكانيكي", "افتح وسدّ 3 مرات: الحركة ناعمة والمقبض ما يعلگ.", false),
		ck("rcd_test_btn", "زر الاختبار (للتفاضلي RCD)", "اضغط زر T: لازم يفصل فوراً. للقواطع العادية علّمه سليم.", false),
		num("load_current", "تيار الحمل", "أمبير", "بالكلامب ميتر على الخط والحمل شغال.", f(0), f(6300), false),
		ck("label_ok", "لاصق التعريف واضح", "مكتوب شنو يغذي القاطع.", false),
	}},
	{Code: "brk_test", Name: "الفحص الكهربائي السنوي للقاطع", Target: "breaker", Kind: "maintenance", Photos: 2, Minutes: 45, Ref: "NETA MTS — مقاومة العزل والتلامس واختبار الفصل", Items: []Item{
		num("insulation", "مقاومة العزل", "ميغا أوم", "جهاز الميغر 500–1000 فولت بين الفازات وبين كل فاز والأرضي والقاطع مفصول. أقل من 1 ميغا أوم = مرفوض.", f(1), f(100000), true),
		num("contact_res", "مقاومة التلامس", "مايكرو أوم", "بجهاز micro-ohm لكل فاز — فرق أكثر من 50٪ بين الفازات = تآكل بالنقاط.", f(0), f(5000), false),
		ck("trip_test", "اختبار الفصل بحقن التيار", "احقن تيار بقيمة الحماية وتأكد إنه يفصل بالزمن حسب منحنى المصنع.", true),
		num("rcd_trip_ms", "زمن فصل التفاضلي", "ملي ثانية", "بجهاز اختبار RCD عند 1×IΔn — أقل من 300 (للعادي خلّيه 0).", f(0), f(300), false),
		ck("thermal", "مسح حراري تحت الحمل", "نقطة أسخن بـ10°م من شبيهاتها = شد أو تبديل.", true),
		ck("earth_continuity", "استمرارية الأرضي", "بجهاز الاستمرارية — المقاومة واطية وثابتة.", true),
	}},
	{Code: "panel_inspect", Name: "الفحص الشهري للوحة التوزيع", Target: "panel", Kind: "inspection", Photos: 2, Minutes: 15, Ref: "NFPA 70B — فحص اللوحات", Items: []Item{
		ck("door_lock", "الباب والقفل وعلامة الخطر", "الباب يتسكّر ومقفول، وعلامة «خطر كهرباء» موجودة.", false),
		ck("thermal", "سخونة القواطع والقضبان", "بكاميرا حرارية أو بظهر اليد على الغطاء (مو على الأجزاء المكشوفة).", true),
		num("voltage_l1", "فولتية الفاز الأول", "فولت", "بالملتيميتر فاز–نيوترال.", f(207), f(253), false),
		num("voltage_l2", "فولتية الفاز الثاني", "فولت", "بالملتيميتر فاز–نيوترال.", f(207), f(253), false),
		num("voltage_l3", "فولتية الفاز الثالث", "فولت", "بالملتيميتر فاز–نيوترال.", f(207), f(253), false),
		ck("phase_balance", "توازن الأحمال بين الفازات", "كلامب على الفازات الثلاثة: الفرق بين أعلى وأوطى فاز ما يزيد عن 20٪.", false),
		ck("neutral_earth", "النيوترال والأرضي مشدودين", "قضيب النيوترال والأرضي — ماكو رخاوة أو سخونة.", true),
		num("tripped_count", "عدد القواطع النازلة هسه", "قاطع", "أي قاطع نازل سجّل عليه حركة «فصل» ويا السبب.", f(0), f(0), false),
		ck("cleanliness", "نظافة اللوحة وماكو أسلاك مكشوفة", "ماكو غبار متراكم، ولا أسلاك عارية، ولا وصلات مؤقتة.", true),
	}},
}

// فئات الأعطال (قوائم settings — المدير يضيف ويوقف). `hint` = الخطورة المقترحة للذكاء.
type category struct{ Code, Name, Hint string }

var genFaults = []category{
	{"no_start", "ما تشتغل", "critical"}, {"stops", "تطفي لحالها", "major"}, {"overheat", "حرارة عالية", "major"},
	{"low_oil_pressure", "ضغط دهن واطي", "critical"}, {"fuel_system", "منظومة الوقود / هوا بالوقود", "major"},
	{"battery_starter", "البطارية أو السلف", "major"}, {"avr_voltage", "الفولتية والـAVR", "major"},
	{"frequency", "التردد والگفرنر", "major"}, {"overload", "حمل زايد", "major"}, {"leak", "تسريب دهن أو ماي أو وقود", "major"},
	{"noise_vibration", "صوت أو اهتزاز", "minor"}, {"exhaust_smoke", "دخان غير طبيعي", "minor"},
	{"ats", "مفتاح التحويل ATS", "major"}, {"controller", "لوحة الكنترول والحساسات", "minor"}, {"other_gen", "غير ذلك", "minor"},
}

var elecFaults = []category{
	{"short_circuit", "قصر (شورت)", "critical"}, {"overload", "حمل زايد", "major"}, {"earth_fault", "تسريب أرضي", "critical"},
	{"open_circuit", "قطع بالدائرة", "major"}, {"phase_loss", "فقدان فاز", "critical"}, {"voltage_unbalance", "عدم توازن الفولتية", "major"},
	{"low_voltage", "فولتية واطية", "major"}, {"high_voltage", "فولتية عالية", "critical"}, {"insulation", "انهيار العزل", "critical"},
	{"nuisance_trip", "فصل متكرر بلا سبب واضح", "major"}, {"mechanical", "عطل ميكانيكي بالقاطع (يعلگ)", "major"},
	{"loose_connection", "رخاوة وسخونة وصلة", "major"}, {"arc", "شرارة أو قوس كهربائي", "critical"},
	{"neutral", "مشكلة النيوترال", "critical"}, {"other_elec", "غير ذلك", "minor"},
}

// SeverityHint الخطورة المقترحة لكل فئة (الفئة اللي ضافها المدير = «متوسطة»).
func SeverityHint(code string) string {
	for _, l := range [][]category{genFaults, elecFaults} {
		for _, c := range l {
			if c.Code == code {
				return c.Hint
			}
		}
	}
	return "major"
}

func q(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func seedSQL() string {
	var b strings.Builder
	for _, t := range templates {
		items, _ := json.Marshal(t.Items)
		b.WriteString("INSERT INTO power_checklists (code, name, target, kind, items, min_photos, min_minutes, reference) VALUES (" +
			q(t.Code) + ", " + q(t.Name) + ", " + q(t.Target) + ", " + q(t.Kind) + ", " + q(string(items)) + "::jsonb, " +
			strconv.Itoa(t.Photos) + ", " + strconv.Itoa(t.Minutes) + ", " + q(t.Ref) + ");\n")
	}
	for _, kl := range []struct {
		kind string
		l    []category
	}{{KindGenFaults, genFaults}, {KindElecFaults, elecFaults}} {
		for i, c := range kl.l {
			b.WriteString("INSERT INTO settings_items (kind, code, name_ar, sort_order) VALUES (" + q(kl.kind) + ", " + q(c.Code) + ", " + q(c.Name) + ", " + strconv.Itoa((i+1)*10) + ");\n")
		}
	}
	return b.String()
}

func init() {
	db.Register(db.Migration{Version: 151, App: "power", Name: "power_seed_checklists_fault_categories", SQL: seedSQL()})
}
