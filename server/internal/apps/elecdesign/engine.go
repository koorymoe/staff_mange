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
	ATS       ATSIn       `json:"ats"`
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

// ── ٥ لوحة التحويل ATS ──
type ATSIn struct {
	Stages   int      `json:"stages"`  // 1 = مصدرين · 2 = ثلاث مصادر (مرحلتين)
	Phases   int      `json:"phases"`  // 1 أو 3
	Sources  []string `json:"sources"` // بالأولوية: solar · grid · generator
	DelaySec float64  `json:"delaySec"`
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
		Loads: LoadsIn{Diversity: 0.8, GridHours: 8, Generator: true, SystemType: "auto", Phases: 1},
		PV: PVIn{PanelW: 550, Voc: 49.6, Vmp: 41.6, Isc: 14, Imp: 13.2, CoefVoc: -0.28, SunHours: 4.5, PR: 0.8,
			TMin: -5, TCellMax: 70, MpptMinV: 120, MpptMaxV: 500, MaxDcV: 500, MaxIscMppt: 27, MpptCount: 2},
		Cables:    CablesIn{PVLength: 20, BattLength: 2, ACLength: 10},
		Inverters: InvertersIn{UnitKW: 6, SurgeFactor: 2, UnitPhases: 1, Margin: 1.25, MaxParallel: 6, MaxPvW: 8000},
		ATS:       ATSIn{Stages: 2, Phases: 1, Sources: []string{"solar", "grid", "generator"}, DelaySec: 5},
		Earthing:  EarthingIn{System: "TT", Resistivity: 50, RodLength: 2.4, RodDiamMM: 16, TargetOhm: 5},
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
	a := &in.ATS
	i(&a.Stages, d.ATS.Stages)
	i(&a.Phases, in.Loads.Phases)
	if len(a.Sources) == 0 {
		a.Sources = d.ATS.Sources
	}
	f(&a.DelaySec, d.ATS.DelaySec)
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
	{"ats", "لوحات التحويل (ATS)", "🔀"},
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
			c.check("warn", "ماكو أجهزة بجدول الأحمال — اكتب أجهزة الزبون أو اكتب الأرقام بإيدك")
		}
		if sysType == "on_grid" && nightWh > 0 {
			c.check("warn", "منظومة على الشبكة بلا بطاريات وأكو استهلاك ليلي %.0f Wh — الليل يبقى على الوطنية", nightWh)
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
	// ═══ ٥ ATS · ٦ التأريض · ٨ البورد ═══
	cA := mk(4)
	ats(cA, in, peakW, invTotalW)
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

var SysTypeAr = map[string]string{"on_grid": "على الشبكة (بلا بطاريات)", "off_grid": "منفصلة (بطاريات بس)", "hybrid": "هايبرد (ألواح + بطاريات + وطنية/مولدة)"}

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
		c.check("danger", "جهد السلسلة بالبرد %.0f V فوگ أقصى جهد الإنفرتر %.0f V — خطر على الإنفرتر (IEC 62548)", *series**vocCold, p.MaxDcV)
	case *series**vocCold > p.MpptMaxV:
		c.check("warn", "جهد السلسلة بالبرد %.0f V فوگ مدى الـMPPT %.0f V", *series**vocCold, p.MpptMaxV)
	default:
		c.check("ok", "جهد السلسلة بالبرد ضمن حدود الإنفرتر")
	}
	if *series**vmpHot < p.MpptMinV {
		c.check("warn", "جهد السلسلة بالحر %.0f V أقل من بداية الـMPPT %.0f V — الإنتاج يوقف بالظهر", *series**vmpHot, p.MpptMinV)
	}
	if *spm*p.Isc*1.25 > p.MaxIscMppt {
		c.check("danger", "تيار %.0f سلسلة على MPPT واحد %.1f A فوگ الحد %.1f A", *spm, *spm*p.Isc*1.25, p.MaxIscMppt)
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
			c.check("danger", "الألواح %.1f kWp فوگ أقصى ألواح يقبلها الإنفرتر %.1f kWp", *arrayW/1000, invUnits*in.Inverters.MaxPvW/1000)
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
		c.sec.Notes = append(c.sec.Notes, "منظومة على الشبكة — ماكو بطاريات")
		return
	}
	energy := (nightWh + peakW*0.5*b.ExtraNightH) * b.Autonomy
	needWh := energy / (b.DoD * b.Efficiency)
	c.info("energyWh", "الطاقة اللي لازم تطلع من البطارية", "Wh", energy)
	c.info("requiredWh", "السعة الاسمية المطلوبة (÷ عمق التفريغ ÷ الكفاءة)", "Wh", needWh)
	needAh := needWh / *battV
	c.info("requiredAh", "السعة المطلوبة على جهد المنظومة", "Ah", needAh)
	ser := *battV / b.UnitV
	if math.Abs(ser-math.Round(ser)) > 0.01 {
		c.check("danger", "جهد البطارية %.1f V ما يقسم جهد المنظومة %.1f V — ماكو ربط توالي صحيح", b.UnitV, *battV)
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
		c.check("danger", "تيار السلسلة %.0f A فوگ أقصى تفريغ للبطارية %.0f A — زيد سلاسل أو بطارية أكبر", *battA/p, b.UnitMaxA)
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
		c.sec.Notes = append(c.sec.Notes, "الكابلات انولّدت من الأقسام الثانية — تگدر تكتب كابلاتك بإيدك")
	}
	out := []cableRow{}
	for i, r := range runs {
		area, _, _, _, _ := CableSize(r)
		area = c.val(fmt.Sprintf("area%d", i), r.Name+" — المقطع", "mm²", area)
		drop := DropPct(r, area)
		amp := ampacity(area, r.Material)
		ok1, ok2 := drop <= r.MaxDrop+1e-9, amp >= r.Current*1.25 || amp == 0
		if amp == 0 {
			c.check("warn", "%s: المقطع %.1f mm² مو قياسي — تأكد من تحمّله بإيدك", r.Name, area)
		}
		if !ok1 {
			c.check("danger", "%s: هبوط الجهد %.2f%% فوگ المسموح %.1f%%", r.Name, drop, r.MaxDrop)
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

func ats(c *calc, in Inputs, peakW, invTotalW float64) {
	a := in.ATS
	load := math.Max(peakW, invTotalW)
	var i float64
	if a.Phases == 3 {
		i = load / (math.Sqrt(3) * 400 * 0.9)
	} else {
		i = load / 230
	}
	c.info("loadA", "تيار الحمل", "A", i)
	r, ok := next(stdBreaker, i*1.25)
	rating := c.val("rating", "تيار الـATS المقنن", "A", r)
	if !ok {
		c.check("warn", "التيار فوگ أكبر قياسي — اختار ATS صناعي")
	}
	poles := "2P (فاز + نيوترال)"
	pn := 2.0
	if a.Phases == 3 {
		poles, pn = "4P (ثلاث فاز + نيوترال)", 4
	}
	src := a.Sources
	if a.Stages == 1 && len(src) > 2 {
		src = src[:2]
	}
	if a.Stages == 2 && len(src) < 3 {
		c.check("danger", "التحويل بمرحلتين يحتاج ثلاث مصادر")
	}
	names := make([]string, len(src))
	for k, s := range src {
		names[k] = SourceAr[s]
	}
	stages := []string{}
	if a.Stages == 2 && len(src) >= 3 {
		stages = append(stages, fmt.Sprintf("المرحلة ١: %s ↔ %s (ATS %.0f A %s)", names[1], names[2], rating, poles))
		stages = append(stages, fmt.Sprintf("المرحلة ٢: %s ↔ خرج المرحلة ١ (ATS %.0f A %s)", names[0], rating, poles))
		c.item("ATS / كونتاكتر تحويل", fmt.Sprintf("%.0f A · %s", rating, poles), 2, "قطعة")
	} else if len(src) >= 2 {
		stages = append(stages, fmt.Sprintf("%s ↔ %s (ATS %.0f A %s)", names[0], names[1], rating, poles))
		c.item("ATS / كونتاكتر تحويل", fmt.Sprintf("%.0f A · %s", rating, poles), 1, "قطعة")
	}
	c.sec.Extra = map[string]any{"stages": stages, "priority": names}
	c.sec.Notes = append(c.sec.Notes, "الأولوية: "+strings.Join(names, " ← "))
	c.sec.Notes = append(c.sec.Notes, fmt.Sprintf("تأخير التحويل %.0f ثانية حتى المصدر يستقر قبل ما يحمّل", a.DelaySec))
	c.item("قاطع دخول لكل مصدر (MCB/MCCB)", fmt.Sprintf("%.0f A %s", rating, poles), float64(len(src)), "قطعة")
	c.item("ريلي مراقبة جهد (فوگ/تحت/فقدان فاز)", map[bool]string{true: "ثلاث فاز", false: "فاز واحد"}[a.Phases == 3], float64(len(src)-1), "قطعة")
	c.item("تايمر تأخير", "0–30 ثانية", float64(a.Stages), "قطعة")
	c.item("لمبات بيان لكل مصدر", "230V", float64(len(src)), "قطعة")
	c.item("مانعة صواعق AC Type 2", map[bool]string{true: "4P 275V", false: "2P 275V"}[a.Phases == 3], 1, "قطعة")
	c.check("ok", "قفل ميكانيكي وكهربائي (Interlock) إجباري — مصدرين ما يلتقون أبداً")
	_ = pn
}

func earthing(c *calc, in Inputs) {
	e := in.Earthing
	L, d := e.RodLength, e.RodDiamMM/1000
	r1 := e.Resistivity / (2 * math.Pi * L) * (math.Log(8*L/d) - 1)
	c.info("r1", "مقاومة قضيب واحد (ρ÷2πL × (ln(8L/d) − 1))", "Ω", r1)
	n := 1
	rn := r1
	if r1 > e.TargetOhm {
		keys := []int{}
		for k := range lambdaLine {
			keys = append(keys, k)
		}
		sort.Ints(keys)
		rn = math.Inf(1)
		for _, k := range keys {
			alpha := e.Resistivity / (2 * math.Pi * r1 * e.Spacing)
			r := r1 * (1 + lambdaLine[k]*alpha) / float64(k)
			n, rn = k, r
			if r <= e.TargetOhm {
				break
			}
		}
	}
	rods := c.val("rods", "عدد القضبان (بخط، BS 7430)", "قضيب", float64(n))
	if int(rods) != n {
		k := int(rods)
		if k <= 1 {
			rn = r1
		} else {
			lam, ok := lambdaLine[k]
			if !ok {
				lam = lambdaLine[20]
			}
			rn = r1 * (1 + lam*e.Resistivity/(2*math.Pi*r1*e.Spacing)) / float64(k)
		}
	}
	c.info("resistance", "المقاومة المتوقعة للمجموعة", "Ω", rn)
	if rn > e.TargetOhm {
		c.check("danger", "المقاومة المتوقعة %.1f Ω فوگ الهدف %.1f Ω — زيد قضبان، أو طوّلها، أو حسّن التربة (بنتونايت/فحم)", rn, e.TargetOhm)
	} else {
		c.check("ok", "المقاومة المتوقعة %.1f Ω ≤ الهدف %.1f Ω", rn, e.TargetOhm)
	}
	c.check("warn", "الرقم تقدير — لازم قياس بجهاز (Earth tester) بعد التنفيذ ويتسجل بالتسليم")
	if e.System == "TT" {
		c.sec.Notes = append(c.sec.Notes, "نظام TT (الشائع بالعراق): الحماية من الصدمة بالـRCD 30mA، والتأريض محلي")
	}
	c.item("قضيب تأريض نحاسي", fmt.Sprintf("%.1f m · Ø%.0f mm", L, e.RodDiamMM), rods, "قضيب")
	c.item("حفرة فحص (Inspection pit)", "مع غطاء", rods, "قطعة")
	c.item("موصل تأريض رئيسي", "نحاس 16 mm² (أخضر/أصفر)", math.Ceil(e.Spacing*math.Max(rods-1, 0)+15), "متر")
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
		c.sec.Notes = append(c.sec.Notes, fmt.Sprintf("فيوز السلسلة مو لازم: %.0f سلسلة على كل MPPT (IEC 62548-1)", spm))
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
	c.check("ok", "كل الأجهزة DC لازم مصنّفة DC (مو AC) — والفيوز gPV بس")
}
