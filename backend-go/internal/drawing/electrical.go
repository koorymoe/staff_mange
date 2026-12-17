package drawing

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"staffmange-api/internal/elecdesign"
)

// ═══ ⚡ مخطط الكهرباء من محرّك التصميم (elecdesign) — ثلاث أوراق ═══
//   E-01 المخطط الأحادي (Single Line Diagram): ألواح ← صندوق تجميع ← إنفرتر ← بطاريات،
//        الوطنية والمولدة ← ATS ← البورد الرئيسي ← الدوائر، والتأريض.
//   E-02 بورد التوزيع: الواجهة الأمامية (DIN rail) وجدول الدوائر وتوازن الفازات.
//   E-03 الجداول: بيانات التصميم، جدول الكابلات (هبوط الجهد)، المواد (BOM)، والفحوص.
// كل رقم بالرسم طالع من elecdesign.Compute — نفس أرقام شاشة «تصميم الكهرباء» — مو تخمين.

// ElecSpec مدخلات المخطط.
type ElecSpec struct {
	Project   string
	Title     string
	DrawingNo string
	Inputs    elecdesign.Inputs
	Overrides elecdesign.Overrides
}

type ecable struct {
	Name    string  `json:"name"`
	Kind    string  `json:"kind"`
	Current float64 `json:"current"`
	Length  float64 `json:"length"`
	Voltage float64 `json:"voltage"`
	Area    float64 `json:"area"`
	Drop    float64 `json:"drop"`
	Amp     float64 `json:"amp"`
	OkDrop  bool    `json:"okDrop"`
	OkAmp   bool    `json:"okAmp"`
}

type ecalc struct {
	res      elecdesign.Result
	in       elecdesign.Inputs
	v        map[string]float64
	sysType  string
	sysAr    string
	cables   []ecable
	circuits []elecdesign.Circuit
	boards   []elecdesign.BoardRow
	stages   []string
	invMode  string
	levels   int
	checks   []elecdesign.Check
	items    []elecdesign.Item
}

func (e *ecalc) val(k string) float64 { return e.v[k] }

func analyse(spec ElecSpec) *ecalc {
	r := elecdesign.Compute(spec.Inputs, spec.Overrides)
	e := &ecalc{res: r, in: r.Inputs, v: map[string]float64{}}
	for _, s := range r.Sections {
		for _, v := range s.Vals {
			e.v[v.Key] = v.Final
		}
		e.checks = append(e.checks, s.Checks...)
		e.items = append(e.items, s.Items...)
		if s.Extra == nil {
			continue
		}
		raw, _ := json.Marshal(s.Extra)
		switch s.Key {
		case "loads":
			var x struct {
				T  string `json:"systemType"`
				Ar string `json:"systemTypeAr"`
			}
			_ = json.Unmarshal(raw, &x)
			e.sysType, e.sysAr = x.T, x.Ar
		case "cables":
			var x struct {
				Runs []ecable `json:"runs"`
			}
			_ = json.Unmarshal(raw, &x)
			e.cables = x.Runs
		case "ats":
			var x struct {
				Circuits []elecdesign.Circuit  `json:"circuits"`
				Boards   []elecdesign.BoardRow `json:"boards"`
				Stages   []string              `json:"stages"`
				Levels   int                   `json:"levels"`
			}
			_ = json.Unmarshal(raw, &x)
			e.circuits, e.boards, e.stages, e.levels = x.Circuits, x.Boards, x.Stages, x.Levels
		case "inverters":
			var x struct {
				Mode string `json:"mode"`
			}
			_ = json.Unmarshal(raw, &x)
			e.invMode = x.Mode
		}
	}
	return e
}

var sysTypeEn = map[string]string{"on_grid": "ON-GRID", "off_grid": "OFF-GRID", "hybrid": "HYBRID"}

var sysTypeArShort = map[string]string{"on_grid": "على الشبكة", "off_grid": "منفصلة (Off-grid)", "hybrid": "هايبرد"}

func num(v float64) string {
	if math.Abs(v-math.Round(v)) < 0.005 {
		return fmt.Sprintf("%.0f", v)
	}
	if math.Abs(v*10-math.Round(v*10)) < 0.05 {
		return fmt.Sprintf("%.1f", v)
	}
	return fmt.Sprintf("%.2f", v)
}

func (e *ecalc) cable(prefix string) *ecable {
	for i := range e.cables {
		if strings.HasPrefix(e.cables[i].Name, prefix) {
			return &e.cables[i]
		}
	}
	return nil
}

func (e *ecalc) hasSource(s string) bool {
	for _, x := range e.in.Dist.Sources {
		if x == s {
			return true
		}
	}
	return false
}

func lbl(c *Canvas, x, y float64, s string, size float64, anchor string, bold bool, color string) {
	c.Text("E-TEXT", x, y, s, TextStyle{Size: size, Anchor: anchor, Bold: bold, Color: color})
}

func wire(c *Canvas, color string, w float64, pts ...Pt) {
	c.Poly("E-WIRE", pts, false, Style{Stroke: color, Width: w})
}

func dot(c *Canvas, x, y float64, color string) {
	c.Circle("E-WIRE", x, y, 0.7, Style{Fill: color})
}

func pe(c *Canvas, pts ...Pt) {
	c.Poly("E-EARTH", pts, false, Style{Stroke: EarthG, Width: 0.35, Dash: "2 1"})
}

func elecLayers(c *Canvas) {
	c.DefineLayer("E-WIRE", 7, "conductors")
	c.DefineLayer("E-SYMB", 7, "IEC symbols")
	c.DefineLayer("E-TEXT", 2, "annotation")
	c.DefineLayer("E-EARTH", 3, "earthing & bonding")
	c.DefineLayer("E-BOX", 8, "enclosures")
	c.DefineLayer("E-TABLE", 5, "schedules")
}

