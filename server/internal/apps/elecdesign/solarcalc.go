package elecdesign

import (
	"fmt"
	"math"
	"strings"
)

// ═══ حاسبة الطاقة الشمسية — نقل «حاسبة الطاقة السريعة» و«اقتراح الأسعار حسب السعة» من القديم ═══
// القديم (SolarPage.tsx): اليومي = الشهري ÷ 30 · السعة = ceil(اليومي ÷ 4.5) · الألواح = ceil(السعة×1000 ÷ 550)
// · البطارية = ceil(السعة×1000 ÷ 48 ÷ 0.8) · الحدادة 70,000/kW · البرمجة 45,000/kW (أو 60,000/أمبير)
// · التنصيب 60,000/kW (أو 50,000/أمبير). كلها كانت أرقام ثابتة بالكود — هسه **كل رقم إدخال يدوي**
// وافتراضه من إعدادات الحاسبة (المالك يغيّرها)، والحساب بالسيرفر حتى كل الأجهزة تطلّع نفس الرقم.

// SolarParams المعاملات — صفر = من الإعدادات.
type SolarParams struct {
	SunHours      float64 `json:"sunHours"`
	PanelW        float64 `json:"panelW"`
	BatteryV      float64 `json:"batteryV"`
	DoD           float64 `json:"dod"`
	DaysInMonth   float64 `json:"daysInMonth"`
	IronPerKW     int64   `json:"ironPerKW"`
	ProgramPerKW  int64   `json:"programPerKW"`
	InstallPerKW  int64   `json:"installPerKW"`
	ProgramPerAmp int64   `json:"programPerAmp"`
	InstallPerAmp int64   `json:"installPerAmp"`
	IronPerAmp    int64   `json:"ironPerAmp"`
}

// DefaultSolar نفس أرقام القديم بالضبط.
func DefaultSolar() SolarParams {
	return SolarParams{SunHours: 4.5, PanelW: 550, BatteryV: 48, DoD: 0.8, DaysInMonth: 30,
		IronPerKW: 70000, ProgramPerKW: 45000, InstallPerKW: 60000, ProgramPerAmp: 60000, InstallPerAmp: 50000, IronPerAmp: 70000}
}

// PriceLine سطر يدوي (تسليك، حديد، مواد…).
type PriceLine struct {
	Label string  `json:"label"`
	Qty   float64 `json:"qty"`
	Unit  string  `json:"unit"`
	Price int64   `json:"price"`
}

type SolarIn struct {
	MonthlyKWh float64     `json:"monthlyKWh"`
	DailyKWh   float64     `json:"dailyKWh"` // بدل الشهري (اختياري)
	Params     SolarParams `json:"params"`
	// يدوي فوگ المحسوب (صفر = المحسوب)
	KW        float64 `json:"kw"`
	Panels    float64 `json:"panels"`
	BatteryAh float64 `json:"batteryAh"`
	// التسعير
	Capacity      string      `json:"capacity"` // «5 كيلو واط» أو «40A» — مثل القديم
	PanelPrice    int64       `json:"panelPrice"`
	InverterQty   float64     `json:"inverterQty"`
	InverterPrice int64       `json:"inverterPrice"`
	BatteryQty    float64     `json:"batteryQty"`
	BatteryPrice  int64       `json:"batteryPrice"`
	BoardPrice    int64       `json:"boardPrice"`
	Iron          *int64      `json:"iron"`    // nil = الاقتراح
	Program       *int64      `json:"program"` // nil = الاقتراح
	Install       *int64      `json:"install"` // nil = الاقتراح
	Warranty      int64       `json:"warranty"`
	Lines         []PriceLine `json:"lines"`
	Discount      int64       `json:"discount"`
}

type SolarOut struct {
	Params     SolarParams `json:"params"`
	DailyKWh   float64     `json:"dailyKWh"`
	KWCalc     float64     `json:"kwCalc"`
	KW         float64     `json:"kw"`
	PanelsCalc float64     `json:"panelsCalc"`
	Panels     float64     `json:"panels"`
	AhCalc     float64     `json:"batteryAhCalc"`
	Ah         float64     `json:"batteryAh"`
	ArrayKWp   float64     `json:"arrayKWp"`
	// اقتراح الأسعار حسب السعة (مثل القديم)
	CapNum   float64     `json:"capNum"`
	CapUnit  string      `json:"capUnit"` // kw · amp · ""
	SugIron  int64       `json:"sugIron"`
	SugProg  int64       `json:"sugProgram"`
	SugInst  int64       `json:"sugInstall"`
	Rows     []PriceLine `json:"rows"`
	Subtotal int64       `json:"subtotal"`
	Discount int64       `json:"discount"`
	Total    int64       `json:"total"`
	Notes    []string    `json:"notes"`
}

func merge(p, d SolarParams) SolarParams {
	f := func(a *float64, b float64) {
		if *a <= 0 {
			*a = b
		}
	}
	i := func(a *int64, b int64) {
		if *a <= 0 {
			*a = b
		}
	}
	f(&p.SunHours, d.SunHours)
	f(&p.PanelW, d.PanelW)
	f(&p.BatteryV, d.BatteryV)
	f(&p.DoD, d.DoD)
	f(&p.DaysInMonth, d.DaysInMonth)
	i(&p.IronPerKW, d.IronPerKW)
	i(&p.ProgramPerKW, d.ProgramPerKW)
	i(&p.InstallPerKW, d.InstallPerKW)
	i(&p.ProgramPerAmp, d.ProgramPerAmp)
	i(&p.InstallPerAmp, d.InstallPerAmp)
	i(&p.IronPerAmp, d.IronPerAmp)
	return p
}

