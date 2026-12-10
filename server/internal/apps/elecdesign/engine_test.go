package elecdesign

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

func home() Inputs {
	return Inputs{Loads: LoadsIn{Items: []Appliance{
		{Name: "سبلت 1.5 طن", Watts: 1400, Qty: 2, DayHours: 6, NightHours: 4, Surge: 3},
		{Name: "ثلاجة", Watts: 200, Qty: 1, DayHours: 12, NightHours: 12, Surge: 3},
		{Name: "إنارة LED", Watts: 20, Qty: 15, NightHours: 6, Surge: 1},
		{Name: "تلفزيون", Watts: 150, Qty: 1, DayHours: 4, NightHours: 4},
		{Name: "غسالة", Watts: 500, Qty: 1, DayHours: 1, Surge: 2},
		{Name: "ماطور ماء", Watts: 750, Qty: 1, DayHours: 0.5, Surge: 3},
	}}}
}

func TestEngineHome(t *testing.T) {
	r := Compute(home(), nil)
	if len(r.Sections) != 8 {
		t.Fatalf("الأقسام %d", len(r.Sections))
	}
	for i, s := range r.Sections {
		if s.Key != SectionKeys[i].Key {
			t.Errorf("الترتيب %d: %s", i, s.Key)
		}
	}
	// الأحمال: الموصول 2800+200+300+150+500+750 = 4700
	if v := fv(r, "loads.connectedW"); v != 4700 {
		t.Errorf("connected %v", v)
	}
	if v := fv(r, "loads.peakW"); v != 3760 {
		t.Errorf("peak %v", v)
	}
	// ليل: 2800×4 + 200×12 + 300×6 + 150×4 = 11200+2400+1800+600 = 16000
	if v := fv(r, "loads.nightWh"); v != 16000 {
		t.Errorf("night %v", v)
	}
	// السلسلة ما تعبر الحد بالبرد
	if s, voc := fv(r, "pv.series"), fv(r, "pv.vocCold"); s*voc > 500 {
		t.Errorf("series %v × %v", s, voc)
	}
	// قضيب واحد 2.4m Ø16 بتربة 50 Ω·m ≈ 50/(2π·2.4)·(ln(1200)−1) ≈ 20.2 Ω
	if v := fv(r, "earthing.r1"); math.Abs(v-20.2) > 0.3 {
		t.Errorf("r1 %v", v)
	}
	if os.Getenv("DUMP") != "" {
		b, _ := json.MarshalIndent(r.Sections, "", " ")
		os.WriteFile("/tmp/elec.json", b, 0o644)
		b, _ = json.MarshalIndent(Suggest(home(), nil, r), "", " ")
		os.WriteFile("/tmp/sug.json", b, 0o644)
	}
}

func TestManualWins(t *testing.T) {
	r := Compute(home(), Overrides{"pv.panels": 30, "inverters.units": 3})
	v, _ := get(r, "pv.panels")
	if v.Final != 30 || !v.Manual {
		t.Errorf("اليدوي ما غلب: %+v", v)
	}
	if fv(r, "inverters.totalKW") != 18 {
		t.Errorf("الإنفرتر ما بنى على اليدوي: %v", fv(r, "inverters.totalKW"))
	}
}

func TestCopilotSeriesOver(t *testing.T) {
	r := Compute(home(), Overrides{"pv.series": 14})
	found := false
	for _, s := range Suggest(home(), Overrides{"pv.series": 14}, r) {
		if s.Code == "series_over" && s.Apply["pv.series"] <= fv(r, "pv.maxSeries") {
			found = true
		}
	}
	if !found || dangers(r, "pv") == 0 {
		t.Error("المساعد ما نبّه على جهد السلسلة")
	}
}

func TestSolarCalcOldFormula(t *testing.T) {
	out, err := SolarCalc(SolarIn{MonthlyKWh: 500}, SolarParams{})
	if err != nil {
		t.Fatal(err)
	}
	// القديم: 500/30 = 16.67 ← ceil(16.67/4.5) = 4 kW ← ceil(4000/550) = 8 لوح ← ceil(4000/48/0.8) = 105 Ah
	if out.KW != 4 || out.Panels != 8 || out.Ah != 105 {
		t.Errorf("%+v", out)
	}
	if out.SugIron != 280000 || out.SugProg != 180000 || out.SugInst != 240000 {
		t.Errorf("الاقتراح %+v", out)
	}
	// يدوي: ساعات شمس 5 ولوح 600
	out, _ = SolarCalc(SolarIn{MonthlyKWh: 500, Params: SolarParams{SunHours: 5, PanelW: 600}, Capacity: "40A"}, SolarParams{})
	if out.KW != 4 || out.Panels != 7 || out.CapUnit != "amp" || out.SugProg != 40*60000 {
		t.Errorf("اليدوي %+v", out)
	}
	if _, err := SolarCalc(SolarIn{MonthlyKWh: 500, Discount: 999999999}, SolarParams{}); err == nil {
		t.Error("خصم أكبر من المجموع (صفر) لازم ينرفض")
	}
}
