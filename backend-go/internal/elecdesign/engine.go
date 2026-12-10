package elecdesign

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// ═══ محرك تصميم الكهرباء — حساب بس، بلا قاعدة ولا شبكة ═══
// كل رقم يطلع من هنا إله «محسوب» (Calc) و«المعتمد» (Final). المعتمد = المحسوب إلا إذا المصمم
// كتب رقم بإيده (Overrides) — وهذا اللي ينبني عليه الباقي. يعني الإدخال اليدوي يغلب دائماً،
// والحساب يبقى ظاهر جنبه حتى المراجع يشوف الفرق.
//
// المراجع الهندسية (مكتوبة جنب كل معادلة):
//   IEC 62548-1:2023 (مصفوفات الألواح: حدود الجهد، فيوزات السلاسل، العوازل)،
//   IEC 60364-5-52 (مقاطع الكابلات وتحمّلها، هبوط الجهد)، IEC 60364-7-712 (منظومات PV)،
//   BS 7430 / IEEE 80 (التأريض: قضيب واحد ومجموعة قضبان بخط).

// Inputs كل مدخلات التصميم — كلها يدوية، والفراغ = الافتراضي المكتوب بـDefaults.
type Inputs struct {
	Loads     LoadsIn     `json:"loads"`
	PV        PVIn        `json:"pv"`
	Cables    CablesIn    `json:"cables"`
	Inverters InvertersIn `json:"inverters"`
	Dist      DistIn      `json:"ats"` // المفتاح «ats» من أول نسخة (ثابت بالقاعدة) — المعنى: بورد الكهرباء
	Earthing  EarthingIn  `json:"earthing"`
	Battery   BatteryIn   `json:"battery"`
	Board     BoardIn     `json:"board"`
}

// ── ١ الأحمال ──
type Appliance struct {
	Name       string  `json:"name"`
	Watts      float64 `json:"watts"`
	Qty        float64 `json:"qty"`
	DayHours   float64 `json:"dayHours"`
	NightHours float64 `json:"nightHours"`
	Surge      float64 `json:"surge"` // معامل الإقلاع (محرك/مكيف ≈ 3، إنارة = 1)
}
type LoadsIn struct {
	Items      []Appliance `json:"items"`
	Diversity  float64     `json:"diversity"`  // معامل التزامن (0.5–1) — مو كل شي يشتغل سوا
	GridHours  float64     `json:"gridHours"`  // ساعات الوطنية باليوم
	Generator  bool        `json:"generator"`  // أكو مولدة (أهلية أو خاصة)
	SystemType string      `json:"systemType"` // auto · on_grid · off_grid · hybrid
	Phases     int         `json:"phases"`     // 1 أو 3
}

// ── ٢ الألواح ──
type PVIn struct {
	PanelW       float64 `json:"panelW"`
	Voc          float64 `json:"voc"`
	Vmp          float64 `json:"vmp"`
	Isc          float64 `json:"isc"`
	Imp          float64 `json:"imp"`
	CoefVoc      float64 `json:"coefVoc"` // %/°C (سالب)
	SunHours     float64 `json:"sunHours"`
	PR           float64 `json:"pr"`       // نسبة الأداء (الخسائر: حرارة، غبار، كابلات، إنفرتر)
	TMin         float64 `json:"tMin"`     // أبرد صبح بالشتاء °C
	TCellMax     float64 `json:"tCellMax"` // حرارة الخلية بالصيف °C
	MpptMinV     float64 `json:"mpptMinV"`
	MpptMaxV     float64 `json:"mpptMaxV"`
	MaxDcV       float64 `json:"maxDcV"`
	MaxIscMppt   float64 `json:"maxIscMppt"` // أقصى تيار قصر لكل MPPT
	MpptCount    int     `json:"mpptCount"`  // لكل إنفرتر
	CoverDayLoad bool    `json:"coverDayLoad"`
}

// ── ٣ الكابلات ──
type CableRun struct {
	Name     string  `json:"name"`
	Kind     string  `json:"kind"` // dc · ac1 · ac3
	Current  float64 `json:"current"`
	Length   float64 `json:"length"` // متر باتجاه واحد
	Voltage  float64 `json:"voltage"`
	MaxDrop  float64 `json:"maxDrop"` // %
	Material string  `json:"material"`
	Auto     bool    `json:"auto,omitempty"` // انولّد من الأقسام الثانية (المصمم يگدر يعدّله)
}
type CablesIn struct {
	Runs       []CableRun `json:"runs"`
	PVLength   float64    `json:"pvLength"`   // طول كابل الألواح للإنفرتر
	BattLength float64    `json:"battLength"` // طول كابل البطارية
	ACLength   float64    `json:"acLength"`   // طول خرج الإنفرتر للبورد
}

// ── ٤ الإنفرترات ──
type InvertersIn struct {
	UnitKW      float64 `json:"unitKW"`
	SurgeFactor float64 `json:"surgeFactor"` // ذروة الإنفرتر ÷ قدرته (عادة 2)
	UnitPhases  int     `json:"unitPhases"`  // الإنفرتر نفسه 1 أو 3 فاز
	Margin      float64 `json:"margin"`      // هامش فوگ الذروة (1.25)
	MaxParallel int     `json:"maxParallel"` // أقصى عدد بالتوازي حسب الشركة المصنّعة
	MaxPvW      float64 `json:"maxPvW"`      // أقصى ألواح لكل إنفرتر
}

// ── ٥ بورد الكهرباء (لوحة التوزيع) — «ATS» بكلام المالك (12-10) ──
type DistIn struct {
	Levels    int      `json:"levels"`    // 1 = بورد رئيسي بس · 2 = رئيسي + بوردات فرعية (مرحلتين)
	SubBoards int      `json:"subBoards"` // عدد البوردات الفرعية (طابق/جناح) بالمرحلتين
	FeederLen float64  `json:"feederLen"` // طول كابل التغذية من الرئيسي للفرعي (m)
	Phases    int      `json:"phases"`    // 1 أو 3
	Sources   []string `json:"sources"`   // مصادر الدخول بالأولوية: solar · grid · generator (2+ = تحويل تلقائي)
	DelaySec  float64  `json:"delaySec"`
	Spare     float64  `json:"spare"` // احتياط فراغات البورد (0.2 = 20%)
}

// ── ٦ التأريض ──
type EarthingIn struct {
	System      string  `json:"system"`      // TT · TN-S · TN-C-S
	Resistivity float64 `json:"resistivity"` // Ω·m
	RodLength   float64 `json:"rodLength"`   // m
	RodDiamMM   float64 `json:"rodDiamMM"`
	Spacing     float64 `json:"spacing"` // m
	TargetOhm   float64 `json:"targetOhm"`
}

// ── ٧ البطاريات ──
type BatteryIn struct {
	SystemV     float64 `json:"systemV"`
	UnitV       float64 `json:"unitV"`
	UnitAh      float64 `json:"unitAh"`
	DoD         float64 `json:"dod"`
	Efficiency  float64 `json:"efficiency"`
	Autonomy    float64 `json:"autonomy"` // ليالي/أيام
	UnitMaxA    float64 `json:"unitMaxA"` // أقصى تفريغ للوحدة
	Chemistry   string  `json:"chemistry"`
	ExtraNightH float64 `json:"extraNightH"` // ساعات انقطاع زايدة بالنهار تنحسب على البطارية
}

// ── ٨ البورد والحماية ──
type BoardIn struct {
	ModuleMaxFuse float64 `json:"moduleMaxFuse"` // أقصى فيوز توالي للوح (من الداتا شيت)
	RCDmA         float64 `json:"rcdmA"`
}