// Electrical يرسم المجموعة الكهربائية (٣ أوراق).
func Electrical(spec ElecSpec) (*Doc, error) {
	e := analyse(spec)
	if len(e.in.Loads.Items) == 0 {
		return nil, fmt.Errorf("ماكو أحمال ولا ألواح بالتصميم — اكتب الأجهزة (الاسم، الواط، العدد، ساعات النهار والليل) حتى ينحسب")
	}
	title := strings.TrimSpace(spec.Title)
	if title == "" {
		title = "منظومة طاقة شمسية " + sysTypeArShort[e.sysType]
	}
	no := spec.DrawingNo
	if no == "" {
		no = "AMU-EL"
	}
	d := &Doc{Kind: "electrical", Title: title}
	mk := func(n int, en, ar string) *Sheet {
		s := NewSheet(TitleInfo{Project: spec.Project, TitleEn: en, TitleAr: ar, DrawingNo: fmt.Sprintf("%s-%02d", no, n), Sheet: fmt.Sprintf("%d / 3", n), Discipline: "EL"})
		elecLayers(s.Canvas)
		return s
	}
	s1 := mk(1, "Single Line Diagram — "+sysTypeEn[e.sysType]+" PV System", "المخطط الأحادي — "+title)
	sld(s1, e)
	s2 := mk(2, "Main Distribution Board — Layout & Schedule", "بورد التوزيع الرئيسي — الواجهة والدوائر")
	boardSheet(s2, e)
	s3 := mk(3, "Design Data, Cable Schedule & BOM", "بيانات التصميم والكابلات والمواد")
	schedules(s3, e)
	d.Sheets = []*Canvas{s1.Canvas, s2.Canvas, s3.Canvas}
	for _, ch := range e.checks {
		if ch.Level != "ok" {
			d.Warnings = append(d.Warnings, ch.Text)
		}
	}
	d.Summary = []string{
		"نوع المنظومة: " + e.sysAr,
		fmt.Sprintf("الألواح: %s × %s W = %s kWp (%s بالتوالي × %s سلاسل)", num(e.val("pv.panels")), num(e.val("pv.panelW")), num(e.val("pv.arrayKWp")), num(e.val("pv.series")), num(e.val("pv.strings"))),
		fmt.Sprintf("الإنفرتر: %s × %s kW", num(e.val("inverters.units")), num(e.val("inverters.unitKW"))),
		fmt.Sprintf("القاطع الرئيسي %s A، %d دائرة بالبورد", num(e.val("ats.mainBreaker")), len(e.circuits)),
		fmt.Sprintf("التأريض: %s نقطة، المقاومة المتوقعة %s Ω", num(e.val("earthing.rods")), num(e.val("earthing.resistance"))),
	}
	if e.val("battery.units") > 0 && e.sysType != "on_grid" {
		d.Summary = append(d.Summary, fmt.Sprintf("البطاريات: %s × %s V %s Ah = %s kWh", num(e.val("battery.units")), num(e.in.Battery.UnitV), num(e.in.Battery.UnitAh), num(e.val("battery.bankKWh"))))
	}
	return d, nil
}

// ── E-01 المخطط الأحادي ──

