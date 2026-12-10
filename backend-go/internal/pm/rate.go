package pm

import "math"

// ═══ 🧮 تحليل سعر البند ═══
//
// كلفة السطر لوحدة البند = الكمية لكل وحدة × السعر × (1 + الهدر%).
// المباشر = مجموع السطور. الكلفة = المباشر × (1 + غير المباشر%).
// السعر = الكلفة × (1 + الربح%). كلها بالدينار الكامل (تقريب لأقرب دينار).
// الحساب يقترح بس: البند ياخذ الرقم لمن أحد يضغط «طبّق»، والرقم اليدوي يبقى ممكن.

type RateLine struct {
	Kind       string
	QtyPerUnit float64
	Rate       float64
	WastePct   float64
}

type RateCalc struct {
	ByKind map[string]float64 `json:"byKind"`
	Direct float64            `json:"direct"`
	Cost   float64            `json:"cost"`
	Price  float64            `json:"price"`
}

func Rate(lines []RateLine, overheadPct, profitPct float64) RateCalc {
	c := RateCalc{ByKind: map[string]float64{}}
	for _, l := range lines {
		v := l.QtyPerUnit * l.Rate * (1 + l.WastePct/100)
		c.ByKind[l.Kind] += v
		c.Direct += v
	}
	for k, v := range c.ByKind {
		c.ByKind[k] = math.Round(v)
	}
	c.Cost = math.Round(c.Direct * (1 + overheadPct/100))
	c.Price = math.Round(c.Cost * (1 + profitPct/100))
	c.Direct = math.Round(c.Direct)
	return c
}
