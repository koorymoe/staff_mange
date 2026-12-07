package finance

import (
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// مراجعة الهجوم C44 (جولة ٣): مفتاح رقم الفاتورة — هو نفسه invoice_key بالقاعدة (ترحيل 89) حرف بحرف،
// لأن الاثنين ياخذون من نفس الجداول (invoice_key_tables.go) — والفحص TestInvoiceKeyMatchesDB يمر على كل الرموز.
//  1. NFKC (ＩＮＶ = INV، 𝟏 = 1)
//  2. كل رقم عشري (عربي، فارسي، غيرهم) = 0-9، وكل حرف كبير = صغير
//  3. يبقى بس الحروف (مو حروف المد/التعديل مثل ـ) والأرقام — كل شي غيره فاصل أو رمز مخفي وينشال
//     (فراغات، ( ) * ~ ' · - / …، حروف الاتجاه U+061C وU+200F، الصفرية العرض، الحشوات الكورية U+3164)
//
// رقم يطلع مفتاحه فارغ = مو رقم فاتورة ← ينرفض.
func InvoiceKey(s string) string {
	s = norm.NFKC.String(s)
	var b strings.Builder
	for _, r := range s {
		if m, ok := invoiceMap[r]; ok {
			r = m
		}
		if invoiceKept(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

var (
	invoiceMap  = map[rune]rune{}
	invoiceKeep [][2]rune // مديات مرتبة
)

func invoiceKept(r rune) bool {
	i := sort.Search(len(invoiceKeep), func(i int) bool { return invoiceKeep[i][1] >= r })
	return i < len(invoiceKeep) && invoiceKeep[i][0] <= r
}

// الجداول تنقرا من نفس النص اللي يروح للقاعدة
func init() {
	from, to := []rune(invoiceMapFrom), []rune(invoiceMapTo)
	if len(from) != len(to) {
		panic("finance: جداول مفتاح الفاتورة مو متساوية")
	}
	for i, r := range from {
		invoiceMap[r] = to[i]
	}
	invoiceKeep = parseRegexClass(invoiceKeepClass)
}

// parseRegexClass يقرا \uXXXX و\UXXXXXXXX (ومدى بـ-) — نفس صيغة الـregex بالقاعدة
func parseRegexClass(c string) [][2]rune {
	var out [][2]rune
	one := func() rune {
		n := 4
		if c[1] == 'U' {
			n = 8
		}
		v, err := strconv.ParseUint(c[2:2+n], 16, 32)
		if c[0] != '\\' || err != nil || !utf8.ValidRune(rune(v)) {
			panic("finance: صيغة مدى مفتاح الفاتورة غلط")
		}
		c = c[2+n:]
		return rune(v)
	}
	for c != "" {
		lo := one()
		hi := lo
		if c != "" && c[0] == '-' {
			c = c[1:]
			hi = one()
		}
		if len(out) > 0 && out[len(out)-1][1] >= lo || hi < lo {
			panic("finance: مديات مفتاح الفاتورة مو مرتبة")
		}
		out = append(out, [2]rune{lo, hi})
	}
	return out
}