// parseCapacity نفس قراءة القديم: الرقم من النص، و«a» = أمبير، «kw»/«كيلو» = كيلوواط.
func parseCapacity(s string) (float64, string) {
	var num strings.Builder
	dot := false
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			num.WriteRune(r)
		case r >= '٠' && r <= '٩':
			num.WriteRune('0' + (r - '٠'))
		case (r == '.' || r == '٫') && !dot:
			dot = true
			num.WriteRune('.')
		}
	}
	var v float64
	fmt.Sscan(num.String(), &v)
	low := strings.ToLower(s)
	switch {
	case strings.Contains(low, "kw") || strings.Contains(s, "كيلو"):
		return v, "kw"
	case strings.Contains(low, "a") || strings.Contains(s, "أمبير") || strings.Contains(s, "امبير"):
		return v, "amp"
	}
	return v, ""
}

// SolarCalc الحساب كله. defaults = إعدادات الحاسبة.
func SolarCalc(in SolarIn, defaults SolarParams) (SolarOut, error) {
	p := merge(in.Params, merge(defaults, DefaultSolar()))
	if p.DoD > 1 || p.SunHours > 12 || p.DaysInMonth > 31 {
		return SolarOut{}, fmt.Errorf("أرقام مو منطقية: عمق التفريغ لحد 1، ساعات الشمس لحد 12، أيام الشهر لحد 31")
	}
	out := SolarOut{Params: p, Notes: []string{}}
	daily := in.DailyKWh
	if daily <= 0 {
		daily = in.MonthlyKWh / p.DaysInMonth
	}
	out.DailyKWh = round(daily, 2)
	if daily > 0 {
		out.KWCalc = math.Ceil(daily / p.SunHours)
	}
	out.KW = out.KWCalc
	if in.KW > 0 {
		out.KW = in.KW
	}
	out.PanelsCalc = math.Ceil(out.KW * 1000 / p.PanelW)
	out.Panels = out.PanelsCalc
	if in.Panels > 0 {
		out.Panels = in.Panels
	}
	out.AhCalc = math.Ceil(out.KW * 1000 / p.BatteryV / p.DoD)
	out.Ah = out.AhCalc
	if in.BatteryAh > 0 {
		out.Ah = in.BatteryAh
	}
	out.ArrayKWp = round(out.Panels*p.PanelW/1000, 2)

	capText := in.Capacity
	if strings.TrimSpace(capText) == "" && out.KW > 0 {
		capText = fmt.Sprintf("%g kw", out.KW)
	}
	out.CapNum, out.CapUnit = parseCapacity(capText)
	if out.CapNum > 0 {
		switch out.CapUnit {
		case "amp":
			out.SugIron, out.SugProg, out.SugInst = int64(out.CapNum*float64(p.IronPerAmp)), int64(out.CapNum*float64(p.ProgramPerAmp)), int64(out.CapNum*float64(p.InstallPerAmp))
		case "kw":
			out.SugIron, out.SugProg, out.SugInst = int64(out.CapNum*float64(p.IronPerKW)), int64(out.CapNum*float64(p.ProgramPerKW)), int64(out.CapNum*float64(p.InstallPerKW))
		default: // القديم: وحدة مو معروفة = 70,000 / 50,000 / 50,000
			out.SugIron, out.SugProg, out.SugInst = int64(out.CapNum*70000), int64(out.CapNum*50000), int64(out.CapNum*50000)
			out.Notes = append(out.Notes, "ما عرفنا وحدة السعة (اكتب kW أو A) — الاقتراح بالأرقام العامة")
		}
	}
	pick := func(v *int64, sug int64) int64 {
		if v != nil {
			return *v
		}
		return sug
	}
	add := func(label string, qty float64, unit string, price int64) {
		if qty > 0 && price > 0 {
			out.Rows = append(out.Rows, PriceLine{Label: label, Qty: qty, Unit: unit, Price: price})
		}
	}
	add("الألواح", out.Panels, "لوح", in.PanelPrice)
	add("الإنفرتر", math.Max(in.InverterQty, 1), "جهاز", in.InverterPrice)
	add("البطاريات", math.Max(in.BatteryQty, 1), "بطارية", in.BatteryPrice)
	add("البورد", 1, "قطعة", in.BoardPrice)
	add("الحدادة", 1, "مجموعة", pick(in.Iron, out.SugIron))
	add("البرمجة", 1, "مقطوع", pick(in.Program, out.SugProg))
	add("التنصيب", 1, "مقطوع", pick(in.Install, out.SugInst))
	add("الضمان", 1, "مقطوع", in.Warranty)
	for _, l := range in.Lines {
		if l.Qty < 0 || l.Price < 0 {
			return out, fmt.Errorf("ماكو كمية أو سعر بالسالب (%s)", l.Label)
		}
		add(strings.TrimSpace(l.Label), l.Qty, l.Unit, l.Price)
	}
	if out.Rows == nil {
		out.Rows = []PriceLine{}
	}
	for _, r := range out.Rows {
		out.Subtotal += int64(math.Round(r.Qty * float64(r.Price)))
	}
	if in.Discount < 0 || in.Discount > out.Subtotal {
		return out, fmt.Errorf("الخصم لازم بين صفر والمجموع")
	}
	out.Discount = in.Discount
	out.Total = out.Subtotal - in.Discount
	return out, nil
}
