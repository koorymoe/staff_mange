package regulations

import (
	"regexp"
	"strings"
	"unicode"

	"alamani/internal/platform/httpx"
)

// مراجعة الهجوم C49 (جولة ٣): «ماكو غرامات فلوس» بكل صياغة — النص ينظّف (تشكيل، مد، فارسي، أرقام هندية)
// وينقسم جمل وكلمات، وكل كلمة تنقارن بجذور: غرامة/تغريم، جزاء أو عقوبة مالية/مادية/نقدية،
// خصم/حسم/استقطاع/قطع من الراتب أو مبلغ، دفع مبلغ، وأي مبلغ فلوس (رقم ويا دينار/د.ع/ألف).

// FineText النص يفرض عقوبة فلوس؟
func FineText(title, content string) bool { return FineReason(title, content) != "" }

// FineReason السبب بالعربي (فاضي = ماكو غرامة) — يطلع برسالة الرفض حتى المدير يعرف شنو يصلّح.
func FineReason(title, content string) string {
	if t := normAr(title); strings.Contains(t, "غرام") {
		return "«غرامة» بالعنوان"
	}
	for _, s := range []string{title, content} {
		if why := fineIn(normAr(s)); why != "" {
			return why
		}
	}
	return ""
}

// normAr يشيل التشكيل والمد والمخفي ويوحّد الألف والتاء المربوطة والياء والكاف الفارسية والأرقام.
func normAr(s string) string {
	s = httpx.CleanName(s)
	var b strings.Builder
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Mn, r) || r == 'ـ': // تشكيل ومد
			continue
		case r == 'أ' || r == 'إ' || r == 'آ' || r == 'ٱ':
			r = 'ا'
		case r == 'ة' || r == 'ۀ' || r == 'ە' || r == 'ہ' || r == 'ھ':
			r = 'ه'
		case r == 'ى' || r == 'ی' || r == 'ې' || r == 'ێ' || r == 'ي':
			r = 'ي'
		case r == 'ک' || r == 'ڪ':
			r = 'ك'
		case r >= '٠' && r <= '٩':
			r = '0' + (r - '٠')
		case r >= '۰' && r <= '۹':
			r = '0' + (r - '۰')
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

var (
	// «د.ع» وأخواتها = دينار قبل التقسيم (النقطة مو نهاية جملة)
	iqd = regexp.MustCompile(`(?:^|[^\p{L}])(?:د\s*[.\-/]?\s*ع|ع\s*[.\-/]?\s*د|iqd)(?:$|[^\p{L}])`)
	// فارزة الآلاف والكسر بين الأرقام
	numSep = regexp.MustCompile(`(\d)[.,٫٬،](\d)`)
	// نهاية الجملة
	sentEnd = regexp.MustCompile(`[.!?؟؛\n]`)
	word    = regexp.MustCompile(`[\p{L}\d]+`)
)

// جذور (بداية الكلمة بعد السوابق). «=» بالآخر = الكلمة نفسها بالضبط.
var (
	stFine    = []string{"غرام", "تغريم", "يغرم", "تغرم", "نغرم", "اغرم"}
	stPenalty = []string{"جزاء", "جزاءات", "عقوب", "عقاب", "يعاقب", "تعاقب", "نعاقب", "معاقب"}
	stMoneyAd = []string{"مالي=", "ماليه=", "ماليا=", "نقدي=", "نقديه=", "نقديا=", "نقدا=", "مادي=", "ماديه=", "ماديا="}
	stDeduct  = []string{"خصم", "يخصم", "تخصم", "نخصم", "حسم", "يحسم", "تحسم", "نحسم", "استقطاع", "يستقطع", "تستقطع", "نستقطع",
		"اقتطاع", "يقتطع", "تقتطع", "قطع", "يقطع", "تقطع", "نقطع", "استيفاء", "يستوفي", "تستوفي"}
	stPay    = []string{"دفع", "يدفع", "تدفع", "ندفع", "سداد", "يسدد", "تسدد", "تسديد"}
	stWage   = []string{"راتب", "رواتب", "اجر=", "اجره=", "اجور=", "اجوره=", "مستحق", "مكافا", "مكافئ", "حافز", "حوافز", "يوميه", "يوميات", "مخصصات", "علاوه", "علاوات", "مبلغ"}
	stCurr   = []string{"دينار", "دنانير", "دولار"}
	stThous  = []string{"الف=", "الفا=", "الاف=", "مليون", "ملايين", "مليار"}
	stNumW   = []string{"واحد", "اثن", "ثنتين", "ثلاث", "اربع", "خمس", "ست", "سبع", "ثمان", "تسع", "عشر", "مئ", "ماي", "ميه", "مائ", "مية"}
	stImpose = []string{"فرض", "يفرض", "تفرض", "نفرض", "يلزم", "تلزم", "يلتزم", "الزام", "يتحمل", "تتحمل", "يترتب", "تترتب", "يطبق", "تطبق", "توقع", "يوقع", "ايقاع"}
	stAppeal = []string{"اعتراض", "يعترض", "تعترض", "اعترض", "تظلم", "يتظلم", "طعن", "يطعن", "الغاء", "يلغي"}
	stReward = []string{"مكافا", "مكافئ", "حافز", "حوافز", "جائز", "علاوه", "علاوات", "بونص", "هديه"}
)

