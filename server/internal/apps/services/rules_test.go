package services

import "testing"

func TestRule_3_1_Fixed(t *testing.T) {
	if v, _ := Total(ModeFixed, Params{Amount: 50000}, 7); v != 50000 {
		t.Errorf("ثابت مهما الكمية: %d", v)
	}
}

func TestRule_3_1_PerUnitWithMinimum(t *testing.T) {
	p := Params{Amount: 1500, MinTotal: 20000}
	if v, _ := Total(ModePerUnit, p, 30); v != 45000 {
		t.Errorf("30 متر × 1500: %d", v)
	}
	if v, _ := Total(ModePerUnit, p, 5); v != 20000 {
		t.Errorf("أقل سعر: %d", v)
	}
	if v, _ := Total(ModePerUnit, Params{Amount: 1000}, 2.5); v != 2500 {
		t.Errorf("كمية بكسر: %d", v)
	}
}

func TestRule_3_1_TiersAreGraduated(t *testing.T) {
	// أول 10 بـ1000، من 10 لـ50 بـ800، والباقي بـ600
	p := Params{Bands: []Band{{UpTo: 10, Amount: 1000}, {UpTo: 50, Amount: 800}, {Amount: 600}}}
	for qty, want := range map[float64]int64{5: 5000, 10: 10000, 30: 10000 + 20*800, 50: 10000 + 40*800, 70: 10000 + 32000 + 20*600} {
		if v, _ := Total(ModeTiers, p, qty); v != want {
			t.Errorf("شرائح %v: %d (المتوقع %d)", qty, v, want)
		}
	}
}

func TestRule_3_1_StepsAreFlatPerBracket(t *testing.T) {
	// لحد 5 أجهزة 100 ألف، لحد 20 جهاز 300 ألف، أكثر 500 ألف
	p := Params{Bands: []Band{{UpTo: 5, Amount: 100000}, {UpTo: 20, Amount: 300000}, {Amount: 500000}}}
	for qty, want := range map[float64]int64{1: 100000, 5: 100000, 6: 300000, 20: 300000, 21: 500000, 999: 500000} {
		if v, _ := Total(ModeSteps, p, qty); v != want {
			t.Errorf("درجات %v: %d (المتوقع %d)", qty, v, want)
		}
	}
}

func TestRule_3_1_Validation(t *testing.T) {
	bad := map[string]struct {
		mode string
		p    Params
	}{
		"ثابت بلا مبلغ":     {ModeFixed, Params{}},
		"بالوحدة ويا شرائح": {ModePerUnit, Params{Amount: 1, Bands: []Band{{Amount: 1}}}},
		"شرائح بلا شرائح":   {ModeTiers, Params{}},
		"آخر شريحة إلها حد": {ModeTiers, Params{Bands: []Band{{UpTo: 10, Amount: 1}}}},
		"حدود نازلة":        {ModeSteps, Params{Bands: []Band{{UpTo: 10, Amount: 1}, {UpTo: 5, Amount: 2}, {Amount: 3}}}},
		"نمط مو معروف":      {"magic", Params{Amount: 1}},
		"مبلغ بالسالب":      {ModeFixed, Params{Amount: -5}},
	}
	for why, c := range bad {
		if c.p.Validate(c.mode) == nil {
			t.Errorf("انقبل: %s", why)
		}
	}
	if (Params{Bands: []Band{{UpTo: 10, Amount: 1}, {Amount: 2}}}).Validate(ModeTiers) != nil {
		t.Error("شرائح صحيحة انرفضت")
	}
	if _, err := Total(ModePerUnit, Params{Amount: 1}, 0); err == nil {
		t.Error("كمية صفر")
	}
}

func TestRule_3_1_BaseExtra(t *testing.T) {
	// «لحد 20 متر 12 ألف، وكل متر زيادة 1400» — المقطوع كامل حتى لو الشغلة أقل
	p := Params{Amount: 12000, Included: 20, Extra: 1400}
	for qty, want := range map[float64]int64{5: 12000, 20: 12000, 21: 13400, 30: 12000 + 10*1400} {
		if v, _ := Total(ModeBaseExtra, p, qty); v != want {
			t.Errorf("مقطوع + زيادة %v: %d (المتوقع %d)", qty, v, want)
		}
	}
	for _, bad := range []Params{{Amount: 12000}, {Amount: 12000, Included: 20}, {Included: 20, Extra: 1400}, {Amount: 1, Included: 1, Extra: 1, Bands: []Band{{Amount: 1}}}} {
		if bad.Validate(ModeBaseExtra) == nil {
			t.Errorf("لازم يرفض %+v", bad)
		}
	}
	if (Params{Amount: 1, Extra: 5}).Validate(ModeFixed) == nil {
		t.Error("سعر الزيادة بنمط ثاني لازم ينرفض")
	}
}

func TestRule_3_1_VolumeWholeQtyAtBandPrice(t *testing.T) {
	// لحد 8 نقاط 5000 للنقطة، لحد 20 بـ4500، وأكثر بـ4000 — كل الكمية بسعر شريحتها
	p := Params{Bands: []Band{{UpTo: 8, Amount: 5000}, {UpTo: 20, Amount: 4500}, {Amount: 4000}}}
	if err := p.Validate(ModeVolume); err != nil {
		t.Fatal(err)
	}
	for qty, want := range map[float64]int64{3: 15000, 8: 40000, 9: 9 * 4500, 20: 20 * 4500, 25: 25 * 4000} {
		if v, _ := Total(ModeVolume, p, qty); v != want {
			t.Errorf("حسب الكمية %v: %d (المتوقع %d)", qty, v, want)
		}
	}
}

// مراجعة 12-04 (ثانية): كمية خيالية أو صغيرة جداً ما ترجع سعر صفر.
func TestRule_3_1_QtyBounds(t *testing.T) {
	p := Params{Amount: 25000}
	for _, q := range []float64{1e15, 1e-9, MaxQty + 1} {
		if v, err := Total(ModePerUnit, p, q); err == nil {
			t.Errorf("TestRule_3_1_QtyBounds: الكمية %v انقبلت بسعر %d", q, v)
		}
	}
	if v, err := Total(ModePerUnit, p, 2); err != nil || v != 50000 {
		t.Errorf("الطبيعي: %d %v", v, err)
	}
	if _, err := Total(ModePerUnit, Params{Amount: 9_000_000_000_000}, 1000); err == nil {
		t.Error("TestRule_3_1_LineCap: بند أكثر من 999 مليار انقبل")
	}
}