func sld(s *Sheet, e *ecalc) {
	c := s.Canvas
	panels, series, strs := e.val("pv.panels"), e.val("pv.series"), int(e.val("pv.strings"))
	if strs < 1 {
		strs = 1
	}
	battery := e.sysType != "on_grid" && e.val("battery.units") > 0
	three := e.in.Dist.Phases == 3
	acTxt := "1Ø 230V 50Hz"
	poles := "2P"
	if three {
		acTxt, poles = "3Ø 400V 50Hz", "4P"
	}

	// ١) المصفوفة
	lbl(c, 32, 21, "PV ARRAY / مصفوفة الألواح", 3, "start", true, Navy)
	lbl(c, 32, 25.5, fmt.Sprintf("%s × %s Wp = %s kWp · %sS × %dP", num(panels), num(e.val("pv.panelW")), num(e.val("pv.arrayKWp")), num(series), strs), 2.2, "start", false, Ink)
	show := strs
	if show > 6 {
		show = 5
	}
	xs := make([]float64, show)
	for i := 0; i < show; i++ {
		x := 46 + float64(i)*12
		xs[i] = x
		lbl(c, x, 31, fmt.Sprintf("S%d", i+1), 2, "middle", true, Navy)
		wire(c, DCRed, 0.35, Pt{x, 32}, Pt{x, 36})
		SymPV(c, x, 38.5, 7, 4.5)
		wire(c, DCRed, 0.35, Pt{x, 40.75}, Pt{x, 43.25})
		SymPV(c, x, 45.5, 7, 4.5)
		c.Line("E-WIRE", x, 47.75, x, 52.5, Style{Stroke: DCRed, Width: 0.35, Dash: "0.6 0.9"})
		SymPV(c, x, 55, 7, 4.5)
		wire(c, DCRed, 0.35, Pt{x, 57.25}, Pt{x, 74})
	}
	if strs > show {
		lbl(c, xs[show-1]+9, 46, fmt.Sprintf("… +%d", strs-show), 2.4, "start", true, Navy)
	}
	lbl(c, xs[show-1]+5.5, 60, fmt.Sprintf("%s modules / string", num(series)), 1.8, "start", false, Gray)
	lbl(c, xs[show-1]+5.5, 63, fmt.Sprintf("Voc(cold) %s V · Vmp(hot) %s V", num(e.val("pv.stringVoc")), num(e.val("pv.stringVmp"))), 1.8, "start", false, Gray)

	// ٢) صندوق التجميع
	n := show
	xR := math.Max(xs[n-1]+16, 110)
	boxB := 112 + float64(n-1)/2*3.6 + 16
	lbl(c, 32, 73, "DC COMBINER BOX · IP65", 2, "start", true, Navy)
	gap := 3.6
	ys := make([]float64, n)
	for i := 0; i < n; i++ {
		x := xs[i]
		SymFuse(c, x, 79, 4.5, DCRed)
		SymIsolator(c, x, 93, 4.8, DCRed)
		ys[i] = 112 + (float64(n-1)/2-float64(n-1-i))*gap*-1
		wire(c, DCRed, 0.35, Pt{x, 97.8}, Pt{x, ys[i]}, Pt{158, ys[i]})
	}
	lbl(c, xs[0]-4.5, 79.5, "gPV", 1.7, "end", false, DCRed)
	lbl(c, xs[0]-4.5, 82, num(stdNext([]float64{10, 12, 15, 16, 20, 25, 30, 32}, e.in.PV.Isc*1.56))+"A", 1.7, "end", false, DCRed)
	lbl(c, xs[0]-4.5, 93, "DC ISO", 1.7, "end", false, DCRed)
	lbl(c, xs[0]-4.5, 95.5, num(e.val("board.isolatorV"))+"V "+num(e.val("board.isolatorA"))+"A", 1.7, "end", false, DCRed)
	// مانعة صواعق DC على الحزمة
	top := ys[n-1]
	bot := ys[0]
	c.Rect("E-BOX", 30, 69, xR-30, boxB-69, Style{Stroke: Navy, Width: 0.35, Dash: "2.5 1.2"})
	spdX := xR - 6
	dot(c, spdX, top, DCRed)
	wire(c, DCRed, 0.3, Pt{spdX, top}, Pt{spdX, bot + 2.5})
	SymSPD(c, spdX, bot+2.5, DCRed)
	lbl(c, spdX-2.5, bot+6, "SPD T2 DC", 1.7, "end", false, DCRed)
	lbl(c, spdX-2.5, bot+8.4, "Ucpv "+num(e.val("board.spdDcV"))+"V", 1.7, "end", false, DCRed)
	if cb := e.cable("الألواح"); cb != nil {
		lbl(c, xR+2, top-5.5, fmt.Sprintf("%d × 2C %s mm² PV1-F/H1Z2Z2-K", strs, num(cb.Area)), 1.9, "start", true, DCRed)
		lbl(c, xR+2, top-2.6, fmt.Sprintf("L=%s m · ΔV=%s%%", num(cb.Length), num(cb.Drop)), 1.9, "start", false, DCRed)
	}

	// ٣) الإنفرتر
	units := int(e.val("inverters.units"))
	if units < 1 {
		units = 1
	}
	ix, iy, isz := 175.0, 112.0, 34.0
	for k := min(units, 3) - 1; k > 0; k-- {
		c.Rect("E-SYMB", ix-isz/2+float64(k)*2.5, iy-isz/2-float64(k)*2.5, isz, isz, Style{Stroke: Ink, Width: 0.35, Fill: "#ffffff"})
	}
	SymInverter(c, ix, iy, isz)
	lbl(c, 156.5, ys[n-1]-1.2, "MPPT", 1.6, "end", false, Gray)
	invKind := map[string]string{"hybrid": "HYBRID", "off_grid": "OFF-GRID", "on_grid": "GRID-TIE"}[e.sysType]
	lbl(c, 150, 83, "INVERTER / العاكس", 2.6, "start", true, Navy)
	lbl(c, 150, 86.8, fmt.Sprintf("%d × %s kW %s · %s", units, num(e.val("inverters.unitKW")), invKind, acTxt), 1.9, "start", false, Ink)
	if units > 1 {
		lbl(c, 150, 90.2, "PARALLEL (MASTER/SLAVE)", 1.8, "start", false, Gray)
	}
	lbl(c, ix+isz/2+1, iy+isz/2+3.4, fmt.Sprintf("×%d", units), 2.6, "start", true, Navy)
	// تأريض جسم الإنفرتر
	pe(c, Pt{ix - isz/2, iy + isz/2 - 3}, Pt{150, iy + isz/2 - 3}, Pt{150, 188})

	// ٤) البطاريات
	if battery {
		bx := ix
		wire(c, DCRed, 0.45, Pt{bx, iy + isz/2}, Pt{bx, 137})
		SymBreaker(c, bx, 142, 5, DCRed)
		wire(c, DCRed, 0.45, Pt{bx, 147}, Pt{bx, 156})
		c.Rect("E-BOX", bx-12, 151, 24, 24, Style{Stroke: Navy, Width: 0.35, Dash: "2.5 1.2"})
		SymBattery(c, bx, 163)
		lbl(c, bx-4, 141, "MCCB DC", 1.8, "end", true, DCRed)
		lbl(c, bx-4, 143.6, num(e.val("board.battBreaker"))+" A", 1.8, "end", false, DCRed)
		if cb := e.cable("البطارية"); cb != nil {
			lbl(c, bx+3, 151.5-2.5, fmt.Sprintf("2×1C %s mm² · %s m", num(cb.Area), num(cb.Length)), 1.8, "start", false, DCRed)
		}
		chem := map[string]string{"lifepo4": "LiFePO4", "agm": "AGM", "gel": "GEL", "lead": "Lead-Acid"}[strings.ToLower(e.in.Battery.Chemistry)]
		if chem == "" {
			chem = e.in.Battery.Chemistry
		}
		lbl(c, bx+14, 158, "BATTERY BANK / البطاريات", 2.3, "start", true, Navy)
		lbl(c, bx+14, 161.8, fmt.Sprintf("%s · %s × %sV %sAh (%sS×%sP)", chem, num(e.val("battery.units")), num(e.in.Battery.UnitV), num(e.in.Battery.UnitAh), num(e.val("battery.series")), num(e.val("battery.parallel"))), 1.9, "start", false, Ink)
		lbl(c, bx+14, 165.2, fmt.Sprintf("%s kWh · usable %s kWh · %s V DC", num(e.val("battery.bankKWh")), num(e.val("battery.usableKWh")), num(e.val("battery.systemV"))), 1.9, "start", false, Ink)
		lbl(c, bx+14, 168.6, fmt.Sprintf("BMS · max %s A", num(e.val("battery.maxCurrent"))), 1.9, "start", false, Gray)
	}

	// ٥) مخرج الإنفرتر AC ← قاطع ← ATS
	ox := ix + 9
	wire(c, Ink, 0.45, Pt{ox, iy - isz/2}, Pt{ox, 79})
	SymBreaker(c, ox, 74, 5, "")
	lbl(c, ox+2.5, 73, "MCB "+num(e.val("board.acBreaker"))+"A "+poles, 1.8, "start", true, Ink)
	if cb := e.cable("خرج الإنفرتر"); cb != nil {
		lbl(c, ox+2.5, 76, fmt.Sprintf("%s mm² Cu · %s m · ΔV %s%%", num(cb.Area), num(cb.Length), num(cb.Drop)), 1.7, "start", false, Gray)
	}
	grid, gen := e.hasSource("grid"), e.hasSource("generator")
	if e.sysType == "off_grid" {
		grid = false
	}
	atsA := e.val("ats.atsRating")
	if atsA == 0 {
		atsA = e.val("ats.mainBreaker")
	}
	// المصادر فوگ يمين
	srcY := 26.0
	feed := Pt{}
	if grid || gen {
		var a, b Pt // مخارج المصادر
		if grid {
			gx := 238.0
			SymSource(c, gx, srcY, 5, "")
			lbl(c, gx, srcY-7, "GRID / الوطنية", 2.2, "middle", true, Navy)
			lbl(c, gx+6.5, srcY+1, acTxt, 1.8, "start", false, Gray)
			wire(c, Ink, 0.45, Pt{gx, srcY + 5}, Pt{gx, 36})
			SymMeter(c, gx, 40, 4)
			wire(c, Ink, 0.45, Pt{gx, 44}, Pt{gx, 49})
			a = Pt{gx, 49}
		}
		if gen {
			gx := 268.0
			SymSource(c, gx, srcY, 5, "G")
			lbl(c, gx, srcY-7, "GENERATOR / المولدة", 2.2, "middle", true, Navy)
			wire(c, Ink, 0.45, Pt{gx, srcY + 5}, Pt{gx, 49})
			b = Pt{gx, 49}
		}
		if grid && gen {
			// ATS-1: الوطنية ↔ المولدة
			SymATS(c, 253, 55, 30, 12, "ATS-1")
			wire(c, Ink, 0.45, a, Pt{245.5, 49})
			wire(c, Ink, 0.45, b, Pt{260.5, 49})
			lbl(c, 270, 56, fmt.Sprintf("%s A %s · interlocked", num(atsA), poles), 1.8, "start", false, Gray)
			feed = Pt{253, 61}
		} else if grid {
			feed = a
		} else {
			feed = b
		}
	}
	if feed.X != 0 {
		// ATS-2: المنظومة ↔ المصدر الثاني
		SymATS(c, 238, 92, 30, 12, "ATS-2")
		wire(c, Ink, 0.45, Pt{ox, 69}, Pt{ox, 64}, Pt{230.5, 64}, Pt{230.5, 86})
		wire(c, Ink, 0.45, feed, Pt{feed.X, 76}, Pt{245.5, 76}, Pt{245.5, 86})
		lbl(c, 255, 93, fmt.Sprintf("%s A %s · interlocked", num(atsA), poles), 1.8, "start", false, Gray)
		lbl(c, 255, 96, fmt.Sprintf("changeover delay %ss", num(e.in.Dist.DelaySec)), 1.8, "start", false, Gray)
		wire(c, Ink, 0.45, Pt{238, 98}, Pt{238, 113.5})
	} else {
		wire(c, Ink, 0.45, Pt{ox, 69}, Pt{ox, 64}, Pt{238, 64}, Pt{238, 113.5})
	}
	for i, st := range e.stages {
		lbl(c, 300, 22+float64(i)*3.4, st, 1.9, "start", false, Ink)
	}
	if len(e.stages) > 0 {
		lbl(c, 300, 18.6, "SOURCE CHANGEOVER / التحويل", 2.2, "start", true, Navy)
	}

	// ٦) البورد الرئيسي
	bx0, by0, bx1, by1 := 226.0, 106.0, 405.0, 212.0
	c.Rect("E-BOX", bx0, by0, bx1-bx0, by1-by0, Style{Stroke: Navy, Width: 0.4, Dash: "3 1.2"})
	lbl(c, bx1-2, by0+4, fmt.Sprintf("MAIN DISTRIBUTION BOARD (MDB) · %s WAYS · BUSBAR %s A", num(e.val("ats.ways")), num(e.val("ats.busbar"))), 2.1, "end", true, Navy)
	lbl(c, bx1-2, by0+7.8, "البورد الرئيسي", 2.1, "end", true, Ink)
	lbl(c, bx1-20, by0+7.8, acTxt+" · IP42", 1.9, "end", false, Gray)
	SymBreaker(c, 238, 119, 5.5, "")
	lbl(c, 241, 118.5, fmt.Sprintf("MAIN %s A %s", num(e.val("ats.mainBreaker")), poles), 2, "start", true, Ink)
	lbl(c, 241, 121.6, "Icu ≥ 6 kA", 1.7, "start", false, Gray)
	wire(c, Ink, 0.45, Pt{238, 124.5}, Pt{238, 140})
	dot(c, 238, 129, Ink)
	wire(c, Ink, 0.35, Pt{238, 129}, Pt{231, 129}, Pt{231, 131})
	SymSPD(c, 231, 131, "")
	lbl(c, 229, 136.5, "SPD T2", 1.6, "end", false, Ink)
	// البسبار
	bus := 140.0
	c.Line("E-WIRE", 236, bus, 401, bus, Style{Stroke: Ink, Width: 1.1})
	lbl(c, 401, bus-1.6, "BUSBAR "+num(e.val("ats.busbar"))+"A", 1.7, "end", false, Gray)
	// الدوائر: مجاميع RCCB (٥ دوائر) + دوائر بلا تسرب
	main := []elecdesign.Circuit{}
	for _, x := range e.circuits {
		if x.Board == 0 {
			main = append(main, x)
		}
	}
	type slot struct {
		c   elecdesign.Circuit
		n   int
		grp int // -1 = بلا RCCB
	}
	slots := []slot{}
	grp := 0
	inGrp := 0
	for i, x := range main {
		if x.RCD {
			if inGrp == 5 {
				grp++
				inGrp = 0
			}
			slots = append(slots, slot{x, i + 1, grp})
			inGrp++
		}
	}
	for i, x := range main {
		if !x.RCD {
			slots = append(slots, slot{x, i + 1, -1})
		}
	}
	maxShow := 14
	more := 0
	if len(slots) > maxShow {
		more = len(slots) - (maxShow - 1)
		slots = slots[:maxShow-1]
	}
	if e.levels == 2 && len(e.boards) > 1 {
		// مرحلتين: البورد الرئيسي يغذي فرعيات
		for i, b := range e.boards[1:] {
			if i >= 6 {
				break
			}
			x := 250 + float64(i)*24
			wire(c, Ink, 0.4, Pt{x, bus}, Pt{x, 160})
			SymBreaker(c, x, 165, 5, "")
			wire(c, Ink, 0.4, Pt{x, 170}, Pt{x, 182})
			c.Rect("E-BOX", x-9, 182, 18, 9, Style{Stroke: Ink, Width: 0.4, Fill: "#f7f9fb"})
			lbl(c, x, 187.6, fmt.Sprintf("SDB-%d", i+1), 2.1, "middle", true, Navy)
			lbl(c, x+2.5, 163, num(b.Feeder)+"A", 1.7, "start", true, Ink)
			lbl(c, x+2.5, 175, num(b.Area)+"mm²", 1.7, "start", false, Gray)
			lbl(c, x, 195, fmt.Sprintf("%d cct · ΔV %s%%", b.Circuits, num(b.DropPct)), 1.7, "middle", false, Gray)
		}
	} else {
		step := 11.5
		x0 := 256.0
		gStart := map[int]float64{}
		gEnd := map[int]float64{}
		for i, sl := range slots {
			x := x0 + float64(i)*step
			if sl.grp >= 0 {
				if _, ok := gStart[sl.grp]; !ok {
					gStart[sl.grp] = x
				}
				gEnd[sl.grp] = x
			}
		}
		for g, xa := range gStart {
			xb := gEnd[g]
			xm := xa
			wire(c, Ink, 0.4, Pt{xm, bus}, Pt{xm, 145.5})
			SymRCD(c, xm, 151, 5.5, "")
			wire(c, Ink, 0.4, Pt{xm, 156.5}, Pt{xm, 160})
			c.Line("E-WIRE", xm, 160, xb, 160, Style{Stroke: Ink, Width: 0.7})
			lbl(c, xm+2.5, 149, "RCCB", 1.7, "start", true, Ink)
			lbl(c, xm+2.5, 151.6, num(e.val("ats.mainBreaker"))+"A 30mA", 1.6, "start", false, Gray)
		}
		for i, sl := range slots {
			x := x0 + float64(i)*step
			if sl.grp < 0 {
				wire(c, Ink, 0.4, Pt{x, bus}, Pt{x, 163})
			} else {
				wire(c, Ink, 0.4, Pt{x, 160}, Pt{x, 163})
			}
			SymBreaker(c, x, 168, 5, "")
			wire(c, Ink, 0.4, Pt{x, 173}, Pt{x, 178})
			SymLoadArrow(c, x, 181)
			lbl(c, x+2.3, 166.4, fmt.Sprintf("C%.0f", sl.c.MCB), 1.7, "start", true, Ink)
			c.Text("E-TEXT", x-0.8, 183, Fit(fmt.Sprintf("CCT %d · %s", sl.n, sl.c.Name), 1.8, 26), TextStyle{Size: 1.8, Rotate: 90, Bold: true})
			c.Text("E-TEXT", x+1.6, 183, fmt.Sprintf("%s mm² · %s · %sW", num(sl.c.Area), sl.c.Phase, num(sl.c.Watts)), TextStyle{Size: 1.6, Rotate: 90, Color: Gray})
		}
		if more > 0 {
			x := x0 + float64(len(slots))*step
			lbl(c, x-2, 170, fmt.Sprintf("+%d", more), 2.6, "start", true, Navy)
			lbl(c, x-2, 173.5, "see E-02", 1.7, "start", false, Gray)
		}
		if len(slots) == 0 {
			lbl(c, 300, 170, "No circuits — add loads in the design", 2.2, "middle", false, Amber)
		}
	}
	// PE bar بالبورد
	c.Line("E-EARTH", 230, 207, 249, 207, Style{Stroke: EarthG, Width: 0.9})
	lbl(c, 230, 205.2, "PE BAR", 1.7, "start", true, EarthG)

	// ٧) التأريض
	met := 188.0
	c.Line("E-EARTH", 33, met, 160, met, Style{Stroke: EarthG, Width: 1})
	lbl(c, 34, met-2, "MAIN EARTHING TERMINAL (MET)", 2, "start", true, EarthG)
	pe(c, Pt{33, 36}, Pt{33, met})
	lbl(c, 31.5, 46, "frames", 1.6, "end", false, EarthG)
	pe(c, Pt{230, 207}, Pt{218, 207}, Pt{218, met}, Pt{160, met})
	ex := 96.0
	wire(c, EarthG, 0.45, Pt{ex, met}, Pt{ex, met + 5})
	SymEarth(c, ex, met+5, EarthG)
	er := fmt.Sprintf("%s rods × (%s × %s m Ø%s) · spacing %s m", num(e.val("earthing.rods")), num(e.val("earthing.sections")), num(e.in.Earthing.RodLength), num(e.in.Earthing.RodDiamMM), num(e.val("earthing.spacing")))
	lbl(c, ex+4, met+6.5, "EARTH ELECTRODE / الأرضي — "+e.in.Earthing.System, 2, "start", true, EarthG)
	lbl(c, ex+4, met+9.6, er, 1.8, "start", false, Ink)
	lbl(c, ex+4, met+12.6, fmt.Sprintf("R ≈ %s Ω (target ≤ %s Ω) — measure & record", num(e.val("earthing.resistance")), num(e.in.Earthing.TargetOhm)), 1.8, "start", false, Ink)

	// شريط تحت: دليل الرموز + الملاحظات
	x, y, w, _ := s.Bottom()
	c.Legend("E-TEXT", x, y, w*0.5, []LegendItem{
		{func(c *Canvas, x, y float64) { SymBreaker(c, x+4, y+2.6, 3, "") }, "Circuit breaker / قاطع"},
		{func(c *Canvas, x, y float64) { SymRCD(c, x+5, y+1.6, 2.6, "") }, "RCD 30 mA / قاطع تسرب"},
		{func(c *Canvas, x, y float64) { SymFuse(c, x+4, y+2.6, 3, DCRed) }, "Fuse gPV / فيوز"},
		{func(c *Canvas, x, y float64) { SymIsolator(c, x+4, y+2.6, 3, "") }, "DC isolator / عازل"},
		{func(c *Canvas, x, y float64) {
			c.Rect(elLayer, x+2.4, y, 3.2, 5, Style{Stroke: Ink, Width: 0.35, Fill: "#ffffff"})
			c.Arrow(elLayer, x+4, y+1, x+4, y+4.2, 1.2, Ink)
		}, "Surge arrester (SPD) / مانعة صواعق"},
		{func(c *Canvas, x, y float64) { wire(c, DCRed, 0.4, Pt{x, y + 2.6}, Pt{x + 8, y + 2.6}) }, "DC conductor / خط DC"},
		{func(c *Canvas, x, y float64) { wire(c, Ink, 0.45, Pt{x, y + 2.6}, Pt{x + 8, y + 2.6}) }, "AC conductor / خط AC"},
		{func(c *Canvas, x, y float64) { pe(c, Pt{x, y + 2.6}, Pt{x + 8, y + 2.6}) }, "Protective earth / أرضي"},
	}, 2)
	c.Notes("E-TEXT", x+w*0.52, y, w*0.48, "NOTES / ملاحظات", []string{
		"Design per IEC 60364-7-712, IEC 62548-1, IEC 60364-5-52 (cables) and BS 7430 (earthing).",
		"All DC devices DC-rated; string fuses type gPV; isolators 2-pole lockable.",
		"Voltage drop limits: PV DC ≤ 1.5%, battery ≤ 1%, AC ≤ 3%.",
		"Changeover devices mechanically & electrically interlocked — sources never in parallel.",
		"Earth resistance to be measured after installation and recorded at handover.",
		"Generated by Matrix from the company electrical design engine — engineer to verify before construction.",
	}, 1.75)
}