// Defaults الافتراضيات — كلها تنكتب فوگها بالإدخال.
func Defaults() Inputs {
	return Inputs{
		Loads: LoadsIn{Items: []Appliance{}, Diversity: 0.8, GridHours: 8, Generator: true, SystemType: "auto", Phases: 1},
		PV: PVIn{PanelW: 550, Voc: 49.6, Vmp: 41.6, Isc: 14, Imp: 13.2, CoefVoc: -0.28, SunHours: 4.5, PR: 0.8,
			TMin: -5, TCellMax: 70, MpptMinV: 120, MpptMaxV: 500, MaxDcV: 500, MaxIscMppt: 27, MpptCount: 2},
		Cables:    CablesIn{Runs: []CableRun{}, PVLength: 20, BattLength: 2, ACLength: 10},
		Inverters: InvertersIn{UnitKW: 6, SurgeFactor: 2, UnitPhases: 1, Margin: 1.25, MaxParallel: 6, MaxPvW: 8000},
		Dist:      DistIn{Levels: 1, SubBoards: 2, FeederLen: 20, Phases: 1, Sources: []string{"solar", "grid", "generator"}, DelaySec: 5, Spare: 0.2},
		Earthing:  EarthingIn{System: "TT", Resistivity: 50, RodLength: 2.4, RodDiamMM: 16, TargetOhm: 1}, // 1 Ω (المالك 12-10: أقل من 5)
		Battery:   BatteryIn{SystemV: 51.2, UnitV: 51.2, UnitAh: 100, DoD: 0.9, Efficiency: 0.95, Autonomy: 1, UnitMaxA: 100, Chemistry: "lifepo4"},
		Board:     BoardIn{ModuleMaxFuse: 25, RCDmA: 30},
	}
}

// fill يحط الافتراضي بمكان كل رقم فاضي (صفر) — حتى «ماكو إدخال» ما يطلّع قسمة على صفر.
func fill(in Inputs) Inputs {
	d := Defaults()
	f := func(p *float64, v float64) {
		if *p == 0 {
			*p = v
		}
	}
	i := func(p *int, v int) {
		if *p == 0 {
			*p = v
		}
	}
	s := func(p *string, v string) {
		if strings.TrimSpace(*p) == "" {
			*p = v
		}
	}
	l := &in.Loads
	f(&l.Diversity, d.Loads.Diversity)
	s(&l.SystemType, d.Loads.SystemType)
	i(&l.Phases, d.Loads.Phases)
	for k := range l.Items {
		f(&l.Items[k].Qty, 1)
		f(&l.Items[k].Surge, 1)
	}
	p := &in.PV
	f(&p.PanelW, d.PV.PanelW)
	f(&p.Voc, d.PV.Voc)
	f(&p.Vmp, d.PV.Vmp)
	f(&p.Isc, d.PV.Isc)
	f(&p.Imp, d.PV.Imp)
	f(&p.CoefVoc, d.PV.CoefVoc)
	f(&p.SunHours, d.PV.SunHours)
	f(&p.PR, d.PV.PR)
	f(&p.TCellMax, d.PV.TCellMax)
	f(&p.MpptMinV, d.PV.MpptMinV)
	f(&p.MpptMaxV, d.PV.MpptMaxV)
	f(&p.MaxDcV, d.PV.MaxDcV)
	f(&p.MaxIscMppt, d.PV.MaxIscMppt)
	i(&p.MpptCount, d.PV.MpptCount)
	c := &in.Cables
	f(&c.PVLength, d.Cables.PVLength)
	f(&c.BattLength, d.Cables.BattLength)
	f(&c.ACLength, d.Cables.ACLength)
	for k := range c.Runs {
		r := &c.Runs[k]
		s(&r.Kind, "dc")
		s(&r.Material, "cu")
		if r.MaxDrop == 0 {
			if r.Kind == "dc" {
				r.MaxDrop = 1.5
			} else {
				r.MaxDrop = 3
			}
		}
	}
	v := &in.Inverters
	f(&v.UnitKW, d.Inverters.UnitKW)
	f(&v.SurgeFactor, d.Inverters.SurgeFactor)
	i(&v.UnitPhases, d.Inverters.UnitPhases)
	f(&v.Margin, d.Inverters.Margin)
	i(&v.MaxParallel, d.Inverters.MaxParallel)
	f(&v.MaxPvW, d.Inverters.MaxPvW)
	a := &in.Dist
	i(&a.Levels, d.Dist.Levels)
	i(&a.SubBoards, d.Dist.SubBoards)
	f(&a.FeederLen, d.Dist.FeederLen)
	i(&a.Phases, in.Loads.Phases)
	if a.Sources == nil {
		a.Sources = d.Dist.Sources
	}
	f(&a.DelaySec, d.Dist.DelaySec)
	f(&a.Spare, d.Dist.Spare)
	e := &in.Earthing
	s(&e.System, d.Earthing.System)
	f(&e.Resistivity, d.Earthing.Resistivity)
	f(&e.RodLength, d.Earthing.RodLength)
	f(&e.RodDiamMM, d.Earthing.RodDiamMM)
	f(&e.Spacing, e.RodLength*2) // المسافة بين القضبان ≥ ضعف الطول حتى ما يتداخلون
	f(&e.TargetOhm, d.Earthing.TargetOhm)
	b := &in.Battery
	f(&b.SystemV, d.Battery.SystemV)
	f(&b.UnitV, d.Battery.UnitV)
	f(&b.UnitAh, d.Battery.UnitAh)
	f(&b.DoD, d.Battery.DoD)
	f(&b.Efficiency, d.Battery.Efficiency)
	f(&b.Autonomy, d.Battery.Autonomy)
	f(&b.UnitMaxA, d.Battery.UnitMaxA)
	s(&b.Chemistry, d.Battery.Chemistry)
	o := &in.Board
	f(&o.ModuleMaxFuse, d.Board.ModuleMaxFuse)
	f(&o.RCDmA, d.Board.RCDmA)
	return in
}

// ═══ النتيجة ═══

// Val رقم واحد بالنتيجة: المحسوب، والمعتمد (يدوي أو محسوب)، ووحدته.
type Val struct {
	Label  string  `json:"label"`
	Unit   string  `json:"unit"`
	Calc   float64 `json:"calc"`
	Final  float64 `json:"final"`
	Manual bool    `json:"manual"`
	Key    string  `json:"key"`
	Fixed  bool    `json:"fixed,omitempty"` // معلومة مو قابلة للتعديل (مثلاً جهد محسوب من غيره)
}

// Check فحص: ok/warn/danger ويا السبب.
type Check struct {
	Level string `json:"level"` // ok · warn · danger
	Text  string `json:"text"`
}

// Item سطر بقائمة المواد (BOM) للقسم.
type Item struct {
	Name string  `json:"name"`
	Spec string  `json:"spec"`
	Qty  float64 `json:"qty"`
	Unit string  `json:"unit"`
}

type Section struct {
	Key    string   `json:"key"`
	Title  string   `json:"title"`
	Vals   []Val    `json:"vals"`
	Checks []Check  `json:"checks"`
	Items  []Item   `json:"items"`
	Notes  []string `json:"notes"`
	Extra  any      `json:"extra,omitempty"`
}

type Result struct {
	Sections []Section `json:"sections"`
	Summary  []Val     `json:"summary"`
	Inputs   Inputs    `json:"inputs"` // بعد الافتراضيات — الواجهة تعرضها
}

// Overrides «section.key» ← الرقم اليدوي.
type Overrides map[string]float64

// SectionKeys ترتيب الأقسام الثمانية (نفس ترتيب المحور اللي كتبه المالك).
var SectionKeys = []struct{ Key, Title, Icon string }{
	{"loads", "حساب الأحمال واختيار المنظومة", "📊"},
	{"pv", "تصميم شبكة الألواح (Strings)", "☀️"},
	{"cables", "الكابلات والأسلاك (DC و AC)", "🧵"},
	{"inverters", "العواكس (Inverters) وربطها", "🔌"},
	{"ats", "بورد الكهرباء (لوحة التوزيع)", "🎛️"},
	{"earthing", "منظومة التأريض", "⏚"},
	{"battery", "بنك البطاريات", "🔋"},
	{"board", "بورد الألواح والحماية", "🛡️"},
}

type calc struct {
	ov  Overrides
	sec *Section
}

func (c *calc) val(key, label, unit string, v float64) float64 {
	full := c.sec.Key + "." + key
	out := Val{Key: full, Label: label, Unit: unit, Calc: round(v, 2), Final: round(v, 2)}
	if m, ok := c.ov[full]; ok {
		out.Final, out.Manual = m, true
	}
	c.sec.Vals = append(c.sec.Vals, out)
	return out.Final
}

func (c *calc) info(key, label, unit string, v float64) float64 {
	c.sec.Vals = append(c.sec.Vals, Val{Key: c.sec.Key + "." + key, Label: label, Unit: unit, Calc: round(v, 2), Final: round(v, 2), Fixed: true})
	return v
}

func (c *calc) check(level, format string, a ...any) {
	c.sec.Checks = append(c.sec.Checks, Check{Level: level, Text: fmt.Sprintf(format, a...)})
}

func (c *calc) item(name, spec string, qty float64, unit string) {
	if qty > 0 {
		c.sec.Items = append(c.sec.Items, Item{Name: name, Spec: spec, Qty: qty, Unit: unit})
	}
}

