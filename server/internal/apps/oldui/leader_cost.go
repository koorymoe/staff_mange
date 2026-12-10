package oldui

import (
	"errors"
	"math"
)

// ═══ كلفة تنفيذ الليدر (نفس معادلة القديم — شيت الاكسل) ═══
//
// قرار دازاي 12-10: الشاشة تبقى مثل ما يعرفها الليدر، فالمعادلة نفسها (الارتفاع، التسليك بالعدد أو بطول الكيبل،
// الحد الأدنى لكل منظومة، والتقريب للألف). الفرق الوحيد: أسعار التركيب والبرمجة من بنود خدمات v2 (السعر الساري)،
// ومعاملات التسليك من أرشيف أسعار القديم. الناتج «إفادة» — الحكم للمحاسب بتدقيق v2.

type costItem struct {
	SystemName         string  `json:"systemName"`
	ItemName           string  `json:"itemName"`
	Count              int     `json:"count"`
	UnitPrice          float64 `json:"unitPrice,omitempty"`
	HeightMeters       int     `json:"heightMeters"`
	WiringItemName     string  `json:"wiringItemName,omitempty"`
	WiringHeightMeters int     `json:"wiringHeightMeters,omitempty"`
	CableLengthMeters  int     `json:"cableLengthMeters,omitempty"`
	ProgrammingItem    string  `json:"programmingItem,omitempty"`
	Notes              string  `json:"notes,omitempty"`
}

type catalogRow struct {
	ID         string  `json:"id"`
	SystemName string  `json:"systemName"`
	ItemName   string  `json:"itemName"`
	Category   string  `json:"category"`
	Value      float64 `json:"value"`
	CreatedAt  string  `json:"createdAt"`
}

type costLine struct {
	SystemName          string  `json:"systemName"`
	ItemName            string  `json:"itemName"`
	Count               int     `json:"count"`
	UnitInstallPrice    float64 `json:"unitInstallPrice"`
	HeightMeters        int     `json:"heightMeters"`
	HeightMultiplier    float64 `json:"heightMultiplier"`
	InstallTotal        float64 `json:"installTotal"`
	WiringItemName      string  `json:"wiringItemName"`
	WiringMultiplier    float64 `json:"wiringMultiplier"`
	WiringHeightMeters  int     `json:"wiringHeightMeters"`
	WiringHeightWeight  float64 `json:"wiringHeightWeight"`
	CableLengthMeters   int     `json:"cableLengthMeters"`
	WiringPricePerMeter float64 `json:"wiringPricePerMeter"`
	WiringByDeviceCount float64 `json:"wiringByDeviceCount"`
	WiringByCableLength float64 `json:"wiringByCableLength"`
	WiringBasis         string  `json:"wiringBasis"`
	WiringTotal         float64 `json:"wiringTotal"`
	ProgrammingItem     string  `json:"programmingItem"`
	ProgrammingTotal    float64 `json:"programmingTotal"`
	LineTotal           float64 `json:"lineTotal"`
}

type costMinimum struct {
	SystemName              string  `json:"systemName"`
	DeviceCount             int     `json:"deviceCount"`
	InstallWiringCalculated float64 `json:"installWiringCalculated"`
	InstallMinimumPerDevice float64 `json:"installMinimumPerDevice"`
	InstallMinimumTotal     float64 `json:"installMinimumTotal"`
	InstallApplied          float64 `json:"installApplied"`
	InstallFloorUsed        bool    `json:"installFloorUsed"`
	ProgrammingCount        int     `json:"programmingCount"`
	ProgrammingCalculated   float64 `json:"programmingCalculated"`
	ProgrammingMinimum      float64 `json:"programmingMinimum"`
	ProgrammingApplied      float64 `json:"programmingApplied"`
	ProgrammingFloorUsed    bool    `json:"programmingFloorUsed"`
}

type costResult struct {
	ExecutionCost    int64         `json:"executionCost"`
	TotalDeviceCount int           `json:"totalDeviceCount"`
	Breakdown        []costLine    `json:"breakdown"`
	SystemMinimums   []costMinimum `json:"systemMinimums"`
}

func heightWeight(h int) float64 {
	switch {
	case h <= 4:
		return 1
	case h == 5:
		return 1.15
	case h == 6:
		return 1.3
	case h == 7:
		return 1.5
	case h == 8:
		return 1.7
	default:
		return 2
	}
}

func wiringHeight(h int) float64 {
	if h >= 5 {
		return 2
	}
	return 1
}

func installMinPerDevice(n int) float64 {
	switch {
	case n <= 0:
		return 0
	case n <= 4:
		return 14000
	case n <= 8:
		return 12500
	case n <= 16:
		return 11500
	default:
		return 10000
	}
}

func programmingMin(n int) float64 {
	switch {
	case n <= 0:
		return 0
	case n == 1:
		return 13500
	case n == 2:
		return 24500
	case n == 3:
		return 32500
	default:
		return 35000
	}
}