// ── E-02 البورد: الواجهة والدوائر ──

func boardSheet(s *Sheet, e *ecalc) {
	c := s.Canvas
	three := e.in.Dist.Phases == 3
	pn := 2
	poles := "2P"
	if three {
		pn, poles = 4, "4P"
	}
	main := e.circuits
	// الجدول يسار
	rows := [][]string{}
	var ph [3]float64
	for i, x := range main {
		rcd := "—"
		if x.RCD {
			rcd = "30mA"
		}
		db := "MDB"
		if x.Board > 0 {
			db = fmt.Sprintf("SDB-%d", x.Board)
		}
		rows = append(rows, []string{fmt.Sprintf("%d", i+1), x.Name, num(x.Watts), num(x.Amps), fmt.Sprintf("C%.0f", x.MCB), num(x.Area), x.Phase, rcd, db})
		switch x.Phase {
		case "L2":
			ph[1] += x.Amps
		case "L3":
			ph[2] += x.Amps
		default:
			ph[0] += x.Amps
		}
	}
	if len(rows) > 30 {
		rows = append(rows[:29], []string{"…", fmt.Sprintf("+%d more", len(rows)-29), "", "", "", "", "", "", ""})
	}
	cols := []Col{{"No.", 9, "middle"}, {"Circuit / الدائرة", 50, "start"}, {"Load W", 16, "end"}, {"I (A)", 14, "end"}, {"MCB", 13, "middle"}, {"mm²", 12, "middle"}, {"Ph", 10, "middle"}, {"RCD", 14, "middle"}, {"Board", 16, "middle"}}
	h := c.Table("E-TABLE", 25, 16, "CIRCUIT SCHEDULE / جدول الدوائر — MDB", cols, rows, 4.6, 2)
	// توازن الفازات
	py := 16 + h + 6
	if three {
		prow := [][]string{{"L1", num(ph[0])}, {"L2", num(ph[1])}, {"L3", num(ph[2])}}
		c.Table("E-TABLE", 25, py, "PHASE BALANCE / توازن الفازات (A)", []Col{{"Phase", 20, "middle"}, {"Σ I (A)", 30, "end"}}, prow, 4.6, 2)
	} else {
		lbl(c, 25, py+3, fmt.Sprintf("Single phase 230V — Σ circuit current %s A, demand %s A (diversity %s)", num(ph[0]), num(e.val("ats.demandA")), num(e.in.Loads.Diversity)), 2.1, "start", false, Ink)
	}

	// تحميل القواطع: تيار الدائرة ÷ القاطع
	ly := py + 14
	if three {
		ly = py + 30
	}
	if len(main) > 0 && ly < 190 {
		lbl(c, 25, ly, "MCB LOADING / تحميل القواطع (I ÷ In)", 2.6, "start", true, Navy)
		c.Line("E-TABLE", 25, ly+1.4, 180, ly+1.4, Style{Stroke: Navy, Width: 0.3})
		bw := 95.0
		yy := ly + 5
		for i, x := range main {
			if yy > 205 {
				lbl(c, 25, yy+1, fmt.Sprintf("+%d more…", len(main)-i), 1.9, "start", false, Gray)
				break
			}
			r := 0.0
			if x.MCB > 0 {
				r = x.Amps / x.MCB
			}
			col := EarthG
			if r > 0.8 {
				col = Amber
			}
			if r > 1 {
				col = DCRed
			}
			lbl(c, 25, yy+2.2, Fit(fmt.Sprintf("%d. %s", i+1, x.Name), 1.9, 48), 1.9, "start", false, Ink)
			c.Rect("E-TABLE", 76, yy, bw, 3, Style{Fill: Faint})
			c.Rect("E-TABLE", 76, yy, bw*math.Min(r, 1), 3, Style{Fill: col})
			lbl(c, 76+bw+2, yy+2.3, fmt.Sprintf("%s / %.0f A  (%s%%)", num(x.Amps), x.MCB, num(math.Round(r*100))), 1.8, "start", false, Ink)
			yy += 4.4
		}
	}

	// الواجهة يمين: صندوق البورد وصفوف DIN
	type mod struct {
		w     int
		top   string
		bot   string
		color string
	}
	mods := []mod{{pn, fmt.Sprintf("%s A", num(e.val("ats.mainBreaker"))), "MAIN " + poles, "#cfd8dc"}, {pn, "SPD", "T2", "#ffe0b2"}}
	if three {
		mods = append(mods, mod{1, "L1", "IND", "#ffcdd2"}, mod{1, "L2", "IND", "#fff9c4"}, mod{1, "L3", "IND", "#bbdefb"})
	} else {
		mods = append(mods, mod{1, "ON", "IND", "#c8e6c9"})
	}
	if e.levels == 2 && len(e.boards) > 1 {
		for i, b := range e.boards[1:] {
			mods = append(mods, mod{pn, num(b.Feeder) + "A", fmt.Sprintf("SDB-%d", i+1), "#ffffff"})
		}
	} else {
		inGrp := 5
		for i, x := range main {
			if x.RCD {
				if inGrp == 5 {
					mods = append(mods, mod{pn, "RCCB", "30mA", "#e1bee7"})
					inGrp = 0
				}
				inGrp++
				mods = append(mods, mod{1, fmt.Sprintf("C%.0f", x.MCB), fmt.Sprintf("%d", i+1), "#ffffff"})
			}
		}
		for i, x := range main {
			if !x.RCD {
				mods = append(mods, mod{1, fmt.Sprintf("C%.0f", x.MCB), fmt.Sprintf("%d", i+1), "#ffffff"})
			}
		}
	}
	ways := int(e.val("ats.ways"))
	perRow := 12
	if ways%18 == 0 {
		perRow = 18
	}
	type placed struct {
		m        mod
		row, col int
	}
	pl := []placed{}
	row, col, used := 0, 0, 0
	for _, m := range mods {
		if m.w > perRow {
			m.w = perRow
		}
		if col+m.w > perRow {
			row++
			col = 0
		}
		pl = append(pl, placed{m, row, col})
		col += m.w
		used += m.w
	}
	slots := row*perRow + col
	if ways < slots {
		ways = slots
	}
	nRows := (ways + perRow - 1) / perRow
	occ := map[[2]int]bool{}
	for _, p := range pl {
		for k := 0; k < p.m.w; k++ {
			occ[[2]int{p.row, p.col + k}] = true
		}
	}
	mw := math.Min(10, (180-26)/float64(perRow))
	mh := mw * 2.7
	rowGap := mh + 14
	ew := float64(perRow)*mw + 26
	eh := float64(nRows)*rowGap + 30
	ex0 := 215 + (190-ew)/2
	ey0 := 24.0
	lbl(c, ex0+ew/2, ey0-4, "FRONT VIEW (DOOR REMOVED) / الواجهة الأمامية", 2.6, "middle", true, Navy)
	c.Rect("E-BOX", ex0, ey0, ew, eh, Style{Stroke: Ink, Width: 0.8, Fill: "#f5f6f7"})
	c.Rect("E-BOX", ex0+3, ey0+3, ew-6, eh-6, Style{Stroke: Gray, Width: 0.25})
	c.Circle("E-BOX", ex0+1.5, ey0+12, 0.9, Style{Fill: Gray})
	c.Circle("E-BOX", ex0+1.5, ey0+eh-12, 0.9, Style{Fill: Gray})
	rx := ex0 + 13
	for r := 0; r < nRows; r++ {
		ry := ey0 + 12 + float64(r)*rowGap
		c.Rect("E-BOX", rx-4, ry+mh/2-1.5, float64(perRow)*mw+8, 3, Style{Fill: "#b0bec5"})
		lbl(c, rx-6, ry+mh/2+0.8, fmt.Sprintf("R%d", r+1), 1.7, "end", true, Gray)
		for cc := 0; cc < perRow; cc++ {
			if occ[[2]int{r, cc}] {
				continue
			}
			x := rx + float64(cc)*mw
			c.Rect("E-SYMB", x+0.25, ry+mh*0.08, mw-0.5, mh*0.84, Style{Stroke: Light, Width: 0.25, Fill: "#eceff1"})
		}
	}
	for _, p := range pl {
		m := p.m
		x := rx + float64(p.col)*mw
		ry := ey0 + 12 + float64(p.row)*rowGap
		cx := x + float64(m.w)*mw/2
		c.Rect("E-SYMB", x+0.25, ry, float64(m.w)*mw-0.5, mh, Style{Stroke: Ink, Width: 0.3, Fill: m.color})
		c.Rect("E-SYMB", x+0.25, ry+mh*0.3, float64(m.w)*mw-0.5, mh*0.4, Style{Stroke: Light, Width: 0.2, Fill: "#fafafa"})
		c.Rect("E-SYMB", cx-mw*0.18, ry+mh*0.36, mw*0.36, mh*0.28, Style{Fill: "#37474f"})
		c.Text("E-TEXT", cx, ry+mh*0.18, m.top, TextStyle{Size: math.Min(2.2, mw*0.26), Anchor: "middle", Bold: true, Middle: true})
		c.Text("E-TEXT", cx, ry+mh*0.85, m.bot, TextStyle{Size: math.Min(2, mw*0.24), Anchor: "middle", Color: Gray, Middle: true})
	}
	// N وE تحت
	by := ey0 + eh - 9
	c.Rect("E-BOX", ex0+10, by, ew/2-14, 3.2, Style{Fill: "#90a4ae"})
	lbl(c, ex0+12, by-1, "N BAR", 1.7, "start", true, Ink)
	c.Rect("E-BOX", ex0+ew/2+4, by, ew/2-14, 3.2, Style{Fill: EarthG})
	lbl(c, ex0+ew/2+6, by-1, "PE BAR", 1.7, "start", true, EarthG)
	// أبعاد تقريبية
	dimH(c, ex0, ex0+ew, ey0+eh+6, fmt.Sprintf("≈ %s mm", num(float64(perRow)*18+90)))
	lbl(c, ex0+ew/2, ey0+eh+13, fmt.Sprintf("%d ways · %d used · %d spare (%s%%)", ways, used, ways-used, num(float64(ways-used)/float64(ways)*100)), 2, "middle", false, Ink)
	lbl(c, ex0+ew/2, ey0+eh+17, "1 module = 18 mm DIN (EN 60715)", 1.8, "middle", false, Gray)

	x, y, w, _ := s.Bottom()
	c.Notes("E-TEXT", x, y, w, "NOTES / ملاحظات", []string{
		"Circuits generated from the load list: heavy loads (≥1 kW) one circuit each; lighting 10 A; sockets grouped at 16 A.",
		"Max 5 circuits per 30 mA RCCB so one fault does not trip the whole building (IEC 60364-4-41).",
		"Cable sizes per IEC 60364-5-52 method C, copper; verify for long runs and grouping.",
		"Label every circuit at the board and keep this schedule inside the door.",
	}, 1.8)
}

