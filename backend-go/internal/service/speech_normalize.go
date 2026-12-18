package service

import (
	"regexp"
	"strconv"
	"strings"
)

// ═══ 🗣️ نص نظيف للصوت (ع 12-18) ═══
// «من يقراها اريده… بدون اخطاء بالكلام». أكثر أغلاط الصوت تجي من الرموز مو من الكلام:
// «25,000 د.ع» تنقرا «خمسة وعشرين فاصلة صفر صفر صفر»، و«٪» و«**» و«|» تنقرا حروف، والتاريخ
// 2026-12-18 ينقرا طرح. فقبل ما يروح أي نص لمزوّد الصوت نحوّل الأرقام لكلمات عربية، والتواريخ
// والأوقات والنسب والعملات والوحدات لكلام، ونشيل الماركداون والجداول والروابط.
// الدالة ما تغيّر نص ما بيه رقم أو رمز، وتطبيقها مرتين نفس مرة وحدة.

var (
	spURL       = regexp.MustCompile(`https?://\S+|www\.\S+`)
	spDate      = regexp.MustCompile(`\b(\d{4})[-/](\d{1,2})[-/](\d{1,2})\b`)
	spDateDMY   = regexp.MustCompile(`\b(\d{1,2})/(\d{1,2})/(\d{4})\b`)
	spTime      = regexp.MustCompile(`\b(\d{1,2}):(\d{2})\b`)
	spPercent   = regexp.MustCompile(`(\d+(?:[.,]\d+)?)\s*[%٪]`)
	spDollar    = regexp.MustCompile(`\$\s*(\d[\d,]*(?:\.\d+)?)|(\d[\d,]*(?:\.\d+)?)\s*\$`)
	spIQD       = regexp.MustCompile(`(\d[\d,]*(?:\.\d+)?)\s*(?:د\.ع|د\. ع|IQD|iqd)`)
	spRange     = regexp.MustCompile(`\b(\d+)\s*[-–]\s*(\d+)\b`)
	spThousands = regexp.MustCompile(`\b\d{1,3}(?:,\d{3})+\b`)
	spDecimal   = regexp.MustCompile(`(\d+)\.(\d+)`)
	spNumber    = regexp.MustCompile(`\d+`)
	spGlue      = regexp.MustCompile(`(\d)([\p{Arabic}])|([\p{Arabic}])(\d)`)
	spBullet    = regexp.MustCompile(`^\s*(?:[-•*▪●◦]+|\d+[.)]|[٠-٩]+[.)])\s+`)
	spHeading   = regexp.MustCompile(`^\s*#{1,6}\s*`)
	spRule      = regexp.MustCompile(`^\s*[-=_*|:\s]{3,}$`)
	spSpaces    = regexp.MustCompile(`[ \t]{2,}`)
)

// وحدات بعد رقم: «5 kW» ← «خمسة كيلوواط».
var spUnits = []struct {
	re  *regexp.Regexp
	say string
}{
	{regexp.MustCompile(`(\d)\s*kWh\b`), "$1 كيلوواط ساعة"},
	{regexp.MustCompile(`(\d)\s*(?:kVA|KVA|kva)\b`), "$1 كيلو فولت أمبير"},
	{regexp.MustCompile(`(\d)\s*(?:kW|KW|kw)\b`), "$1 كيلوواط"},
	{regexp.MustCompile(`(\d)\s*(?:km|KM)\b`), "$1 كيلومتر"},
	{regexp.MustCompile(`(\d)\s*(?:m²|m2)\b`), "$1 متر مربع"},
	{regexp.MustCompile(`(\d)\s*(?:mm²|mm2)\b`), "$1 ملم مربع"},
	{regexp.MustCompile(`(\d)\s*W\b`), "$1 واط"},
	{regexp.MustCompile(`(\d)\s*V\b`), "$1 فولت"},
	{regexp.MustCompile(`(\d)\s*A\b`), "$1 أمبير"},
	{regexp.MustCompile(`(\d)\s*Ah\b`), "$1 أمبير ساعة"},
}

var arMonths = []string{"", "كانون الثاني", "شباط", "آذار", "نيسان", "أيار", "حزيران", "تموز", "آب", "أيلول", "تشرين الأول", "تشرين الثاني", "كانون الأول"}

var (
	arOnes = []string{"صفر", "واحد", "اثنان", "ثلاثة", "أربعة", "خمسة", "ستة", "سبعة", "ثمانية", "تسعة", "عشرة",
		"أحد عشر", "اثنا عشر", "ثلاثة عشر", "أربعة عشر", "خمسة عشر", "ستة عشر", "سبعة عشر", "ثمانية عشر", "تسعة عشر"}
	arTens     = []string{"", "", "عشرون", "ثلاثون", "أربعون", "خمسون", "ستون", "سبعون", "ثمانون", "تسعون"}
	arHundreds = []string{"", "مئة", "مئتان", "ثلاثمئة", "أربعمئة", "خمسمئة", "ستمئة", "سبعمئة", "ثمانمئة", "تسعمئة"}
)