// forms الكلمة ويا شيل السوابق: و/ف ثم ب/ل/ك ثم ال (و«لل»).
func forms(t string) []string {
	out := []string{t}
	for _, a := range []string{"", "و", "ف"} {
		if !strings.HasPrefix(t, a) {
			continue
		}
		t1 := t[len(a):]
		for _, b := range []string{"", "ب", "ل", "ك"} {
			if !strings.HasPrefix(t1, b) {
				continue
			}
			t2 := t1[len(b):]
			for _, c := range []string{"", "ال", "ل"} {
				if t3 := strings.TrimPrefix(t2, c); strings.HasPrefix(t2, c) && len([]rune(t3)) >= 2 {
					out = append(out, t3)
				}
			}
		}
	}
	return out
}

func is(t string, stems []string) bool {
	for _, f := range forms(t) {
		for _, s := range stems {
			if e, ok := strings.CutSuffix(s, "="); ok {
				if f == e {
					return true
				}
			} else if strings.HasPrefix(f, s) {
				return true
			}
		}
	}
	return false
}

func isNum(t string) bool {
	for _, r := range t {
		if r < '0' || r > '9' {
			return false
		}
	}
	return t != ""
}

// amount مبلغ فلوس يبدي من الكلمة i؟ (رقم ويا دينار/ألف، أو دينار، أو «خمسة وعشرون ألف»)
func amount(ws []string, i int) bool {
	if is(ws[i], stCurr) {
		return true
	}
	if is(ws[i], stThous) && i > 0 && (isNum(ws[i-1]) || is(ws[i-1], stNumW)) {
		return true
	}
	if isNum(ws[i]) {
		for j := i + 1; j < len(ws) && j <= i+2; j++ {
			if is(ws[j], stCurr) || is(ws[j], stThous) {
				return true
			}
		}
	}
	return false
}

// near كلمة من stems (أو مبلغ إذا money) بالكلمات اللي بعد i لحد n.
func near(ws []string, i, n int, stems []string, money bool) bool {
	for j := i + 1; j < len(ws) && j <= i+n; j++ {
		if is(ws[j], stems) || (money && amount(ws, j)) {
			return true
		}
	}
	return false
}

func has(ws []string, stems []string) bool {
	for _, x := range ws {
		if is(x, stems) {
			return true
		}
	}
	return false
}

// fineIn كل جملة بحدها.
func fineIn(s string) string {
	s = iqd.ReplaceAllString(s, " دينار ")
	for numSep.MatchString(s) {
		s = numSep.ReplaceAllString(s, "$1$2")
	}
	for _, sent := range sentEnd.Split(s, -1) {
		ws := word.FindAllString(sent, -1)
		fine, money, impose := "", "", false
		for i, x := range ws {
			switch {
			case is(x, stPenalty) && near(ws, i, 3, stMoneyAd, false):
				return "«" + x + " مالي/مادي» (عقوبة فلوس)"
			case is(x, stDeduct) && near(ws, i, 10, stWage, true):
				return "«" + x + " … راتب/مبلغ» (خصم فلوس)"
			case is(x, stPay) && near(ws, i, 10, append([]string{"مبلغ", "غرام"}, stCurr...), true):
				return "«" + x + " … مبلغ» (دفع فلوس)"
			case is(x, stFine) && fine == "":
				fine = x
			}
			if money == "" && amount(ws, i) {
				money = strings.Join(ws[max(0, i-1):min(len(ws), i+2)], " ")
			}
			impose = impose || is(x, stImpose)
		}
		// «غرامة» بالجملة = غرامة، إلا ذكرها بحق الاعتراض/الإلغاء (٦/٤) بلا فرض ولا مبلغ
		if fine != "" && (money != "" || impose || !has(ws, stAppeal)) {
			return "«" + fine + "» (غرامة)"
		}
		// أي مبلغ فلوس (رقم ويا دينار/د.ع/ألف) — إلا مكافأة
		if money != "" && !has(ws, stReward) {
			return "«" + money + "» (مبلغ فلوس)"
		}
	}
	return ""
}
