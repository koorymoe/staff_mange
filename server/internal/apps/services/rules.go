package services

import (
	"errors"
	"math"
)

// ═══ حساب السعر (قواعد الخدمات ٣.١) — بلا قاعدة، كل نمط إله اختبار باسمه ═══

const (
	ModeFixed   = "fixed"    // مبلغ ثابت مهما كانت الكمية
	ModePerUnit = "per_unit" // الكمية × سعر الوحدة
	ModeTiers   = "tiers"    // شرائح: كل شريحة من الكمية بسعرها (مثل الكهرباء)
	ModeSteps   = "steps"    // درجات: الكمية توقع بدرجة، والدرجة إلها مبلغ كامل
	// دازاي 12-03 (من الشبكات بالقديم):
	ModeBaseExtra = "base_extra" // مقطوع + زيادة: مبلغ كامل لحد الكمية المشمولة (حتى لو أقل)، وكل وحدة فوگها بسعر
	ModeVolume    = "volume"     // سعر الوحدة حسب الكمية: كل الكمية بسعر الشريحة اللي توقع بيها
)

// Band شريحة أو درجة. UpTo = 0 = بلا حد (آخر وحدة).
type Band struct {
	UpTo   float64 `json:"upTo"`
	Amount int64   `json:"amount"` // الشرائح: سعر الوحدة بالشريحة · الدرجات: مبلغ الدرجة كامل
}

// Params سعر بند بنمطه.
type Params struct {
	Amount   int64   `json:"amount,omitempty"`   // ثابت: المبلغ · بالوحدة: سعر الوحدة
	Bands    []Band  `json:"bands,omitempty"`    // الشرائح والدرجات (بالترتيب، وآخرها بلا حد)
	MinTotal int64   `json:"minTotal,omitempty"` // أقل سعر للبند
	Included float64 `json:"included,omitempty"` // مقطوع + زيادة: الكمية المشمولة بالمبلغ
	Extra    int64   `json:"extra,omitempty"`    // مقطوع + زيادة: سعر الوحدة فوگ المشمولة
}

// Validate البند مكتوب صح لنمطه.
func (p Params) Validate(mode string) error {
	if p.Amount < 0 || p.MinTotal < 0 || p.Extra < 0 || p.Included < 0 {
		return errors.New("المبالغ ما تكون بالسالب")
	}
	if mode != ModeBaseExtra && (p.Included != 0 || p.Extra != 0) {
		return errors.New("الكمية المشمولة وسعر الزيادة لنمط «مقطوع + زيادة» بس")
	}
	switch mode {
	case ModeFixed, ModePerUnit, ModeBaseExtra:
		if p.Amount <= 0 {
			return errors.New("اكتب المبلغ")
		}
		if len(p.Bands) > 0 {
			return errors.New("هالنمط بلا شرائح")
		}
		if mode == ModeBaseExtra && (p.Included <= 0 || p.Extra <= 0) {
			return errors.New("اكتب الكمية المشمولة وسعر الوحدة الزايدة")
		}
	case ModeTiers, ModeSteps, ModeVolume:
		if len(p.Bands) < 1 || len(p.Bands) > 20 {
			return errors.New("الشرائح/الدرجات من 1 لـ20")
		}
		prev := 0.0
		for i, b := range p.Bands {
			last := i == len(p.Bands)-1
			if b.Amount < 0 {
				return errors.New("مبلغ الشريحة بالسالب")
			}
			if last {
				if b.UpTo != 0 {
					return errors.New("آخر شريحة لازم «بلا حد»")
				}
				continue
			}
			if b.UpTo <= prev {
				return errors.New("حدود الشرائح لازم تصعد")
			}
			prev = b.UpTo
		}
	default:
		return errors.New("النمط مو معروف")
	}
	return nil
}

// حدود معقولة — بلا فيض بالضرب والجمع.
const (
	MaxQty   = 1_000_000
	MaxTotal = 999_999_999_999
)

// Total مبلغ البند لكمية qty (دينار كامل).
func Total(mode string, p Params, qty float64) (int64, error) {
	if qty <= 0 || math.IsNaN(qty) || math.IsInf(qty, 0) {
		return 0, errors.New("الكمية لازم أكبر من صفر")
	}
	// مراجعة 12-04 (ثانية): كمية خيالية چانت تفيض وترجع سعر صفر، والصغيرة جداً تخلي البند ببلاش
	if qty < 0.01 || qty > MaxQty {
		return 0, errors.New("الكمية من 0.01 لحد مليون")
	}
	var t float64
	switch mode {
	case ModeFixed:
		t = float64(p.Amount)
	case ModePerUnit:
		t = qty * float64(p.Amount)
	case ModeTiers:
		from := 0.0
		for _, b := range p.Bands {
			to := b.UpTo
			if to == 0 || to > qty {
				to = qty
			}
			if to > from {
				t += (to - from) * float64(b.Amount)
			}
			if b.UpTo == 0 || b.UpTo >= qty {
				break
			}
			from = b.UpTo
		}
	case ModeSteps:
		for _, b := range p.Bands {
			if b.UpTo == 0 || qty <= b.UpTo {
				t = float64(b.Amount)
				break
			}
		}
	case ModeBaseExtra:
		t = float64(p.Amount)
		if qty > p.Included {
			t += (qty - p.Included) * float64(p.Extra)
		}
	case ModeVolume:
		for _, b := range p.Bands {
			if b.UpTo == 0 || qty <= b.UpTo {
				t = qty * float64(b.Amount)
				break
			}
		}
	default:
		return 0, errors.New("النمط مو معروف")
	}
	if t > MaxTotal {
		return 0, errors.New("مبلغ البند أكثر من 999 مليار — تأكد من الكمية")
	}
	total := int64(math.Round(t))
	if total < p.MinTotal {
		total = p.MinTotal
	}
	return total, nil
}