// arBelow1000 رقم من ١ لـ٩٩٩ بالكلمات.
func arBelow1000(n int64) string {
	var parts []string
	if h := n / 100; h > 0 {
		parts = append(parts, arHundreds[h])
	}
	r := n % 100
	switch {
	case r == 0:
	case r < 20:
		parts = append(parts, arOnes[r])
	case r%10 == 0:
		parts = append(parts, arTens[r/10])
	default:
		parts = append(parts, arOnes[r%10]+" و"+arTens[r/10])
	}
	return strings.Join(parts, " و")
}

// arScale «ألف/ألفان/ثلاثة آلاف/أحد عشر ألف» بنفس القاعدة للمليون والمليار.
func arScale(g int64, one, two, plural string) string {
	switch {
	case g == 1:
		return one
	case g == 2:
		return two
	case g >= 3 && g <= 10:
		return arBelow1000(g) + " " + plural
	}
	return arBelow1000(g) + " " + one
}

// ArabicNumberWords عدد صحيح (لحد ٩٩٩ مليار) بالكلمات العربية. الأكبر ينقرا رقم رقم.
func ArabicNumberWords(n int64) string {
	if n < 0 {
		return "سالب " + ArabicNumberWords(-n)
	}
	if n == 0 {
		return arOnes[0]
	}
	if n >= 1_000_000_000_000 {
		return arDigits(strconv.FormatInt(n, 10))
	}
	var parts []string
	if b := n / 1_000_000_000; b > 0 {
		parts = append(parts, arScale(b, "مليار", "ملياران", "مليارات"))
	}
	if m := (n / 1_000_000) % 1000; m > 0 {
		parts = append(parts, arScale(m, "مليون", "مليونان", "ملايين"))
	}
	if t := (n / 1000) % 1000; t > 0 {
		parts = append(parts, arScale(t, "ألف", "ألفان", "آلاف"))
	}
	if r := n % 1000; r > 0 {
		parts = append(parts, arBelow1000(r))
	}
	return strings.Join(parts, " و")
}

// arDigits رقم طويل (هاتف، رمز) ينقرا مرتبة مرتبة.
func arDigits(s string) string {
	var out []string
	for _, r := range s {
		if r >= '0' && r <= '9' {
			out = append(out, arOnes[r-'0'])
		}
	}
	return strings.Join(out, " ")
}

// arNumberToken رقم وحده (بلا فواصل): الهاتف والرموز الطويلة رقم رقم، والباقي كلمات.
func arNumberToken(s string) string {
	if len(s) >= 7 && s[0] == '0' || len(s) > 12 {
		return arDigits(s)
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return arDigits(s)
	}
	return ArabicNumberWords(n)
}

// arDecimal «2.5» ← «اثنان فاصلة خمسة».
func arDecimal(s string) string {
	s = strings.ReplaceAll(s, ",", "")
	if i := strings.IndexByte(s, '.'); i >= 0 {
		frac := strings.TrimRight(s[i+1:], "0")
		if frac == "" {
			return arNumberToken(s[:i])
		}
		return arNumberToken(s[:i]) + " فاصلة " + arNumberToken(frac)
	}
	return arNumberToken(s)
}

func arTime(h, m int) string {
	if h > 23 || m > 59 {
		return ""
	}
	hour12 := func(x int) int64 {
		if x%12 == 0 {
			return 12
		}
		return int64(x % 12)
	}
	s := ArabicNumberWords(hour12(h))
	switch m {
	case 0:
	case 15:
		s += " وربع"
	case 30:
		s += " ونصف"
	case 45:
		s = ArabicNumberWords(hour12(h+1)) + " إلا ربع"
	default:
		s += " و" + ArabicNumberWords(int64(m)) + " دقيقة"
	}
	switch {
	case h < 12:
		s += " صباحاً"
	case h < 17:
		s += " ظهراً"
	default:
		s += " مساءً"
	}
	return s
}

// normalizeArabicDigits ٠-٩ و۰-۹ ← 0-9، والفاصلة العشرية العربية «٫» ← نقطة.
func normalizeArabicDigits(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= '٠' && r <= '٩':
			return '0' + (r - '٠')
		case r >= '۰' && r <= '۹':
			return '0' + (r - '۰')
		case r == '٫':
			return '.'
		case r == '٬':
			return ','
		}
		return r
	}, s)
}

