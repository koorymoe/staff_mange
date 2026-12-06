package quotations

import (
	"errors"
	"math"
	"strconv"
	"strings"
)

// ═══ حساب العرض (قواعد العروض ٢.٣–٢.٥) — بلا قاعدة، وكل قاعدة إلها اختبار باسمها ═══

// Discount خصم على العرض كله: نسبة (pct) أو مبلغ (amount).
type Discount struct {
	Kind  string  `json:"kind"` // "" · pct · amount
	Value float64 `json:"value"`
}

type Sums struct {
	Subtotal    int64   `json:"subtotal"`
	Discount    int64   `json:"discount"`
	DiscountPct float64 `json:"discountPct"` // نسبته الفعلية من المجموع (للمقارنة ويا الحد)
	TaxPct      float64 `json:"taxPct"`
	Tax         int64   `json:"tax"`
	Total       int64   `json:"total"`
}

// Totals الصافي = المجموع − الخصم + (المجموع − الخصم) × الضريبة. كله دينار كامل.
func Totals(lines []int64, d Discount, taxPct float64) (Sums, error) {
	var s Sums
	for _, l := range lines {
		if l < 0 {
			return s, errors.New("مبلغ بند بالسالب")
		}
		if l > MaxAmount || s.Subtotal > MaxAmount-l { // مراجعة 12-04 (ثانية): بلا فيض (چان يلف ويطلع مجموع صغير)
			return s, errors.New("المجموع أكثر من 999 مليار — تأكد من الأرقام")
		}
		s.Subtotal += l
	}
	if taxPct < 0 || taxPct > 100 || math.IsNaN(taxPct) {
		return s, errors.New("الضريبة من 0 لـ100٪")
	}
	switch d.Kind {
	case "":
		if d.Value != 0 {
			return s, errors.New("اختار نوع الخصم")
		}
	case "pct":
		if d.Value < 0 || d.Value > 100 {
			return s, errors.New("الخصم بين 0 و100٪")
		}
		s.Discount = int64(math.Round(float64(s.Subtotal) * d.Value / 100))
	case "amount":
		if d.Value < 0 || d.Value != math.Trunc(d.Value) {
			return s, errors.New("مبلغ الخصم دينار كامل وما يكون بالسالب")
		}
		if int64(d.Value) > s.Subtotal {
			return s, errors.New("الخصم أكبر من المجموع")
		}
		s.Discount = int64(d.Value)
	default:
		return s, errors.New("نوع الخصم: نسبة أو مبلغ")
	}
	if s.Subtotal > 0 {
		s.DiscountPct = math.Round(float64(s.Discount)/float64(s.Subtotal)*10000) / 100
	}
	taxable := s.Subtotal - s.Discount
	s.TaxPct = taxPct
	s.Tax = int64(math.Round(float64(taxable) * taxPct / 100))
	s.Total = taxable + s.Tax
	return s, nil
}

// NeedsApproval (٢.٣) الخصم فوگ الحد يحتاج موافقة — مقارنة بالأرقام الصحيحة (مراجعة الهجوم L9:
// النسبة المدوّرة چانت تعبّر خصم فوگ الحد بأقل من 0.005٪ — بعرض كبير يعني آلاف الدنانير).
func NeedsApproval(s Sums, limitPct float64) bool {
	if s.Discount <= 0 {
		return false
	}
	lim := int64(math.Round(limitPct * 100)) // بالمية من المية (5.25٪ = 525)
	return s.Discount*10000 > lim*s.Subtotal
}

// ═══ المبلغ بالحروف (٢.٥) ═══

var (
	ones = []string{"", "واحد", "اثنان", "ثلاثة", "أربعة", "خمسة", "ستة", "سبعة", "ثمانية", "تسعة", "عشرة",
		"أحد عشر", "اثنا عشر", "ثلاثة عشر", "أربعة عشر", "خمسة عشر", "ستة عشر", "سبعة عشر", "ثمانية عشر", "تسعة عشر"}
	tens     = []string{"", "", "عشرون", "ثلاثون", "أربعون", "خمسون", "ستون", "سبعون", "ثمانون", "تسعون"}
	hundreds = []string{"", "مائة", "مائتان", "ثلاثمائة", "أربعمائة", "خمسمائة", "ستمائة", "سبعمائة", "ثمانمائة", "تسعمائة"}
)

// below1000 0–999 بالحروف.
func below1000(n int64) string {
	var parts []string
	if h := n / 100; h > 0 {
		parts = append(parts, hundreds[h])
	}
	r := n % 100
	switch {
	case r == 0:
	case r < 20:
		parts = append(parts, ones[r])
	case r%10 == 0:
		parts = append(parts, tens[r/10])
	default:
		parts = append(parts, ones[r%10]+" و"+tens[r/10])
	}
	return strings.Join(parts, " و")
}

// scale وحدة المرتبة حسب العدد: 1 ألف · 2 ألفان · 3–10 آلاف · 11+ ألف.
func scale(n int64, one, two, plural string) string {
	switch {
	case n == 1:
		return one
	case n == 2:
		return two
	case n >= 3 && n <= 10:
		return below1000(n) + " " + plural
	default:
		return below1000(n) + " " + one
	}
}

// MaxAmount أكبر مبلغ بالعرض — نفس حد «بالحروف».
const MaxAmount = 999_999_999_999

// Words المبلغ بالحروف (لحد 999 مليار — فوگه بالأرقام بدل ما يطيح).
func Words(n int64) string {
	if n == 0 {
		return "صفر"
	}
	if n > MaxAmount || n < -MaxAmount {
		return strconv.FormatInt(n, 10)
	}
	if n < 0 {
		return "سالب " + Words(-n)
	}
	var parts []string
	for _, g := range []struct {
		div              int64
		one, two, plural string
	}{{1_000_000_000, "مليار", "ملياران", "مليارات"}, {1_000_000, "مليون", "مليونان", "ملايين"}, {1_000, "ألف", "ألفان", "آلاف"}} {
		if q := n / g.div; q > 0 {
			parts = append(parts, scale(q, g.one, g.two, g.plural))
			n %= g.div
		}
	}
	if n > 0 {
		parts = append(parts, below1000(n))
	}
	return strings.Join(parts, " و")
}

// ═══ الحالات (٣.١) — نفس الأسهم مكتوبة بالقاعدة ═══

var StatusAr = map[string]string{"draft": "مسودة", "pending": "بانتظار موافقة الخصم", "issued": "مُصدَر", "accepted": "مقبول",
	"rejected": "مرفوض", "expired": "منتهي", "withdrawn": "مسحوب"}