func stdNext(std []float64, v float64) float64 {
	for _, x := range std {
		if x >= v {
			return x
		}
	}
	return std[len(std)-1]
}

func dimH(c *Canvas, x1, x2, y float64, txt string) {
	st := Style{Stroke: Ink, Width: 0.2}
	c.Line("E-TEXT", x1, y, x2, y, st)
	c.Line("E-TEXT", x1, y-2, x1, y+2, st)
	c.Line("E-TEXT", x2, y-2, x2, y+2, st)
	c.Line("E-TEXT", x1-1, y+1, x1+1, y-1, Style{Stroke: Ink, Width: 0.35})
	c.Line("E-TEXT", x2-1, y+1, x2+1, y-1, Style{Stroke: Ink, Width: 0.35})
	c.Text("E-TEXT", (x1+x2)/2, y-1, txt, TextStyle{Size: 2, Anchor: "middle"})
}

// ── E-03 الجداول ──

func schedules(s *Sheet, e *ecalc) {
	c := s.Canvas
	data := [][]string{
		{"System type / نوع المنظومة", e.sysAr + " (" + sysTypeEn[e.sysType] + ")"},
		{"Daily energy / الاستهلاك اليومي", num(e.val("loads.totalWh")/1000) + " kWh (day " + num(e.val("loads.dayWh")/1000) + " · night " + num(e.val("loads.nightWh")/1000) + ")"},
		{"Peak demand / الحمل الأقصى", num(e.val("loads.peakW")) + " W · surge " + num(e.val("loads.surgeW")) + " W"},
		{"PV array / الألواح", fmt.Sprintf("%s × %s Wp = %s kWp (%sS×%sP)", num(e.val("pv.panels")), num(e.val("pv.panelW")), num(e.val("pv.arrayKWp")), num(e.val("pv.series")), num(e.val("pv.strings")))},
		{"PV yield / الإنتاج", num(e.val("pv.energyDay")) + " kWh/day · DC/AC " + num(e.val("pv.dcAcRatio"))},
		{"Inverters / العواكس", fmt.Sprintf("%s × %s kW = %s kW", num(e.val("inverters.units")), num(e.val("inverters.unitKW")), num(e.val("inverters.totalKW")))},
	}
	if e.sysType != "on_grid" {
		data = append(data, []string{"Battery / البطاريات", fmt.Sprintf("%s kWh (usable %s) · %s V", num(e.val("battery.bankKWh")), num(e.val("battery.usableKWh")), num(e.val("battery.systemV")))})
	}
	data = append(data,
		[]string{"Main breaker / القاطع الرئيسي", num(e.val("ats.mainBreaker")) + " A · busbar " + num(e.val("ats.busbar")) + " A · " + num(e.val("ats.ways")) + " ways"},
		[]string{"Earthing / التأريض", fmt.Sprintf("%s · %s rods · R≈%s Ω", e.in.Earthing.System, num(e.val("earthing.rods")), num(e.val("earthing.resistance")))},
	)
	h := c.Table("E-TABLE", 25, 16, "DESIGN DATA / بيانات التصميم", []Col{{"Item", 62, "start"}, {"Value", 118, "start"}}, data, 4.6, 2)
	// الكابلات
	crow := [][]string{}
	for _, cb := range e.cables {
		ok := "✓"
		if !cb.OkDrop || !cb.OkAmp {
			ok = "✗"
		}
		kind := map[string]string{"dc": "DC", "ac1": "AC 1Ø", "ac3": "AC 3Ø"}[cb.Kind]
		crow = append(crow, []string{cb.Name, kind, num(cb.Area) + " mm²", num(cb.Length), num(cb.Current), num(cb.Amp), num(cb.Drop) + "%", ok})
	}
	y := 16 + h + 6
	h2 := c.Table("E-TABLE", 25, y, "CABLE SCHEDULE / جدول الكابلات (Cu)", []Col{{"Run / المسار", 60, "start"}, {"Type", 16, "middle"}, {"Size", 20, "middle"}, {"L (m)", 15, "end"}, {"I (A)", 16, "end"}, {"Iz (A)", 17, "end"}, {"ΔV", 18, "end"}, {"OK", 18, "middle"}}, crow, 4.6, 2)
	y += h2 + 6
	// الفحوص
	notes := []string{}
	for _, ch := range e.checks {
		mark := "✓ "
		if ch.Level == "warn" {
			mark = "⚠ "
		} else if ch.Level == "danger" {
			mark = "✗ "
		}
		notes = append(notes, mark+ch.Text)
	}
	if len(notes) > 12 {
		notes = notes[:12]
	}
	c.Notes("E-TEXT", 25, y, 180, "DESIGN CHECKS / الفحوص", notes, 1.9)
	// المواد يمين
	brow := [][]string{}
	for _, it := range e.items {
		if it.Qty <= 0 {
			continue
		}
		brow = append(brow, []string{it.Name, it.Spec, num(it.Qty), it.Unit})
	}
	if len(brow) > 40 {
		brow = append(brow[:39], []string{"…", fmt.Sprintf("+%d", len(brow)-39), "", ""})
	}
	c.Table("E-TABLE", 213, 16, "BILL OF MATERIALS / قائمة المواد", []Col{{"Item / المادة", 62, "start"}, {"Specification / المواصفة", 86, "start"}, {"Qty", 14, "end"}, {"Unit", 30, "middle"}}, brow, 4.4, 1.85)
}