func round(v float64, n int) float64 {
	p := math.Pow(10, float64(n))
	return math.Round(v*p) / p
}

// next أصغر قيمة قياسية ≥ v (أو آخر وحدة إذا ما كفّت).
func next(std []float64, v float64) (float64, bool) {
	for _, s := range std {
		if s >= v-1e-9 {
			return s, true
		}
	}
	return std[len(std)-1], false
}

var (
	stdBreaker = []float64{6, 10, 16, 20, 25, 32, 40, 50, 63, 80, 100, 125, 160, 200, 250, 315, 400, 500, 630}
	stdFuse    = []float64{10, 12, 15, 16, 20, 25, 30, 32}
	stdArea    = []float64{1.5, 2.5, 4, 6, 10, 16, 25, 35, 50, 70, 95, 120, 150, 185, 240}
	stdInvKW   = []float64{3, 3.6, 5, 6, 8, 10, 12, 15, 20, 25, 30, 40, 50}
	// تحمّل النحاس (A) — IEC 60364-5-52 الجدول B.52.4 طريقة C، موصلين محمّلين، 30°C، عزل PVC (تقريب محافظ).
	cuAmp = map[float64]float64{1.5: 17.5, 2.5: 24, 4: 32, 6: 41, 10: 57, 16: 76, 25: 101, 35: 125, 50: 151, 70: 192, 95: 232, 120: 269, 150: 300, 185: 341, 240: 400}
	// λ لقضبان بخط واحد — BS 7430 الجدول 7.
	lambdaLine = map[int]float64{2: 1.00, 3: 1.66, 4: 2.15, 5: 2.54, 6: 2.87, 7: 3.15, 8: 3.39, 9: 3.61, 10: 3.81, 12: 4.13, 14: 4.40, 16: 4.62, 18: 4.81, 20: 4.98}
)

func ampacity(area float64, material string) float64 {
	a := cuAmp[area]
	if material == "al" {
		a *= 0.78
	}
	return a
}

// ρ (Ω·mm²/m) على حرارة تشغيل ~70°C.
func rho(material string) float64 {
	if material == "al" {
		return 0.036
	}
	return 0.0225
}

// dropFactor: DC وفاز واحد = 2 (رايح وراجع)، ثلاث فاز = √3 (بعامل قدرة 0.9).
func dropFactor(kind string) float64 {
	if kind == "ac3" {
		return math.Sqrt(3) * 0.9
	}
	return 2
}

// CableSize أصغر مقطع قياسي يكفّي هبوط الجهد والتحمّل (التيار × 1.25 للمستمر).
func CableSize(r CableRun) (area, dropPct, amp float64, okDrop, okAmp bool) {
	if r.Voltage <= 0 || r.Current <= 0 || r.Length <= 0 {
		return 0, 0, 0, true, true
	}
	minA := dropFactor(r.Kind) * r.Length * r.Current * rho(r.Material) / (r.MaxDrop / 100 * r.Voltage)
	need := r.Current * 1.25
	for _, a := range stdArea {
		if a >= minA && ampacity(a, r.Material) >= need {
			area = a
			break
		}
	}
	if area == 0 {
		area = stdArea[len(stdArea)-1]
	}
	dropPct = DropPct(r, area)
	amp = ampacity(area, r.Material)
	return area, dropPct, amp, dropPct <= r.MaxDrop+1e-9, amp >= need
}

func DropPct(r CableRun, area float64) float64 {
	if area <= 0 || r.Voltage <= 0 {
		return 0
	}
	return dropFactor(r.Kind) * r.Length * r.Current * rho(r.Material) / area / r.Voltage * 100
}

// Compute التصميم كله بالترتيب: كل قسم ياخذ «المعتمد» من اللي قبله.
func Compute(raw Inputs, ov Overrides) Result {
	in := fill(raw)
	if ov == nil {
		ov = Overrides{}
	}
	res := Result{Inputs: in}
	add := func(key string, fn func(c *calc)) {
		var title string
		for _, k := range SectionKeys {
			if k.Key == key {
				title = k.Title
			}
		}
		s := Section{Key: key, Title: title, Vals: []Val{}, Checks: []Check{}, Items: []Item{}, Notes: []string{}}
		fn(&calc{ov: ov, sec: &s})
		res.Sections = append(res.Sections, s)
	}

	// ═══ ١ الأحمال ═══
	var peakW, surgeW, dayWh, nightWh, totalWh float64
	var sysType string
	add("loads", func(c *calc) {
		var conn, day, night, worstStart float64
		for _, a := range in.Loads.Items {
			w := a.Watts * a.Qty
			conn += w
			day += w * a.DayHours
			night += w * a.NightHours
			if extra := a.Watts * (a.Surge - 1); extra > worstStart { // أكبر جهاز يقلع (وحدة وحدة، مو كلهن سوا)
				worstStart = extra
			}
		}
		c.info("connectedW", "الحمل الموصول (مجموع الأجهزة)", "W", conn)
		peakW = c.val("peakW", "الحمل الأقصى المتزامن", "W", conn*in.Loads.Diversity)
		surgeW = c.val("surgeW", "ذروة الإقلاع (الأقصى + أكبر جهاز يقلع)", "W", peakW+worstStart)
		dayWh = c.val("dayWh", "استهلاك النهار", "Wh", day)
		nightWh = c.val("nightWh", "استهلاك الليل", "Wh", night)
		totalWh = c.val("totalWh", "الاستهلاك اليومي الكلي", "Wh", dayWh+nightWh)
		sysType = in.Loads.SystemType
		if sysType == "auto" {
			switch {
			case in.Loads.GridHours >= 20 && nightWh == 0:
				sysType = "on_grid"
			case in.Loads.GridHours == 0 && !in.Loads.Generator:
				sysType = "off_grid"
			default:
				sysType = "hybrid"
			}
			c.sec.Notes = append(c.sec.Notes, "نوع المنظومة انختار تلقائياً من ساعات الوطنية والمولدة والاستهلاك الليلي: "+SysTypeAr[sysType])
		}
		c.sec.Extra = map[string]any{"systemType": sysType, "systemTypeAr": SysTypeAr[sysType]}
		if len(in.Loads.Items) == 0 {
			c.check("warn", "لا توجد أجهزة في جدول الأحمال — اكتب أجهزة الزبون أو اكتب الأرقام يدوياً")
		}
		if sysType == "on_grid" && nightWh > 0 {
			c.check("warn", "منظومة على الشبكة بلا بطاريات ويوجد استهلاك ليلي %.0f Wh — الليل يبقى على الوطنية", nightWh)
		}
	})

	// ═══ ٤ الإنفرترات — تنحسب قبل الألواح (عدد الـMPPT يعتمد عليها)، وتنعرض بمكانها الرابع ═══
	var invUnits, invKW, invTotalW float64
	mk := func(i int) *calc {
		k := SectionKeys[i]
		return &calc{ov: ov, sec: &Section{Key: k.Key, Title: k.Title, Vals: []Val{}, Checks: []Check{}, Items: []Item{}, Notes: []string{}}}
	}
	pvTarget := totalWh
	if !in.PV.CoverDayLoad && sysType == "on_grid" {
		pvTarget = dayWh
	}
	cI := mk(3)
	inverters(cI, in, peakW, surgeW, pvTarget/(in.PV.SunHours*in.PV.PR), &invUnits, &invKW, &invTotalW)
	// ═══ ٢ الألواح ═══
	var panels, series, strings_, vocCold, vmpHot, arrayW, spm float64
	cP := mk(1)
	pvCompute(cP, in, sysType, totalWh, dayWh, invUnits, invTotalW, &panels, &series, &strings_, &vocCold, &vmpHot, &arrayW, &spm)
	// ═══ ٧ البطاريات — قبل الكابلات (تحتاج تيارها) ═══
	var battA, battV float64
	cB := mk(6)
	battery(cB, in, sysType, nightWh, peakW, invTotalW, &battA, &battV)
	// ═══ ٣ الكابلات ═══
	cC := mk(2)
	cables(cC, in, series, vmpHot, spm, battA, battV, invTotalW, invUnits)
	// ═══ ٥ بورد الكهرباء · ٦ التأريض · ٨ بورد الألواح ═══
	cA := mk(4)
	dist(cA, in, peakW, invTotalW)
	cE := mk(5)
	earthing(cE, in)
	cO := mk(7)
	board(cO, in, series, vocCold, strings_, spm, invUnits, invKW, battA)
	res.Sections = append(res.Sections, *cP.sec, *cC.sec, *cI.sec, *cA.sec, *cE.sec, *cB.sec, *cO.sec)
	res.Summary = []Val{
		{Key: "sum.type", Label: "نوع المنظومة: " + SysTypeAr[sysType], Unit: ""},
		{Key: "sum.inv", Label: "الإنفرترات", Unit: "kW", Final: round(invTotalW/1000, 2)},
		{Key: "sum.pv", Label: "الألواح", Unit: "kWp", Final: round(arrayW/1000, 2)},
		{Key: "sum.panels", Label: "عدد الألواح", Unit: "لوح", Final: panels},
	}
	for _, s := range res.Sections {
		if s.Key == "battery" {
			for _, v := range s.Vals {
				if v.Key == "battery.bankKWh" {
					res.Summary = append(res.Summary, Val{Key: "sum.batt", Label: "البطاريات", Unit: "kWh", Final: v.Final})
				}
			}
		}
	}
	return res
}

