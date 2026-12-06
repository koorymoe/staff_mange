package httpx

import (
	"strings"
	"unicode"
)

// CleanText مراجعة الهجوم L4/L27: يشيل الحروف المخفية من نص المستخدم — اتجاه الكتابة (RLO، العزل…)،
// الصفرية العرض، BOM وحروف التحكم (يبقي السطر الجديد والتاب) — حتى الاسم ما ينقلب ولا يتشابه بالعين.
func CleanText(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if unicode.Is(unicode.Cf, r) || unicode.IsControl(r) {
			return -1
		}
		return r
	}, s))
}

// CleanName نفس CleanText ويلم الفراغات لفراغ واحد (للأسماء والعناوين).
func CleanName(s string) string { return strings.Join(strings.Fields(CleanText(s)), " ") }

// LikeEscape مراجعة الهجوم L28: كلمة البحث تنقرا حرفياً بـLIKE (% و _ و \ مو رموز).
func LikeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