// normalizeSpeechLine سطر واحد: ماركداون وجداول ورموز وأرقام.
func normalizeSpeechLine(l string) string {
	if spRule.MatchString(l) && strings.TrimSpace(l) != "" {
		return "" // فاصل جدول «|---|---|» أو خط
	}
	l = spHeading.ReplaceAllString(l, "")
	l = spBullet.ReplaceAllString(l, "")
	if strings.Count(l, "|") >= 2 { // صف جدول ← خلايا مفصولة بفوارز
		var cells []string
		for _, c := range strings.Split(l, "|") {
			if c = strings.TrimSpace(c); c != "" {
				cells = append(cells, c)
			}
		}
		l = strings.Join(cells, "، ")
		if l != "" && !strings.ContainsAny(l[len(l)-1:], ".،؟!") {
			l += "."
		}
	}
	l = spURL.ReplaceAllString(l, "")
	l = normalizeArabicDigits(l)
	l = spGlue.ReplaceAllString(l, "$1$3 $2$4")
	for _, u := range spUnits {
		l = u.re.ReplaceAllString(l, u.say)
	}
	l = spDate.ReplaceAllStringFunc(l, func(m string) string {
		p := spDate.FindStringSubmatch(m)
		y, _ := strconv.Atoi(p[1])
		mo, _ := strconv.Atoi(p[2])
		d, _ := strconv.Atoi(p[3])
		if mo < 1 || mo > 12 || d < 1 || d > 31 {
			return m
		}
		return ArabicNumberWords(int64(d)) + " " + arMonths[mo] + " " + ArabicNumberWords(int64(y))
	})
	l = spDateDMY.ReplaceAllStringFunc(l, func(m string) string {
		p := spDateDMY.FindStringSubmatch(m)
		d, _ := strconv.Atoi(p[1])
		mo, _ := strconv.Atoi(p[2])
		y, _ := strconv.Atoi(p[3])
		if mo < 1 || mo > 12 || d < 1 || d > 31 {
			return m
		}
		return ArabicNumberWords(int64(d)) + " " + arMonths[mo] + " " + ArabicNumberWords(int64(y))
	})
	l = spTime.ReplaceAllStringFunc(l, func(m string) string {
		p := spTime.FindStringSubmatch(m)
		h, _ := strconv.Atoi(p[1])
		mi, _ := strconv.Atoi(p[2])
		if s := arTime(h, mi); s != "" {
			return "الساعة " + s
		}
		return m
	})
	l = spPercent.ReplaceAllStringFunc(l, func(m string) string {
		return arDecimal(spPercent.FindStringSubmatch(m)[1]) + " بالمئة"
	})
	l = spIQD.ReplaceAllStringFunc(l, func(m string) string {
		return arDecimal(spIQD.FindStringSubmatch(m)[1]) + " دينار"
	})
	l = spDollar.ReplaceAllStringFunc(l, func(m string) string {
		p := spDollar.FindStringSubmatch(m)
		v := p[1]
		if v == "" {
			v = p[2]
		}
		return arDecimal(v) + " دولار"
	})
	l = spThousands.ReplaceAllStringFunc(l, func(m string) string { return arNumberToken(strings.ReplaceAll(m, ",", "")) })
	l = spRange.ReplaceAllString(l, "$1 إلى $2")
	l = spDecimal.ReplaceAllStringFunc(l, arDecimal)
	l = spNumber.ReplaceAllStringFunc(l, arNumberToken)
	l = strings.NewReplacer(
		"**", "", "__", "", "`", "", "#", "", "|", "، ",
		"&", " و ", "~", " تقريباً ", "≈", " تقريباً ", "×", " في ", "→", "، ", "←", "، ", "=>", "، ",
		" — ", "، ", " – ", "، ", "—", "، ", "–", "، ", "...", "، ", "…", "، ",
		"(", "، ", ")", "، ", "[", "", "]", "", "{", "", "}", "", "<", "", ">", "", "\\", " ", "/", " ",
	).Replace(l)
	l = spSpaces.ReplaceAllString(l, " ")
	l = strings.ReplaceAll(l, "الساعة الساعة", "الساعة")
	l = strings.NewReplacer(" ،", "،", "،،", "،", " .", ".", "، .", ".", "،.", ".").Replace(l)
	return strings.Trim(strings.TrimSpace(l), "،")
}

// NormalizeSpeech يجهّز نص للصوت سطراً سطراً (الأسطر تبقى حدود جمل).
func NormalizeSpeech(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		out = append(out, normalizeSpeechLine(l))
	}
	return strings.Join(out, "\n")
}