func inverters(c *calc, in Inputs, peakW, surgeW, pvW float64, invUnits, invKW, invTotalW *float64) {
	need := peakW * in.Inverters.Margin / 1000
	c.info("requiredKW", "القدرة المطلوبة (الحمل الأقصى × الهامش)", "kW", need)
	*invKW = c.val("unitKW", "قدرة الإنفرتر الواحد", "kW", in.Inverters.UnitKW)
	k := math.Max(*invKW, 0.1)
	units := math.Ceil(need / k)
	if surgeW > 0 && units*k*1000*in.Inverters.SurgeFactor < surgeW {
		units = math.Ceil(surgeW / (k * 1000 * in.Inverters.SurgeFactor))
	}
	if units < 1 {
		units = 1
	}
	if pvW > 0 && in.Inverters.MaxPvW > 0 && units*in.Inverters.MaxPvW < pvW {
		units = math.Ceil(pvW / in.Inverters.MaxPvW)
		c.sec.Notes = append(c.sec.Notes, fmt.Sprintf("العدد انزاد حتى الإنفرترات تستوعب ألواح %.1f kWp (أقصى %.1f kWp لكل جهاز)", pvW/1000, in.Inverters.MaxPvW/1000))
	}
	three := in.Loads.Phases == 3 && in.Inverters.UnitPhases == 1
	if three { // ثلاث فاز من إنفرترات فاز واحد = واحد (أو أكثر) لكل فاز
		units = math.Ceil(units/3) * 3
	}
	*invUnits = c.val("units", "عدد الإنفرترات", "جهاز", units)
	*invTotalW = *invUnits * *invKW * 1000
	c.info("totalKW", "مجموع قدرة الإنفرترات", "kW", *invTotalW/1000)
	if std, _ := next(stdInvKW, need); std > 0 {
		c.sec.Notes = append(c.sec.Notes, fmt.Sprintf("لو جهاز واحد: أقرب قدرة قياسية %.1f kW", std))
	}
	mode := "جهاز مفرد"
	perPhase := *invUnits
	switch {
	case three:
		perPhase = *invUnits / 3
		mode = fmt.Sprintf("ثلاث فاز: %.0f لكل فاز", perPhase)
		if perPhase > 1 {
			mode += " (توازي على نفس الفاز)"
		}
	case *invUnits > 1:
		mode = fmt.Sprintf("%.0f على التوازي (Master/Slave بكابل الربط)", *invUnits)
	}
	c.sec.Extra = map[string]any{"mode": mode}
	c.sec.Notes = append(c.sec.Notes, "طريقة الربط: "+mode)
	if *invUnits**invKW*1000*in.Inverters.SurgeFactor < surgeW {
		c.check("danger", "ذروة الإنفرترات %.0f W أقل من ذروة الإقلاع %.0f W", *invUnits**invKW*1000*in.Inverters.SurgeFactor, surgeW)
	} else {
		c.check("ok", "الذروة تكفّي إقلاع أكبر جهاز")
	}
	if *invTotalW < peakW {
		c.check("danger", "مجموع الإنفرترات %.1f kW أقل من الحمل الأقصى %.1f kW", *invTotalW/1000, peakW/1000)
	}
	if perPhase > float64(in.Inverters.MaxParallel) {
		c.check("danger", "%.0f بالتوازي أكثر من الحد المسموح للموديل (%d)", perPhase, in.Inverters.MaxParallel)
	}
	if in.Loads.Phases == 1 && in.Inverters.UnitPhases == 3 {
		c.check("warn", "البيت فاز واحد والإنفرتر ثلاث فاز — تأكد من التوزيع")
	}
	phases := "فاز واحد"
	if in.Inverters.UnitPhases == 3 {
		phases = "ثلاث فاز"
	}
	c.item("إنفرتر هايبرد", fmt.Sprintf("%.1f kW · %s", *invKW, phases), *invUnits, "جهاز")
	if *invUnits > 1 {
		c.item("كابل ربط التوازي (Parallel/CAN)", "حسب الموديل", *invUnits-1, "قطعة")
	}
}

var SysTypeAr = map[string]string{"on_grid": "على الشبكة (بلا بطاريات)", "off_grid": "منفصلة (بطاريات فقط)", "hybrid": "هايبرد (ألواح + بطاريات + وطنية/مولدة)"}

func pvCompute(c *calc, in Inputs, sysType string, totalWh, dayWh, invUnits, invTotalW float64, panels, series, strings_, vocCold, vmpHot, arrayW, spm *float64) {
	p := in.PV
	target := totalWh
	if !p.CoverDayLoad && sysType == "on_grid" {
		target = dayWh
	}
	kwp := target / (p.SunHours * p.PR) / 1000
	c.info("requiredKWp", "قدرة الألواح المطلوبة (الاستهلاك ÷ ساعات الشمس ÷ نسبة الأداء)", "kWp", kwp)
	panelW := c.val("panelW", "قدرة اللوح", "W", p.PanelW)
	n := math.Ceil(kwp * 1000 / panelW)
	*vocCold = p.Voc * (1 + p.CoefVoc/100*(p.TMin-25))
	*vmpHot = p.Vmp * (1 + p.CoefVoc/100*(p.TCellMax-25))
	c.info("vocCold", "Voc اللوح بأبرد صبح", "V", *vocCold)
	c.info("vmpHot", "Vmp اللوح بأحر ظهر", "V", *vmpHot)
	maxS := math.Floor(math.Min(p.MaxDcV, p.MpptMaxV) / *vocCold)
	minS := math.Ceil(p.MpptMinV / *vmpHot)
	c.info("maxSeries", "أقصى ألواح بالسلسلة (حد الجهد بالبرد)", "لوح", maxS)
	c.info("minSeries", "أقل ألواح بالسلسلة (حتى يشتغل الـMPPT بالحر)", "لوح", minS)
	maxPar := math.Max(1, math.Floor(p.MaxIscMppt/(p.Isc*1.25)))
	mppts := float64(p.MpptCount) * math.Max(invUnits, 1)
	// نختار طول السلسلة ضمن [الأقل، الأقصى] اللي يطلّع أقل ألواح زايدة، وسلاسله تنشال على الـMPPTs.
	// التعادل = السلسلة الأطول (جهد أعلى، تيار أقل، كابلات أقل).
	s, best := math.Max(minS, 1), math.Inf(1)
	for k := math.Max(minS, 1); k <= maxS; k++ {
		st := math.Ceil(n / k)
		if st > mppts*maxPar {
			continue
		}
		if tot := k * st; tot < best || (tot == best && k > s) {
			s, best = k, tot
		}
	}
	if math.IsInf(best, 1) { // ماكو ترتيب يركب — نوقف على الحد وننبّه تحت
		s = math.Max(math.Min(math.Ceil(n/(mppts*maxPar)), maxS), 1)
		c.check("danger", "%.0f لوح ما تركب على %.0f MPPT بحدود الجهد والتيار — زيد إنفرتر أو بدّل الموديل", n, mppts)
	}
	*series = c.val("series", "ألواح كل سلسلة (توالي)", "لوح", s)
	st := math.Ceil(n / math.Max(*series, 1))
	*strings_ = c.val("strings", "عدد السلاسل (توازي)", "سلسلة", st)
	*panels = c.val("panels", "مجموع الألواح", "لوح", *series**strings_)
	*arrayW = *panels * panelW
	c.info("arrayKWp", "قدرة المصفوفة", "kWp", *arrayW/1000)
	*spm = math.Ceil(*strings_ / math.Max(mppts, 1))
	c.info("stringsPerMppt", "سلاسل على كل MPPT", "سلسلة", *spm)
	c.info("stringVoc", "جهد السلسلة المفتوح بالبرد", "V", *series**vocCold)
	c.info("stringVmp", "جهد السلسلة التشغيلي بالحر", "V", *series**vmpHot)
	c.info("energyDay", "الإنتاج اليومي المتوقع", "kWh", *arrayW*p.SunHours*p.PR/1000)
	switch {
	case *series**vocCold > p.MaxDcV:
		c.check("danger", "جهد السلسلة في البرد %.0f V فوق أقصى جهد للإنفرتر %.0f V — خطر على الإنفرتر (IEC 62548)", *series**vocCold, p.MaxDcV)
	case *series**vocCold > p.MpptMaxV:
		c.check("warn", "جهد السلسلة في البرد %.0f V فوق مدى الـMPPT %.0f V", *series**vocCold, p.MpptMaxV)
	default:
		c.check("ok", "جهد السلسلة بالبرد ضمن حدود الإنفرتر")
	}
	if *series**vmpHot < p.MpptMinV {
		c.check("warn", "جهد السلسلة بالحر %.0f V أقل من بداية الـMPPT %.0f V — الإنتاج يوقف بالظهر", *series**vmpHot, p.MpptMinV)
	}
	if *spm*p.Isc*1.25 > p.MaxIscMppt {
		c.check("danger", "تيار %.0f سلسلة على MPPT واحد %.1f A فوق الحد %.1f A", *spm, *spm*p.Isc*1.25, p.MaxIscMppt)
	}
	if *panels < n {
		c.check("warn", "الألواح المعتمدة %.0f أقل من المطلوب %.0f — الإنتاج ما يغطي الاستهلاك كله", *panels, n)
	}
	if invTotalW > 0 {
		ratio := *arrayW / invTotalW
		c.info("dcAcRatio", "نسبة الألواح للإنفرتر (DC/AC)", "×", ratio)
		if ratio > 1.35 {
			c.check("warn", "الألواح %.0f%% من قدرة الإنفرتر — قص إنتاج بالظهر (المعتاد 100–130%%)", ratio*100)
		}
		if *arrayW > invUnits*in.Inverters.MaxPvW {
			c.check("danger", "الألواح %.1f kWp فوق أقصى ما يقبله الإنفرتر %.1f kWp", *arrayW/1000, invUnits*in.Inverters.MaxPvW/1000)
		}
	}
	c.item("لوح شمسي", fmt.Sprintf("%.0f W · Voc %.1f V · Isc %.1f A", panelW, p.Voc, p.Isc), *panels, "لوح")
	c.item("كونكتر MC4 (زوج)", "1000/1500V DC", *strings_*2, "زوج")
	c.item("هيكل حديد للألواح", "حسب السطح والزاوية", *panels, "لوح")
}

