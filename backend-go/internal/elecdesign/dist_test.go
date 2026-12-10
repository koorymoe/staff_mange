package elecdesign

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func homeLoads() []Appliance {
	return []Appliance{
		{Name: "مكيف 2 طن", Watts: 1800, Qty: 2, DayHours: 8, NightHours: 4, Surge: 3},
		{Name: "ثلاجة", Watts: 250, Qty: 1, DayHours: 12, NightHours: 12, Surge: 3},
		{Name: "إنارة", Watts: 15, Qty: 20, DayHours: 2, NightHours: 6, Surge: 1},
		{Name: "سخان ماء", Watts: 2000, Qty: 1, DayHours: 1, NightHours: 1, Surge: 1},
		{Name: "مآخذ عامة", Watts: 300, Qty: 6, DayHours: 4, NightHours: 2, Surge: 1},
	}
}

func section(r Result, key string) Section {
	for _, s := range r.Sections {
		if s.Key == key {
			return s
		}
	}
	return Section{}
}

// الثقيل دائرة لكل جهاز، والإنارة 10A بلا تسرب، والمجاميع ما تعبر 16A.
func TestCircuitsFromLoads(t *testing.T) {
	cs := Circuits(homeLoads())
	heavy, light := 0, 0
	for _, c := range cs {
		switch c.Kind {
		case "heavy":
			heavy++
			if c.MCB < 16 || !c.RCD {
				t.Fatalf("الثقيل: %+v", c)
			}
		case "light":
			light++
			if c.MCB != 10 || c.RCD || c.Area != 1.5 {
				t.Fatalf("الإنارة: %+v", c)
			}
		default:
			if c.MCB > 20 {
				t.Fatalf("مجموعة أكبر من 20A: %+v", c)
			}
		}
	}
	if heavy != 3 || light != 1 {
		t.Fatalf("heavy=%d light=%d %+v", heavy, light, cs)
	}
}

// ثلاث فاز: الدوائر تتوزع والتوازن ينحسب؛ مرحلتين: فرعيات ويا تغذية.
func TestDistBoard(t *testing.T) {
	in := Defaults()
	in.Loads.Items = homeLoads()
	in.Loads.Phases = 3
	in.Dist.Phases = 3
	in.Dist.Levels = 2
	in.Dist.SubBoards = 2
	r := Compute(in, nil)
	s := section(r, "ats")
	if s.Title != "بورد الكهرباء (لوحة التوزيع)" {
		t.Fatalf("العنوان: %s", s.Title)
	}
	boards := s.Extra.(map[string]any)["boards"].([]BoardRow)
	if len(boards) != 3 || boards[1].Feeder == 0 || boards[1].Area == 0 {
		t.Fatalf("البوردات: %+v", boards)
	}
	if fv(r, "ats.mainBreaker") < 32 || fv(r, "ats.imbalance") > 60 {
		t.Fatalf("الرئيسي %v التوازن %v", fv(r, "ats.mainBreaker"), fv(r, "ats.imbalance"))
	}
	// اليدوي يغلب
	r = Compute(in, Overrides{"ats.mainBreaker": 100})
	if fv(r, "ats.busbar") != 100 {
		t.Fatalf("البسبار يتبع القاطع اليدوي: %v", fv(r, "ats.busbar"))
	}
}

// الهدف 1 Ω: يلگه بأقل أمتار قضبان، والمقاومة تحت الهدف.
func TestEarthingOneOhm(t *testing.T) {
	r := Compute(Defaults(), nil)
	res := fv(r, "earthing.resistance")
	if res > 1 || math.IsNaN(res) {
		t.Fatalf("المقاومة %v", res)
	}
	if fv(r, "earthing.rods")*fv(r, "earthing.sections") > 60 {
		t.Fatalf("قضبان هواية: %v × %v", fv(r, "earthing.rods"), fv(r, "earthing.sections"))
	}
}

func TestFillNullLists(t *testing.T) {
	var in Inputs
	if err := json.Unmarshal([]byte(`{"loads":{"items":null},"cables":{"runs":null}}`), &in); err != nil {
		t.Fatal(err)
	}
	in.Fill()
	b, _ := json.Marshal(in)
	if strings.Contains(string(b), `"items":null`) || strings.Contains(string(b), `"runs":null`) {
		t.Fatalf("null list survived: %s", b)
	}
}
