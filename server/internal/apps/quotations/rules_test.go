package quotations

import "testing"

func TestRule_2_4_NetFormula(t *testing.T) {
	// المجموع 1,000,000 − خصم 10٪ = 900,000 + ضريبة 15٪ (135,000) = 1,035,000
	s, err := Totals([]int64{600000, 400000}, Discount{Kind: "pct", Value: 10}, 15)
	if err != nil || s.Subtotal != 1000000 || s.Discount != 100000 || s.Tax != 135000 || s.Total != 1035000 {
		t.Errorf("%+v %v", s, err)
	}
	s, _ = Totals([]int64{333}, Discount{}, 0)
	if s.Total != 333 || s.Tax != 0 {
		t.Errorf("بلا خصم وبلا ضريبة: %+v", s)
	}
}

func TestRule_2_3_DiscountAmountAndLimit(t *testing.T) {
	s, err := Totals([]int64{200000}, Discount{Kind: "amount", Value: 20000}, 0)
	if err != nil || s.DiscountPct != 10 || s.Total != 180000 {
		t.Fatalf("%+v %v", s, err)
	}
	if !NeedsApproval(s, 5) || NeedsApproval(s, 10) {
		t.Error("فوگ الحد = موافقة، وعلى الحد = يمشي")
	}
	if z, _ := Totals([]int64{1000}, Discount{}, 0); NeedsApproval(z, 0) {
		t.Error("بلا خصم ما يحتاج موافقة حتى لو الحد صفر")
	}
	for _, bad := range []Discount{{Kind: "pct", Value: 101}, {Kind: "pct", Value: -1}, {Kind: "amount", Value: 300000}, {Kind: "amount", Value: 10.5}, {Kind: "x", Value: 1}, {Value: 5}} {
		if _, err := Totals([]int64{200000}, bad, 0); err == nil {
			t.Errorf("لازم يرفض %+v", bad)
		}
	}
	if _, err := Totals([]int64{-1}, Discount{}, 0); err == nil {
		t.Error("بند بالسالب")
	}
}

func TestRule_2_5_AmountInWords(t *testing.T) {
	for n, want := range map[int64]string{
		0:          "صفر",
		15:         "خمسة عشر",
		21:         "واحد وعشرون",
		100:        "مائة",
		1500:       "ألف وخمسمائة",
		2000:       "ألفان",
		25000:      "خمسة وعشرون ألف",
		7000:       "سبعة آلاف",
		350000:     "ثلاثمائة وخمسون ألف",
		1000000:    "مليون",
		3000000:    "ثلاثة ملايين",
		1250750:    "مليون ومائتان وخمسون ألف وسبعمائة وخمسون",
		2000000000: "ملياران",
	} {
		if got := Words(n); got != want {
			t.Errorf("%d: %q (المتوقع %q)", n, got, want)
		}
	}
}

// مراجعة 12-04 (ثانية): مبالغ خيالية ما تلف (فيض) وما تطيّح الحروف.
func TestRule_2_4_NoOverflow(t *testing.T) {
	if _, err := Totals([]int64{9223372036854774784, 9223372036854774784, 3048}, Discount{}, 0); err == nil {
		t.Error("TestRule_2_4_NoOverflow: المجموع لف وانقبل")
	}
	if _, err := Totals([]int64{MaxAmount}, Discount{}, 0); err != nil {
		t.Errorf("الحد نفسه ينقبل: %v", err)
	}
	if w := Words(1_000_000_000_000); w != "1000000000000" {
		t.Errorf("TestRule_2_5_WordsBeyondLimit: %q", w)
	}
}

// مراجعة الهجوم L9: 10.0049٪ فوگ حد 10٪ — يحتاج موافقة (النسبة المدوّرة چانت 10 فتعبر).
func TestFix_L9_DiscountLimitExact(t *testing.T) {
	s, err := Totals([]int64{1_000_000_000}, Discount{Kind: "amount", Value: 100_049_000}, 0)
	if err != nil || !NeedsApproval(s, 10) {
		t.Errorf("TestFix_L9 مبلغ: %v %v", s, err)
	}
	s, _ = Totals([]int64{1_000_000_000}, Discount{Kind: "pct", Value: 10.004}, 0)
	if !NeedsApproval(s, 10) {
		t.Errorf("TestFix_L9 نسبة: %v", s)
	}
	s, _ = Totals([]int64{1_000_000_000}, Discount{Kind: "amount", Value: 100_000_000}, 0)
	if NeedsApproval(s, 10) {
		t.Error("TestFix_L9: على الحد بالضبط ما يحتاج")
	}
}