func battery(c *calc, in Inputs, sysType string, nightWh, peakW, invTotalW float64, battA, battV *float64) {
	b := in.Battery
	*battV = c.val("systemV", "جهد المنظومة", "V", b.SystemV)
	if sysType == "on_grid" {
		c.sec.Notes = append(c.sec.Notes, "منظومة على الشبكة — لا توجد بطاريات")
		return
	}
	energy := (nightWh + peakW*0.5*b.ExtraNightH) * b.Autonomy
	needWh := energy / (b.DoD * b.Efficiency)
	c.info("energyWh", "الطاقة التي يجب أن تخرج من البطارية", "Wh", energy)
	c.info("requiredWh", "السعة الاسمية المطلوبة (÷ عمق التفريغ ÷ الكفاءة)", "Wh", needWh)
	needAh := needWh / *battV
	c.info("requiredAh", "السعة المطلوبة على جهد المنظومة", "Ah", needAh)
	ser := *battV / b.UnitV
	if math.Abs(ser-math.Round(ser)) > 0.01 {
		c.check("danger", "جهد البطارية %.1f V لا يقسم جهد المنظومة %.1f V — لا يوجد ربط توالٍ صحيح", b.UnitV, *battV)
	}
	s := c.val("series", "بطاريات بالتوالي (لكل سلسلة)", "بطارية", math.Max(1, math.Round(ser)))
	p := c.val("parallel", "سلاسل بالتوازي", "سلسلة", math.Max(1, math.Ceil(needAh/b.UnitAh)))
	total := c.info("units", "مجموع البطاريات", "بطارية", s*p)
	kwh := c.val("bankKWh", "سعة البنك", "kWh", total*b.UnitV*b.UnitAh/1000)
	c.info("usableKWh", "السعة القابلة للاستعمال", "kWh", kwh*b.DoD)
	*battA = invTotalW / (*battV * 0.92)
	c.info("maxCurrent", "أقصى تيار تفريغ (الإنفرترات بكامل قدرتها)", "A", *battA)
	c.info("perString", "تيار كل سلسلة", "A", *battA/p)
	if *battA/p > b.UnitMaxA {
		c.check("danger", "تيار السلسلة %.0f A فوق أقصى تفريغ للبطارية %.0f A — زد السلاسل أو استخدم بطارية أكبر", *battA/p, b.UnitMaxA)
	} else {
		c.check("ok", "تيار التفريغ ضمن حد البطارية")
	}
	if p >= 3 {
		c.check("warn", "%.0f سلاسل بالتوازي — لازم بسبار (Busbar) وكابلات بنفس الطول لكل سلسلة حتى يتوزع التيار بالتساوي", p)
	}
	if b.Chemistry == "lead" && b.DoD > 0.6 {
		c.check("warn", "بطارية رصاص بعمق تفريغ %.0f%% — عمرها يقصر (المعتاد ≤ 50%%)", b.DoD*100)
	}
	brk, _ := next(stdBreaker, *battA*1.25)
	c.sec.Extra = map[string]any{"breaker": brk}
	chem := map[string]string{"lifepo4": "ليثيوم LiFePO4", "lead": "رصاص (جل/AGM)"}[b.Chemistry]
	c.item("بطارية", fmt.Sprintf("%s %.1f V · %.0f Ah", chem, b.UnitV, b.UnitAh), total, "بطارية")
	c.item("قاطع/فيوز DC للبطارية", fmt.Sprintf("%.0f A · DC", brk), math.Max(1, p), "قطعة")
	if p >= 3 {
		c.item("بسبار نحاس موجب/سالب", fmt.Sprintf("≥ %.0f A", *battA*1.25), 2, "قطعة")
	}
}

