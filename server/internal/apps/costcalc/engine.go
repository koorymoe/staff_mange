package costcalc

import (
	"math"

	"alamani/internal/platform/httpx"
)

// ═══ محرك الشبكات (منقول من NetworkPriceItem.CalculateLine القديم) ═══

// line يحسب سطر واحد. المقطوعة (tiered) تنحسب كاملة حتى لو الكمية أقل من المشمولة — «لحد ٢٠ متر ١٢ ألف»
// يعني ١٢ ألف حتى لو الشغلة ٥ أمتار، لأن الطلعة والوكت نفسهم.
func (it Item) line(q float64) NetLineResult {
	r := NetLineResult{ItemID: it.ID, Label: it.Label, Unit: it.Unit, Quantity: q}
	if q <= 0 {
		return r
	}
	switch it.Mode {
	case "tiered":
		r.BasePart = it.BasePrice
		if q > it.IncludedQty {
			r.ExtraQty = q - it.IncludedQty
			r.ExtraPart = int64(math.Round(r.ExtraQty * float64(it.ExtraPerUnit)))
		}
	case "bracket":
		r.UnitPrice = it.bracketPrice(q)
		r.BasePart = int64(math.Round(float64(r.UnitPrice) * q))
	default:
		r.UnitPrice = it.BasePrice
		r.BasePart = int64(math.Round(float64(it.BasePrice) * q))
	}
	r.Total = r.BasePart + r.ExtraPart
	return r
}

// bracketPrice سعر الوحدة حسب الشريحة؛ آخر شريحة upTo=0 = «وأكثر»، وإذا ماكو مفتوحة ياخذ سعر آخر شريحة (مو صفر).
func (it Item) bracketPrice(q float64) int64 {
	var last int64
	for _, b := range it.Brackets {
		last = b.UnitPrice
		if b.UpTo <= 0 || q <= b.UpTo {
			return b.UnitPrice
		}
	}
	return last
}

func network(items map[string]Item, lines []NetLine, discount int64) (NetResult, error) {
	res := NetResult{Lines: []NetLineResult{}}
	if len(lines) == 0 {
		return res, httpx.UserError{Msg: "ضيف فقرة وحدة على الأقل"}
	}
	for _, l := range lines {
		it, ok := items[l.ItemID]
		if !ok || !it.Active {
			return res, httpx.UserError{Msg: "فقرة تسعيرة مو موجودة أو موقوفة"}
		}
		if l.Quantity < 0 || l.Quantity > 100000 {
			return res, httpx.UserError{Msg: "الكمية لازم بين 0 و100000"}
		}
		ln := it.line(l.Quantity)
		res.Lines = append(res.Lines, ln)
		res.Subtotal += ln.Total
	}
	res.Discount = min(max(discount, 0), res.Subtotal) // الخصم ما يطلّع فاتورة بالسالب
	res.Final = res.Subtotal - res.Discount
	return res, nil
}

// ═══ محرك الكاميرات (منقول حرفياً من camera_cost_service.go القديم — شيت «حساب تكلفة التنفيذ») ═══

const CamNote = "في حالة هناك اختلاف بين البيانات المدخلة والعمل الفعلي يضاف أجور العمل الاضافية الى الفاتورة"

var (
	PlaceTypes  = []string{"منزل سكني", "محل تجاري", "مدرسة او شركة", "مصنع او معمل"}
	SystemTypes = []string{"ANLOGE", "IP"}
	placeMult   = map[string]float64{"منزل سكني": 1, "محل تجاري": 0.95, "مدرسة او شركة": 1.3, "مصنع او معمل": 1.4}
)

// أسعار الأعمال الإضافية (معادلة D18 بالشيت).
const (
	exScreenLarge = 15000
	exScreenSmall = 7500
	exRack        = 15000
	exBoard       = 7500
	exIPChange    = 15000
	exVipNetPerM  = 400
	exNetPerM     = 200
)

// cableTier شريحة السعر حسب طول الكيبل (معادلة J): أقل من 10 = 10000 … و50 فما فوق = 17000.
func cableTier(m float64) float64 {
	switch {
	case m <= 0:
		return 0
	case m < 10:
		return 10000
	case m < 20:
		return 12000
	case m < 30:
		return 13000
	case m < 40:
		return 14000
	case m < 50:
		return 15000
	default:
		return 17000
	}
}

func camera(in CamIn) (CamResult, error) {
	res := CamResult{Rows: []CamRowResult{}, Note: CamNote}
	pm, ok := placeMult[in.PlaceType]
	if !ok {
		return res, httpx.UserError{Msg: "اختار نوع المكان"}
	}
	sm := 0.0
	switch in.SystemType {
	case "ANLOGE":
		sm = 1
	case "IP":
		sm = 1.2
	default:
		return res, httpx.UserError{Msg: "اختار نوع المنظومة"}
	}
	if len(in.Rows) == 0 || len(in.Rows) > 200 {
		return res, httpx.UserError{Msg: "ضيف كاميرا وحدة على الأقل (لحد 200)"}
	}
	e := in.Extras
	for _, n := range []int{e.ScreenLarge43, e.ScreenSmall43, e.Rack, e.Board, e.IPCameraChange, e.VipInternetMeters, e.NormalInternetMeter} {
		if n < 0 || n > 10000 {
			return res, httpx.UserError{Msg: "أعداد الأعمال الإضافية لازم بين 0 و10000"}
		}
	}
	if e.Programming < 0 || e.Other < 0 || in.Discount < 0 {
		return res, httpx.UserError{Msg: "المبالغ ما تصير بالسالب"}
	}
	var cams float64
	for i, r := range in.Rows {
		if r.NormalCableMeters < 0 || r.VipCableMeters < 0 || r.NormalCableMeters > 5000 || r.VipCableMeters > 5000 {
			return res, httpx.UserError{Msg: "طول الكيبل لازم بين 0 و5000 متر"}
		}
		if r.NormalCableMeters <= 0 && r.VipCableMeters <= 0 {
			continue // صف فاضي — مثل الشيت يعطيه 0
		}
		base := cableTier(r.NormalCableMeters) + 1.2*cableTier(r.VipCableMeters)
		hm := 1.0
		if r.HeightAbove3m {
			hm = 1.1
		}
		total := base * pm * sm * hm
		cams += total
		res.CameraCount++
		res.Rows = append(res.Rows, CamRowResult{Index: i + 1, Base: int64(math.Round(base)), PlaceMult: pm, SystemMult: sm, HeightMult: hm, Total: int64(math.Round(total))})
	}
	res.Cameras = int64(math.Round(cams))
	res.Extras = int64(e.ScreenLarge43)*exScreenLarge + int64(e.ScreenSmall43)*exScreenSmall + int64(e.Rack)*exRack + int64(e.Board)*exBoard +
		int64(e.IPCameraChange)*exIPChange + int64(e.VipInternetMeters)*exVipNetPerM + int64(e.NormalInternetMeter)*exNetPerM + e.Programming + e.Other
	res.Discount = in.Discount
	res.Final = max(res.Cameras+res.Extras-in.Discount, 0) // الخصم ما يخلي الفاتورة بالسالب
	return res, nil
}