// سعر التسليك للجهاز حسب العدد الكلي (0..80، فوگها = 80)
func deviceWiring(n int) float64 {
	switch {
	case n < 0:
		n = 0
	case n > 80:
		n = 80
	}
	switch {
	case n <= 20:
		return 10000 + 200*float64(n)
	case n <= 39:
		return 17750 + 250*float64(n-21)
	default:
		return 25000 + 1000*float64(n-40)
	}
}

var cableTable = []float64{0, 1000, 1000, 1000, 1000, 800, 800, 800, 800, 800, 800,
	750, 745, 745, 737, 735, 700, 705, 700, 695, 692, 690, 690, 690, 690, 690, 690, 690, 690, 690}

func cablePerMeter(m int) float64 {
	switch {
	case m <= 0:
		return 0
	case m >= 30:
		return 710
	default:
		return cableTable[m]
	}
}

func findCat(cat []catalogRow, category, system, item string) (float64, bool) {
	for _, r := range cat {
		if r.Category == category && r.SystemName == system && r.ItemName == item {
			return r.Value, true
		}
	}
	return 0, false
}

func executionCost(items []costItem, cat []catalogRow) (costResult, error) {
	out := costResult{Breakdown: []costLine{}, SystemMinimums: []costMinimum{}}
	if len(items) == 0 {
		return out, errors.New("أضف بند تنفيذ واحد على الأقل")
	}
	for _, it := range items {
		if it.Count < 0 || it.Count > 10000 || it.CableLengthMeters < 0 || it.HeightMeters < 0 || it.WiringHeightMeters < 0 {
			return out, errors.New("عدد أو طول أو ارتفاع غلط ببند «" + it.ItemName + "»")
		}
		out.TotalDeviceCount += it.Count
	}
	type agg struct {
		install, prog      float64
		devices, progCount int
	}
	aggs := map[string]*agg{}
	order := []string{}
	perDevice := deviceWiring(out.TotalDeviceCount)
	for _, it := range items {
		if it.Count == 0 {
			continue
		}
		a := aggs[it.SystemName]
		if a == nil {
			a = &agg{}
			aggs[it.SystemName] = a
			order = append(order, it.SystemName)
		}
		n := float64(it.Count)
		base, _ := findCat(cat, "install", it.SystemName, it.ItemName)
		hw := heightWeight(it.HeightMeters)
		inst := base * n * hw
		if it.WiringItemName != "" {
			inst = 0 // بند تسليك: التركيب ما ينحسب (مثل القديم)
		}
		if base > 0 {
			a.devices += it.Count
		}
		a.install += inst
		l := costLine{SystemName: it.SystemName, ItemName: it.ItemName, Count: it.Count, UnitInstallPrice: base, HeightMeters: it.HeightMeters, HeightMultiplier: hw, InstallTotal: inst}
		if it.WiringItemName != "" {
			mult, ok := findCat(cat, "wiring", it.SystemName, it.WiringItemName)
			if !ok {
				mult = 1
			}
			whw := wiringHeight(it.WiringHeightMeters)
			ppm := cablePerMeter(it.CableLengthMeters)
			byLen := ppm * float64(it.CableLengthMeters) * mult * whw
			w := math.Max(perDevice, byLen) * n
			a.install += w
			l.WiringItemName, l.WiringMultiplier, l.WiringHeightMeters, l.WiringHeightWeight = it.WiringItemName, mult, it.WiringHeightMeters, whw
			l.CableLengthMeters, l.WiringPricePerMeter, l.WiringByDeviceCount, l.WiringByCableLength, l.WiringTotal = it.CableLengthMeters, ppm, perDevice*n, byLen*n, w
			l.WiringBasis = "العدد الكلي للأجهزة"
			if byLen*n >= perDevice*n {
				l.WiringBasis = "طول الكيبل"
			}
		}
		if it.ProgrammingItem != "" {
			p, _ := findCat(cat, "programming", it.SystemName, it.ProgrammingItem)
			a.prog += p
			if p > 0 {
				a.progCount++
			}
			l.ProgrammingItem, l.ProgrammingTotal = it.ProgrammingItem, p
		}
		l.LineTotal = l.InstallTotal + l.WiringTotal + l.ProgrammingTotal
		out.Breakdown = append(out.Breakdown, l)
	}
	var sum float64
	for _, name := range order {
		a := aggs[name]
		pd := installMinPerDevice(a.devices)
		floor := pd * float64(a.devices)
		pf := programmingMin(a.progCount)
		ig, pg := math.Max(a.install, floor), math.Max(a.prog, pf)
		sum += ig + pg
		out.SystemMinimums = append(out.SystemMinimums, costMinimum{SystemName: name, DeviceCount: a.devices, InstallWiringCalculated: a.install,
			InstallMinimumPerDevice: pd, InstallMinimumTotal: floor, InstallApplied: ig, InstallFloorUsed: floor > a.install,
			ProgrammingCount: a.progCount, ProgrammingCalculated: a.prog, ProgrammingMinimum: pf, ProgrammingApplied: pg, ProgrammingFloorUsed: pf > a.prog})
	}
	out.ExecutionCost = int64(math.Ceil(sum/1000) * 1000)
	return out, nil
}