func cables(c *calc, in Inputs, series, vmpHot, spm, battA, battV, invTotalW, invUnits float64) {
	runs := in.Cables.Runs
	if len(runs) == 0 {
		p := in.PV
		if series > 0 {
			runs = append(runs, CableRun{Name: "الألواح ← الإنفرتر (لكل سلسلة)", Kind: "dc", Current: p.Isc * 1.25, Length: in.Cables.PVLength, Voltage: series * vmpHot, MaxDrop: 1.5, Material: "cu", Auto: true})
		}
		if battA > 0 {
			perInv := battA / math.Max(invUnits, 1)
			runs = append(runs, CableRun{Name: "البطارية ← الإنفرتر (لكل إنفرتر)", Kind: "dc", Current: perInv, Length: in.Cables.BattLength, Voltage: battV, MaxDrop: 1, Material: "cu", Auto: true})
		}
		if invTotalW > 0 {
			if in.Loads.Phases == 3 {
				runs = append(runs, CableRun{Name: "خرج الإنفرتر ← البورد (ثلاث فاز)", Kind: "ac3", Current: invTotalW / (math.Sqrt(3) * 400 * 0.9), Length: in.Cables.ACLength, Voltage: 400, MaxDrop: 3, Material: "cu", Auto: true})
			} else {
				runs = append(runs, CableRun{Name: "خرج الإنفرتر ← البورد", Kind: "ac1", Current: invTotalW / 230, Length: in.Cables.ACLength, Voltage: 230, MaxDrop: 3, Material: "cu", Auto: true})
			}
		}
		c.sec.Notes = append(c.sec.Notes, "وُلّدت الكابلات من الأقسام الأخرى — يمكنك كتابة كابلاتك يدوياً")
	}
	out := []cableRow{}
	for i, r := range runs {
		area, _, _, _, _ := CableSize(r)
		area = c.val(fmt.Sprintf("area%d", i), r.Name+" — المقطع", "mm²", area)
		drop := DropPct(r, area)
		amp := ampacity(area, r.Material)
		ok1, ok2 := drop <= r.MaxDrop+1e-9, amp >= r.Current*1.25 || amp == 0
		if amp == 0 {
			c.check("warn", "%s: المقطع %.1f mm² غير قياسي — تحقق من تحمّله يدوياً", r.Name, area)
		}
		if !ok1 {
			c.check("danger", "%s: هبوط الجهد %.2f%% فوق المسموح %.1f%%", r.Name, drop, r.MaxDrop)
		}
		if !ok2 {
			c.check("danger", "%s: المقطع %.1f mm² يتحمّل %.0f A أقل من %.0f A (التيار × 1.25)", r.Name, area, amp, r.Current*1.25)
		}
		out = append(out, cableRow{r, area, round(drop, 2), amp, ok1, ok2})
		spec := map[string]string{"dc": "كابل DC (PV1-F/H1Z2Z2-K للألواح)", "ac1": "كابل AC فاز واحد", "ac3": "كابل AC ثلاث فاز"}[r.Kind]
		mult := 2.0
		if r.Kind == "ac3" {
			mult = 4
		}
		qty := r.Length * mult
		if r.Kind == "dc" && strings.Contains(r.Name, "سلسلة") {
			qty *= math.Max(1, spm*math.Max(invUnits, 1)*float64(in.PV.MpptCount)/math.Max(float64(in.PV.MpptCount), 1))
		}
		c.item(spec, fmt.Sprintf("%.1f mm² %s", area, map[string]string{"cu": "نحاس", "al": "ألمنيوم"}[r.Material]), math.Ceil(qty), "متر")
	}
	if len(out) > 0 && len(c.sec.Checks) == 0 {
		c.check("ok", "كل الكابلات ضمن هبوط الجهد والتحمّل")
	}
	c.sec.Extra = map[string]any{"runs": out}
	c.sec.Notes = append(c.sec.Notes, "هبوط الجهد: DC وفاز واحد = 2×L×I×ρ ÷ A، ثلاث فاز = √3×L×I×ρ×cosφ ÷ A (ρ نحاس 0.0225 على 70°C) — IEC 60364-5-52")
}

// cableRow سطر كابل بالنتيجة: المدخل ويا المقطع المعتمد وهبوطه وتحمّله.
type cableRow struct {
	CableRun
	Area   float64 `json:"area"`
	Drop   float64 `json:"drop"`
	Amp    float64 `json:"amp"`
	OkDrop bool    `json:"okDrop"`
	OkAmp  bool    `json:"okAmp"`
}

var SourceAr = map[string]string{"solar": "المنظومة (الإنفرتر)", "grid": "الوطنية", "generator": "المولدة"}

// Circuit دائرة وحدة ببورد الكهرباء — تنولّد من جدول الأحمال.
type Circuit struct {
	Name  string  `json:"name"`
	Kind  string  `json:"kind"` // light · power · heavy
	Watts float64 `json:"watts"`
	Amps  float64 `json:"amps"`
	MCB   float64 `json:"mcb"`
	Area  float64 `json:"area"`  // mm² نحاس
	Phase string  `json:"phase"` // L1 · L2 · L3
	Board int     `json:"board"` // 0 = الرئيسي · 1.. = الفرعي
	RCD   bool    `json:"rcd"`   // تحت قاطع تسرب 30mA
}

// BoardRow بورد (رئيسي أو فرعي) ويا تغذيته وفراغاته.
type BoardRow struct {
	Name     string  `json:"name"`
	Circuits int     `json:"circuits"`
	Amps     float64 `json:"amps"`   // أعلى فاز
	Feeder   float64 `json:"feeder"` // قاطع التغذية (للفرعي)
	Area     float64 `json:"area"`   // مقطع كابل التغذية
	DropPct  float64 `json:"dropPct"`
	Modules  float64 `json:"modules"`
	Ways     float64 `json:"ways"`
	RCCBs    float64 `json:"rccbs"`
}

var (
	stdWays   = []float64{8, 12, 18, 24, 36, 48, 72, 96}
	stdBusbar = []float64{63, 100, 125, 160, 200, 250, 400, 630}
	stdRCCB   = []float64{25, 40, 63, 80, 100}
)

// mcbArea مقطع نحاس الدائرة حسب القاطع (IEC 60364-5-52 طريقة C، طول بيت عادي).
func mcbArea(mcb float64) float64 {
	switch {
	case mcb <= 10:
		return 1.5
	case mcb <= 16:
		return 2.5
	case mcb <= 25:
		return 4
	case mcb <= 32:
		return 6
	case mcb <= 40:
		return 10
	case mcb <= 63:
		return 16
	case mcb <= 80:
		return 25
	default:
		return 35
	}
}

// Circuits يولّد دوائر البورد من الأحمال: الثقيل (≥1000W) دائرة لكل جهاز، والإنارة 10A، والباقي مجاميع 16A.
func Circuits(items []Appliance) []Circuit {
	out := []Circuit{}
	for _, a := range items {
		if a.Watts <= 0 || a.Qty <= 0 {
			continue
		}
		name := strings.TrimSpace(a.Name)
		if name == "" {
			name = "دائرة"
		}
		if a.Watts >= 1000 {
			i := a.Watts / 230 / 0.9
			m, _ := next(stdBreaker, math.Max(i*1.25, 16))
			for k := 0; k < int(math.Ceil(a.Qty)); k++ {
				n := name
				if a.Qty > 1 {
					n = fmt.Sprintf("%s (%d)", name, k+1)
				}
				out = append(out, Circuit{Name: n, Kind: "heavy", Watts: a.Watts, Amps: round(i, 2), MCB: m, Area: mcbArea(m), RCD: true})
			}
			continue
		}
		kind, limit, min := "power", 16.0, 16.0
		if a.Surge <= 1 && a.Watts <= 100 {
			kind, limit, min = "light", 10.0, 10.0
		}
		total := a.Watts * a.Qty / 230 / 0.9
		n := math.Max(1, math.Ceil(total*1.25/limit))
		for k := 0; k < int(n); k++ {
			i := total / n
			m, _ := next(stdBreaker, math.Max(i*1.25, min))
			nm := name
			if n > 1 {
				nm = fmt.Sprintf("%s (%d)", name, k+1)
			}
			out = append(out, Circuit{Name: nm, Kind: kind, Watts: round(a.Watts*a.Qty/n, 0), Amps: round(i, 2), MCB: m, Area: mcbArea(m), RCD: kind != "light"})
		}
	}
	return out
}

func dist(c *calc, in Inputs, peakW, invTotalW float64) {
	a := in.Dist
	three := a.Phases == 3
	cs := Circuits(in.Loads.Items)
	// الأكبر أول — حتى التوزيع على الفازات والبوردات يطلع متوازن
	sort.SliceStable(cs, func(i, j int) bool { return cs[i].Amps > cs[j].Amps })

	nb := 1
	if a.Levels == 2 {
		nb = int(c.val("subBoards", "عدد البوردات الفرعية", "بورد", float64(max(a.SubBoards, 1))))
		if nb < 1 {
			nb = 1
		}
	}
	// كل دائرة على البورد والفاز الأخف حمل
	load := make([][3]float64, nb+1)
	var phTot [3]float64
	for k := range cs {
		b := 0
		if a.Levels == 2 {
			b = 1
			for j := 2; j <= nb; j++ {
				if load[j][0]+load[j][1]+load[j][2] < load[b][0]+load[b][1]+load[b][2] {
					b = j
				}
			}
		}
		ph := 0
		if three { // الفاز الأخف بالبيت كله، مو بالبورد بس
			for p := 1; p < 3; p++ {
				if phTot[p] < phTot[ph] {
					ph = p
				}
			}
		}
		load[b][ph] += cs[k].Amps
		phTot[ph] += cs[k].Amps
		cs[k].Board, cs[k].Phase = b, []string{"L1", "L2", "L3"}[ph]
	}

	// ── الرئيسي ──
	maxD := math.Max(peakW, 0)
	var iMain float64
	if three {
		iMain = maxD / (math.Sqrt(3) * 400 * 0.9)
	} else {
		iMain = maxD / 230 / 0.9
	}
	c.info("demandA", "تيار الطلب الأقصى (الحمل الأقصى المتزامن)", "A", iMain)
	mb, ok := next(stdBreaker, math.Max(iMain*1.25, 32))
	mainB := c.val("mainBreaker", "القاطع الرئيسي", "A", mb)
	if !ok {
		c.check("warn", "التيار فوق أكبر قاطع قياسي — بورد صناعي (MCCB)")
	}
	bus, _ := next(stdBusbar, mainB)
	c.val("busbar", "بسبار البورد", "A", bus)
	poles, pn := "2P", 2.0
	if three {
		poles, pn = "4P", 4
	}

	// ── البوردات ──
	boards := []BoardRow{}
	rccbAll := 0.0
	modsFor := func(list []Circuit) (mods, rccbs float64) {
		rc := 0
		for _, x := range list {
			mods++
			if x.RCD {
				rc++
			}
		}
		rccbs = math.Ceil(float64(rc) / 5) // 5 دوائر تحت كل RCCB — عطل واحد ما يطفّي البيت كله
		mods += rccbs * pn
		return
	}
	group := func(b int) []Circuit {
		g := []Circuit{}
		for _, x := range cs {
			if x.Board == b {
				g = append(g, x)
			}
		}
		return g
	}
	mainMods := pn*2 + 1 + map[bool]float64{true: 3, false: 1}[three] // رئيسي + SPD + لمبات بيان
	if a.Levels == 2 {
		vf := 230.0
		kind := "ac1"
		if three {
			vf, kind = 400, "ac3"
		}
		for b := 1; b <= nb; b++ {
			g := group(b)
			mods, rc := modsFor(g)
			rccbAll += rc
			hi := math.Max(load[b][0], math.Max(load[b][1], load[b][2]))
			fi := hi * in.Loads.Diversity
			fb, _ := next(stdBreaker, math.Max(fi*1.25, 16))
			area, drop, _, okD, _ := CableSize(CableRun{Kind: kind, Current: fi, Length: a.FeederLen, Voltage: vf, MaxDrop: 2, Material: "cu"})
			if area < mcbArea(fb) {
				area = mcbArea(fb)
				drop = DropPct(CableRun{Kind: kind, Current: fi, Length: a.FeederLen, Voltage: vf, MaxDrop: 2, Material: "cu"}, area)
			}
			if !okD {
				c.check("warn", "هبوط جهد تغذية الفرعي %d فوق 2%% — قرّب البورد أو كبّر الكابل", b)
			}
			mods += pn + 1
			ways, _ := next(stdWays, mods*(1+a.Spare))
			boards = append(boards, BoardRow{Name: fmt.Sprintf("فرعي %d", b), Circuits: len(g), Amps: round(hi, 2), Feeder: fb, Area: area, DropPct: round(drop, 2), Modules: mods, Ways: ways, RCCBs: rc})
			mainMods += pn
			c.item("بورد فرعي", fmt.Sprintf("%.0f فراغ · %s", ways, map[bool]string{true: "ثلاث فاز", false: "فاز واحد"}[three]), 1, "قطعة")
			c.item("قاطع تغذية فرعي", fmt.Sprintf("%.0f A %s", fb, poles), 1, "قطعة")
			c.item("كابل تغذية فرعي", fmt.Sprintf("نحاس %s×%.0f mm²", map[bool]string{true: "4", false: "2"}[three], area), math.Ceil(a.FeederLen*1.1), "متر")
		}
	} else {
		g := group(0)
		mods, rc := modsFor(g)
		rccbAll += rc
		mainMods += mods
	}
	waysMain, _ := next(stdWays, mainMods*(1+a.Spare))
	waysMain = c.val("ways", "فراغات البورد الرئيسي (مع الاحتياط)", "فراغ", waysMain)
	hiMain := math.Max(load[0][0], math.Max(load[0][1], load[0][2]))
	boards = append([]BoardRow{{Name: "الرئيسي", Circuits: len(group(0)), Amps: round(math.Max(hiMain, iMain), 2), Feeder: mainB, Modules: mainMods, Ways: waysMain, RCCBs: map[bool]float64{true: 0, false: rccbAll}[a.Levels == 2]}}, boards...)
	rccbN := c.val("rccbs", "قواطع تسرب RCCB 30mA (5 دوائر لكل وحدة)", "قطعة", rccbAll)

	// ── توازن الفازات ──
	if three {
		var ph [3]float64
		for _, l := range load {
			for p := 0; p < 3; p++ {
				ph[p] += l[p]
			}
		}
		avg := (ph[0] + ph[1] + ph[2]) / 3
		hi := math.Max(ph[0], math.Max(ph[1], ph[2]))
		lo := math.Min(ph[0], math.Min(ph[1], ph[2]))
		imb := 0.0
		if avg > 0 {
			imb = (hi - lo) / avg * 100
		}
		c.info("imbalance", "عدم توازن الفازات", "%", imb)
		c.sec.Notes = append(c.sec.Notes, fmt.Sprintf("L1 %.1f A · L2 %.1f A · L3 %.1f A", ph[0], ph[1], ph[2]))
		if imb > 20 {
			c.check("warn", "عدم توازن الفازات %.0f%% فوق 20%% — وزّع الأجهزة الثقيلة على فازات مختلفة", imb)
		} else if avg > 0 {
			c.check("ok", "الفازات متوازنة (%.0f%%)", imb)
		}
	}

	// ── التحويل التلقائي بمدخل البورد ──
	src := a.Sources
	if len(src) > 3 {
		src = src[:3]
	}
	names := make([]string, len(src))
	for k, x := range src {
		names[k] = SourceAr[x]
	}
	stages := []string{}
	if len(src) >= 2 {
		atsA := c.val("atsRating", "تيار الـATS بمدخل البورد", "A", mainB)
		if len(src) == 3 {
			stages = append(stages, fmt.Sprintf("ATS ١: %s ↔ %s (%.0f A %s)", names[1], names[2], atsA, poles))
			stages = append(stages, fmt.Sprintf("ATS ٢: %s ↔ خرج الأول (%.0f A %s)", names[0], atsA, poles))
		} else {
			stages = append(stages, fmt.Sprintf("ATS: %s ↔ %s (%.0f A %s)", names[0], names[1], atsA, poles))
		}
		c.item("ATS / كونتاكتر تحويل", fmt.Sprintf("%.0f A · %s", atsA, poles), float64(len(src)-1), "قطعة")
		c.item("ريلي مراقبة جهد", map[bool]string{true: "ثلاث فاز", false: "فاز واحد"}[three], float64(len(src)-1), "قطعة")
		c.item("تايمر تأخير", fmt.Sprintf("%.0f ثانية", a.DelaySec), float64(len(src)-1), "قطعة")
		c.sec.Notes = append(c.sec.Notes, "أولوية المصادر: "+strings.Join(names, " ← "))
		c.check("ok", "قفل ميكانيكي وكهربائي (Interlock) إجباري — مصدرين ما يلتقون أبداً")
	}
	_ = invTotalW

	if len(cs) == 0 {
		c.check("warn", "لا توجد دوائر — اكتب الأجهزة في جدول الأحمال (الفقرة ١) حتى تتولّد دوائر البورد")
	}
	c.sec.Extra = map[string]any{"circuits": cs, "boards": boards, "stages": stages, "levels": a.Levels}
	if a.Levels == 2 {
		c.sec.Notes = append(c.sec.Notes, fmt.Sprintf("مرحلتين: بورد رئيسي يغذي %d بورد فرعي، والدوائر بالفرعيات", nb))
	} else {
		c.sec.Notes = append(c.sec.Notes, "مرحلة وحدة: كل الدوائر بالبورد الرئيسي")
	}

	// ── المواد ──
	c.item("بورد رئيسي", fmt.Sprintf("%.0f فراغ · بسبار %.0f A", waysMain, bus), 1, "قطعة")
	c.item("قاطع رئيسي", fmt.Sprintf("%.0f A %s", mainB, poles), 1, "قطعة")
	c.item("قاطع تسرب RCCB", fmt.Sprintf("30 mA · %s", poles), rccbN, "قطعة")
	c.item("مانعة صواعق AC Type 2", map[bool]string{true: "4P 275V", false: "2P 275V"}[three], 1, "قطعة")
	c.item("لمبات بيان", map[bool]string{true: "L1/L2/L3", false: "230V"}[three], map[bool]float64{true: 3, false: 1}[three], "قطعة")
	byMCB := map[float64]float64{}
	for _, x := range cs {
		byMCB[x.MCB]++
	}
	keys := []float64{}
	for k := range byMCB {
		keys = append(keys, k)
	}
	sort.Float64s(keys)
	for _, k := range keys {
		c.item("قاطع دائرة MCB 1P", fmt.Sprintf("%.0f A · منحنى C · سلك %.1f mm²", k, mcbArea(k)), byMCB[k], "قطعة")
	}
}

// rodsFor مقاومة n قضيب بخط (BS 7430): R1 × (1 + λα) ÷ n.
func rodsFor(r1, rho, spacing float64, n int) float64 {
	if n <= 1 {
		return r1
	}
	lam, ok := lambdaLine[n]
	if !ok {
		lam = lambdaLine[20]
	}
	return r1 * (1 + lam*rho/(2*math.Pi*r1*spacing)) / float64(n)
}

func rodR1(rho, L, d float64) float64 { return rho / (2 * math.Pi * L) * (math.Log(8*L/d) - 1) }

func earthing(c *calc, in Inputs) {
	e := in.Earthing
	d := e.RodDiamMM / 1000
	keys := []int{1}
	for k := range lambdaLine {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	// يدوّر أقل أمتار قضبان توصل الهدف: طول القضيب (أو قضبان موصولة ×2 ×3 ×4 بالعمق) × العدد.
	type opt struct {
		sec, n int
		r      float64
	}
	best := opt{sec: 4, n: 20}
	found := false
	for sec := 1; sec <= 4; sec++ {
		L := e.RodLength * float64(sec)
		sp := math.Max(e.Spacing, L)
		r1 := rodR1(e.Resistivity, L, d)
		for _, n := range keys {
			r := rodsFor(r1, e.Resistivity, sp, n)
			if r <= e.TargetOhm {
				if !found || float64(n*sec) < float64(best.n*best.sec) || (n*sec == best.n*best.sec && n < best.n) {
					best, found = opt{sec, n, r}, true
				}
				break
			}
		}
	}
	if !found {
		L := e.RodLength * 4
		best.r = rodsFor(rodR1(e.Resistivity, L, d), e.Resistivity, math.Max(e.Spacing, L), 20)
	}
	c.info("r1", "مقاومة قضيب واحد (ρ÷2πL × (ln(8L/d) − 1))", "Ω", rodR1(e.Resistivity, e.RodLength, d))
	secs := c.val("sections", "قضبان موصولة بالعمق (لكل نقطة)", "قطعة", float64(best.sec))
	if secs < 1 {
		secs = 1
	}
	depth := e.RodLength * secs
	c.info("depth", "عمق كل نقطة", "m", depth)
	rods := c.val("rods", "عدد النقاط (بخط، BS 7430)", "نقطة", float64(best.n))
	sp := math.Max(e.Spacing, depth)
	c.info("spacing", "المسافة بين النقاط (≥ العمق)", "m", sp)
	rn := rodsFor(rodR1(e.Resistivity, depth, d), e.Resistivity, sp, int(math.Max(rods, 1)))
	c.info("resistance", "المقاومة المتوقعة للمجموعة", "Ω", rn)
	if rn > e.TargetOhm {
		c.check("danger", "المقاومة المتوقعة %.2f Ω فوق الهدف %.1f Ω — زد النقاط أو العمق، أو حسّن التربة (بنتونايت/مادة تحسين)", rn, e.TargetOhm)
	} else {
		c.check("ok", "المقاومة المتوقعة %.2f Ω ≤ الهدف %.1f Ω", rn, e.TargetOhm)
	}
	c.check("warn", "الرقم تقدير — لازم قياس بجهاز (Earth tester) بعد التنفيذ ويتسجل بالتسليم")
	c.sec.Notes = append(c.sec.Notes, fmt.Sprintf("الهدف %.1f Ω — 1 Ω للمنظومات الشمسية ومانعة الصواعق (يتغير من المدخلات)", e.TargetOhm))
	if e.System == "TT" {
		c.sec.Notes = append(c.sec.Notes, "نظام TT (الشائع بالعراق): الحماية من الصدمة بالـRCD 30mA، والتأريض محلي")
	}
	c.item("قضيب تأريض نحاسي", fmt.Sprintf("%.1f m · Ø%.0f mm", e.RodLength, e.RodDiamMM), rods*secs, "قضيب")
	if secs > 1 {
		c.item("وصلة قضبان (Coupler)", "نحاس", rods*(secs-1), "قطعة")
	}
	c.item("حفرة فحص (Inspection pit)", "مع غطاء", rods, "قطعة")
	c.item("موصل تأريض رئيسي", "نحاس 16 mm² (أخضر/أصفر)", math.Ceil(sp*math.Max(rods-1, 0)+15), "متر")
	c.item("موصل ربط هياكل الألواح", "نحاس 6 mm² (IEC 60364-7-712)", 20, "متر")
	c.item("بار تأريض رئيسي (MET)", "نحاس", 1, "قطعة")
}

func board(c *calc, in Inputs, series, vocCold, strings_, spm, invUnits, invKW, battA float64) {
	p := in.PV
	iscMax := p.Isc * 1.25
	// فيوز السلسلة لازم إذا (Np−1)×Isc_max > أقصى فيوز اللوح (IEC 62548-1)
	needFuse := (spm-1)*iscMax > in.Board.ModuleMaxFuse
	if needFuse {
		f, _ := next(stdFuse, 1.5*p.Isc)
		fuse := c.val("stringFuse", "فيوز كل سلسلة (gPV)", "A", f)
		if fuse > 2.4*p.Isc || fuse > in.Board.ModuleMaxFuse {
			c.check("danger", "الفيوز %.0f A لازم بين 1.5×Isc و2.4×Isc وما يعبر أقصى فيوز اللوح %.0f A", fuse, in.Board.ModuleMaxFuse)
		}
		c.item("فيوز gPV مع حامل", fmt.Sprintf("%.0f A · %.0f V DC", fuse, math.Ceil(series*vocCold/100)*100), strings_*2, "قطعة")
	} else {
		c.sec.Notes = append(c.sec.Notes, fmt.Sprintf("فيوز السلسلة غير لازم: %.0f سلسلة على كل MPPT (IEC 62548-1)", spm))
	}
	isoV := series * vocCold
	isoA := iscMax * spm
	iV, _ := next([]float64{500, 600, 800, 1000, 1200, 1500}, isoV*1.0)
	iA, _ := next([]float64{16, 20, 25, 32, 40, 50, 63}, isoA)
	c.val("isolatorV", "عازل DC — الجهد", "V", iV)
	c.val("isolatorA", "عازل DC — التيار", "A", iA)
	mppts := math.Max(invUnits, 1) * float64(p.MpptCount)
	c.item("عازل DC (Isolator)", fmt.Sprintf("%.0f V · %.0f A · قطبين", iV, iA), mppts, "قطعة")
	spdV, _ := next([]float64{600, 1000, 1200, 1500}, isoV*1.1)
	c.val("spdDcV", "مانعة صواعق DC (Ucpv)", "V", spdV)
	c.item("مانعة صواعق DC Type 2", fmt.Sprintf("Ucpv %.0f V", spdV), mppts, "قطعة")
	acA := invKW * 1000 / 230
	if in.Inverters.UnitPhases == 3 {
		acA = invKW * 1000 / (math.Sqrt(3) * 400)
	}
	acB, _ := next(stdBreaker, acA*1.25)
	acB = c.val("acBreaker", "قاطع خرج كل إنفرتر (AC)", "A", acB)
	c.item("قاطع AC لخرج الإنفرتر", fmt.Sprintf("%.0f A · %s", acB, map[bool]string{true: "4P", false: "2P"}[in.Inverters.UnitPhases == 3]), math.Max(invUnits, 1), "قطعة")
	rcd := c.val("rcd", "قاطع تسرب (RCD)", "mA", in.Board.RCDmA)
	c.item("قاطع تسرب RCD Type A", fmt.Sprintf("%.0f mA · ≥ %.0f A", rcd, acB), 1, "قطعة")
	if battA > 0 {
		bb, _ := next(stdBreaker, battA*1.25/math.Max(invUnits, 1))
		c.val("battBreaker", "قاطع DC للبطارية (لكل إنفرتر)", "A", bb)
		c.item("قاطع DC للبطارية (MCCB DC)", fmt.Sprintf("%.0f A", bb), math.Max(invUnits, 1), "قطعة")
	}
	c.item("بورد ألواح (Combiner) IP65", fmt.Sprintf("%.0f مدخل", strings_), 1, "قطعة")
	c.check("ok", "كل أجهزة DC يجب أن تكون مصنّفة DC (لا AC) — والفيوز gPV فقط")
}
