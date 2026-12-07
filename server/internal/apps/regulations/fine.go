package regulations

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"alamani/internal/platform/httpx"

	"golang.org/x/text/unicode/norm"
)

// مراجعة الهجوم C49 (جولة ٤): «ماكو غرامات فلوس» بالمعنى مو بقائمة أفعال.
// النص ينظّف (NFKC للحروف المعروضة، تشكيل، مد، فارسي/عراقي، أرقام) وينقسم جمل، وكل جملة تنفحص بأربع قواعد:
//  ١. كلمة غرامة صريحة (غرامة، تغريم، كفّارة، fine…) — إلا بحق الاعتراض أو منفية بلا مبلغ.
//  ٢. جزاء/عقوبة/مخالفة + مالي/مادي/نقدي.
//  ٣. أخذ فلوس من الموظف: فعل خصم/دفع/تحمّل/حرمان، أو «من راتبه»، أو «عليه» + فلوس —
//     مسموح بس للنقص المعتمد (FINANCE ٧.٢: قسط السلفة وأيام «بلا راتب»، وضريبة/ضمان) وبلا مخالفة.
//  ٤. مخالفة (تأخير، غياب، إهمال، ضرر…) ويا فلوس (راتب، مكافأة، مبلغ، دينار) بنفس الجملة.

// FineText النص يفرض عقوبة فلوس؟
func FineText(title, content string) bool { return FineReason(title, content) != "" }

// FineReason السبب بالعربي (فاضي = ماكو غرامة) — يطلع برسالة الرفض حتى المدير يعرف شنو يصلّح.
func FineReason(title, content string) string {
	var sents [][]string
	for _, s := range []string{title, content} {
		sents = append(sents, sentences(normAr(s))...)
	}
	titleViol := len(sents) > 0 && violation(sentences(normAr(title)))
	prev := false
	for _, ws := range sents {
		v := violIn(ws)
		if why := judge(ws, v || prev || titleViol); why != "" {
			return why
		}
		prev = v
	}
	return ""
}

func violation(ss [][]string) bool {
	for _, ws := range ss {
		if violIn(ws) {
			return true
		}
	}
	return false
}

// normAr يشيل التشكيل والمد والمخفي ويوحّد الحروف والأرقام.
func normAr(s string) string {
	s = norm.NFKC.String(httpx.CleanText(s)) // ﻏﺮﺍﻣﺔ ← غرامة
	var b strings.Builder
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Mn, r) || r == 'ـ' || unicode.Is(unicode.Cf, r):
			continue
		case r == 'أ' || r == 'إ' || r == 'آ' || r == 'ٱ':
			r = 'ا'
		case r == 'ة' || r == 'ۀ' || r == 'ە' || r == 'ہ' || r == 'ھ':
			r = 'ه'
		case r == 'ى' || r == 'ی' || r == 'ې' || r == 'ێ':
			r = 'ي'
		case r == 'ک' || r == 'ڪ' || r == 'چ':
			r = 'ك'
		case r == 'گ': // عراقي: ينگص = ينقص
			r = 'ق'
		case r == 'ڤ':
			r = 'ف'
		case r == 'پ':
			r = 'ب'
		case r >= '٠' && r <= '٩':
			r = '0' + (r - '٠')
		case r >= '۰' && r <= '۹':
			r = '0' + (r - '۰')
		case r == '%' || r == '٪':
			b.WriteString(" نسبه ")
			continue
		case unicode.Is(unicode.Sc, r): // $ € £ ﷼
			b.WriteString(" دينار ")
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

var (
	// «د.ع» وأخواتها = دينار قبل التقسيم (النقطة مو نهاية جملة)
	iqd = regexp.MustCompile(`(?:^|[^\p{L}])(?:د\s*[.\-/]?\s*ع|ع\s*[.\-/]?\s*د)(?:$|[^\p{L}])`)
	// فارزة الآلاف والكسر بين الأرقام
	numSep = regexp.MustCompile(`(\d)[.,٫٬،](\d)`)
	// رقم الفقرة «م1/ف1» مو مبلغ
	clauseNo = regexp.MustCompile(`م\s*\d+\s*/\s*ف\s*\d+`)
	digLet   = regexp.MustCompile(`(\d)(\p{L})|(\p{L})(\d)`)
	sentEnd  = regexp.MustCompile(`[.!?؟؛\n]`)
	word     = regexp.MustCompile(`[\p{L}\d]+`)
)

func sentences(s string) [][]string {
	s = clauseNo.ReplaceAllString(s, " ")
	s = iqd.ReplaceAllString(s, " دينار ")
	for numSep.MatchString(s) {
		s = numSep.ReplaceAllString(s, "$1$2")
	}
	for digLet.MatchString(s) {
		s = digLet.ReplaceAllString(s, "$1$3 $2$4")
	}
	var out [][]string
	for _, sent := range sentEnd.Split(s, -1) {
		if ws := word.FindAllString(sent, -1); len(ws) > 0 {
			out = append(out, ws)
		}
	}
	return out
}

// جذور (بداية الكلمة بعد السوابق). «=» بالآخر = الكلمة نفسها بالضبط.
var (
	stFine    = []string{"غرام", "تغريم", "يغرم", "تغرم", "نغرم", "اغرم", "كفاره", "كفارات", "fined=", "fines=", "fining=", "penalt", "penaliz", "penalis"}
	stPenalty = []string{"جزاء", "جزاءات", "عقوب", "عقاب", "يعاقب", "تعاقب", "نعاقب", "معاقب", "مخالف", "sanction", "punish"}
	stMoneyAd = []string{"مالي=", "ماليه=", "ماليا=", "نقدي=", "نقديه=", "نقديا=", "نقدا=", "مادي=", "ماديه=", "ماديا=", "financial=", "monetary=", "pecuniary="}
	// أفعال الأخذ — «قطع» بس إذا بعدها «من»، والدفع بس إذا الدافع مو الشركة/الزبون
	stTake = []string{"خصم", "يخصم", "تخصم", "نخصم", "ينخصم", "تنخصم", "حسم", "يحسم", "تحسم", "نحسم", "ينحسم", "تنحسم",
		"استقطاع", "يستقطع", "تستقطع", "نستقطع", "اقتطاع", "يقتطع", "تقتطع", "نقتطع", "ينقص", "تنقص", "ننقص", "انقاص",
		"يطرح", "تطرح", "نطرح", "استيفاء", "يستوفي", "تستوفي", "استرداد", "يسترد", "تسترد", "نسترد", "استرجاع", "يسترجع", "تسترجع",
		"حرمان", "يحرم", "تحرم", "نحرم", "حرم=", "يتحمل", "تتحمل", "نتحمل", "تحميل", "يحمل", "تحمل=",
		"deduct", "dock", "withh", "forfeit", "liable=", "bear=", "bears="}
	stCut   = []string{"قطع=", "يقطع", "تقطع", "نقطع", "ينقطع", "cut="}
	stPay   = []string{"دفع", "يدفع", "تدفع", "ندفع", "سداد", "يسدد", "تسدد", "نسدد", "تسديد", "pay=", "pays=", "paid=", "paying="}
	stPayer = []string{"شركه", "اداره", "مالك", "زبون", "زبائن", "زباين", "عميل", "عملاء", "company", "employer", "customer", "client"}
	stStaff = []string{"موظف", "فني", "عامل", "كادر", "منتسب", "متاخر", "غائب", "غايب", "مخالف", "مقصر", "مهمل", "سائق", "ليدر", "employee", "staff", "worker", "technician"}
	stWage  = []string{"راتب", "رواتب", "معاش", "اجر=", "اجره=", "اجور=", "اجوره=", "مستحق", "salary", "salaries", "wage", "pay=", "paycheck", "payroll"}
	stMoney = []string{"يوميه", "يوميات", "مخصصات", "علاوه", "علاوات", "مبلغ", "مبالغ", "فلوس", "نقود", "مكافا", "مكافئ", "حافز", "حوافز", "بونص", "جائزه",
		"bonus", "money", "cash", "amount"}
	stCost    = []string{"قيمه", "كلفه", "تكلفه", "تكاليف", "ثمن", "سعر", "اسعار", "cost", "value", "price"}
	stCurr    = []string{"دينار", "دنانير", "دولار", "فلس", "usd=", "iqd=", "dinar", "dollar"}
	stThous   = []string{"الف=", "الفا=", "الاف=", "مليون", "ملايين", "مليار", "k=", "thousand", "million"}
	stBills   = []string{"ورقه=", "ورقات=", "اوراق=", "دفتر=", "دفاتر="}
	stNumW    = []string{"واحد", "اثن", "ثنتين", "ثلاث", "اربع", "خمس", "ست", "سبع", "ثمان", "تسع", "عشر", "مئ", "ماي", "ميه", "مائ", "مية"}
	stDayUnit = []string{"دقيقه=", "دقائق=", "دقايق=", "ساعه=", "ساعات=", "ساعتين=", "يوم=", "ايام=", "يومين=", "minute", "hour", "day="}
	stUnit    = append([]string{"اسبوع", "اسابيع", "شهر", "اشهر", "شهور", "سنه=", "سنوات", "سنين", "نقطه", "نقاط", "درجه", "درجات", "مره", "مرات",
		"نسبه", "بالمئه", "بالميه", "قسط", "اقساط", "حجز", "حجوزات", "كيلو", "كم=", "متر", "لتر", "week", "month", "year", "point", "time", "percent", "install"}, stDayUnit...)
	stImpose = []string{"فرض", "يفرض", "تفرض", "نفرض", "يلزم", "تلزم", "يلتزم", "الزام", "يتحمل", "تتحمل", "يترتب", "تترتب", "يطبق", "تطبق", "توقع", "يوقع", "ايقاع", "impos", "levied", "levy"}
	stAppeal = []string{"اعتراض", "يعترض", "تعترض", "اعترض", "تظلم", "يتظلم", "طعن", "يطعن", "الغاء", "يلغي", "appeal", "object"}
	// النقص المعتمد (FINANCE ٧.٢): قسط السلفة وأيام «بلا راتب» — وضريبة/ضمان بالقانون
	stAllowed = []string{"سلف", "قسط", "اقساط", "ضريب", "ضمان", "تقاعد", "unpaid=", "advance", "loan", "install", "tax="}
	stLeave   = []string{"اجاز", "leave="}
	stBalance = []string{"رصيد", "balance"}
	stDisc    = []string{"خصم=", "خصومات=", "تخفيض", "discount"}
	stCust    = []string{"زبون", "زبائن", "زباين", "عميل", "عملاء", "فاتوره", "فواتير", "حجز", "حجوزات", "عرض=", "سعر", "اسعار", "customer", "client", "invoice", "price"}
	stViol    = []string{"تاخر", "تاخير", "متاخر", "يتاخر", "تتاخر", "نتاخر", "غياب", "غائب", "غايب", "يغيب", "تغيب", "متغيب",
		"مخالف", "يخالف", "تخالف", "اهمال", "مهمل", "يهمل", "تقصير", "مقصر", "يقصر", "اخلال", "يخل=", "تهاون", "يتهاون", "تسيب",
		"شكوي", "شكاوي", "شكوه", "ضرر", "اضرار", "تلف=", "اتلاف", "يتلف", "خطا=", "اخطاء", "غلط", "اغلاط",
		"late=", "lateness", "tardy", "tardiness", "absent", "absence", "delay", "violat", "misconduct", "neglig", "damag", "mistake", "complain", "breach"}
	stDelay  = []string{"تاخر", "تاخير", "يتاخر", "تتاخر", "delay"}
	stComply = []string{"التزام", "يلتزم", "تلتزم", "حضور", "يحضر", "تحضر", "انضباط", "ينضبط", "دوام", "يداوم", "comply", "complian", "attend"}
	stNeg    = []string{"لا=", "ما=", "ماكو=", "مو=", "مب=", "ليس=", "ليست=", "لن=", "لم=", "بلا=", "بدون=", "دون=", "عدم=", "no=", "not=", "never=", "without=", "non="}
	stExcept = []string{"الا=", "سوي=", "عدا=", "باستثناء=", "except", "unless="}
	stAffect = []string{"يؤثر", "تؤثر", "ياثر", "تاثر", "تاثير", "اثر=", "يمس", "تمس", "ينعكس", "affect"}
)

// الجذور تتوحّد بنفس تنظيف النص (حتى «سوى» تصير «سوي» مثل الكلام)
func init() {
	for _, l := range []*[]string{&stFine, &stPenalty, &stMoneyAd, &stTake, &stCut, &stPay, &stPayer, &stStaff, &stWage, &stMoney, &stCost,
		&stCurr, &stThous, &stBills, &stNumW, &stDayUnit, &stUnit, &stImpose, &stAppeal, &stAllowed, &stLeave, &stBalance, &stDisc,
		&stCust, &stViol, &stDelay, &stComply, &stNeg, &stExcept, &stAffect} {
		for i, s := range *l {
			body, exact := strings.CutSuffix(s, "=")
			if body = normAr(body); exact {
				body += "="
			}
			(*l)[i] = body
		}
	}
}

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

// amount مبلغ فلوس يبدي من الكلمة i؟ (دينار، رقم ويا دينار/ألف/ورقة، «خمسة وعشرين ألف»)
func amount(ws []string, i int) bool {
	if is(ws[i], stCurr) {
		return true
	}
	if is(ws[i], stThous) && i > 0 && (isNum(ws[i-1]) || is(ws[i-1], stNumW)) {
		return true
	}
	if isNum(ws[i]) || is(ws[i], stNumW) {
		for j := i + 1; j < len(ws) && j <= i+2; j++ {
			if is(ws[j], stCurr) || is(ws[j], stThous) || is(ws[j], stBills) {
				return true
			}
		}
	}
	return false
}

// bare رقم ≥100 بلا وحدة (دقيقة، نقطة، يوم…) — بسياق الأخذ = فلوس
func bare(ws []string, i int) bool {
	if !isNum(ws[i]) || amount(ws, i) {
		return false
	}
	if n, err := strconv.Atoi(ws[i]); err == nil && n < 100 {
		return false
	}
	return i+1 >= len(ws) || !is(ws[i+1], stUnit)
}

func has(ws []string, stems []string) bool {
	for _, x := range ws {
		if is(x, stems) {
			return true
		}
	}
	return false
}

// within كلمة من stems بالكلمات من i+a لحد i+b
func within(ws []string, i, a, b int, stems []string) bool {
	for j := max(0, i+a); j < len(ws) && j <= i+b; j++ {
		if j != i && is(ws[j], stems) {
			return true
		}
	}
	return false
}

// violIn مخالفة بالجملة مو منفية («عدم التأخر» لا، «عدم الالتزام» إي)، ومو تأخير الصرف نفسه.
func violIn(ws []string) bool {
	exc := has(ws, stExcept)
	negBefore := func(i int) bool {
		return !exc && ((i > 0 && is(ws[i-1], stNeg)) || (i > 1 && is(ws[i-2], stNeg)))
	}
	for i, x := range ws {
		switch {
		case is(x, stViol):
			if negBefore(i) {
				continue
			}
			if is(x, stDelay) && i+1 < len(ws) && (is(ws[i+1], stWage) || is(ws[i+1], stPay) || is(ws[i+1], []string{"صرف", "تسليم", "payment"})) {
				continue // «تأخير صرف الراتب» مو مخالفة موظف
			}
			return true
		case is(x, stComply) && i > 0 && is(ws[i-1], stNeg):
			return true
		}
	}
	return false
}

// judge جملة وحدة؛ viol = مخالفة بالجملة أو اللي قبلها أو العنوان.
func judge(ws []string, viol bool) string {
	exc := has(ws, stExcept)
	neg := func(i int) bool { return !exc && i > 0 && is(ws[i-1], stNeg) }
	anyAmt, moneyN, wage := false, false, false
	for i, x := range ws {
		anyAmt = anyAmt || amount(ws, i)
		moneyN = moneyN || is(x, stMoney)
		wage = wage || is(x, stWage)
	}
	impose := has(ws, stImpose)

	// ١ و٢: الغرامة الصريحة والجزاء المالي
	fine, negMoney := "", false
	for i, x := range ws {
		if is(x, stPenalty) && within(ws, i, 1, 3, stMoneyAd) {
			return "«" + x + " مالي/مادي» (عقوبة فلوس)"
		}
		if is(x, stFine) || (x == "fine" && (anyAmt || viol || moneyN || wage)) {
			if neg(i) {
				negMoney = true
			} else if fine == "" {
				fine = x
			}
		}
		if is(x, stAffect) && neg(i) {
			negMoney = true
		}
	}
	if fine == "" && negMoney && anyAmt { // «ماكو غرامة … 25000 دينار»
		for _, x := range ws {
			if is(x, stFine) {
				fine = x
			}
		}
	}
	// «غرامة» بالجملة = غرامة، إلا ذكرها بحق الاعتراض/الإلغاء (٦/٤) بلا فرض ولا مبلغ
	if fine != "" && (anyAmt || impose || !has(ws, stAppeal)) {
		return "«" + fine + "» (غرامة)"
	}

	// ٣: الأخذ من الموظف
	take := ""
	negTake := false
	for i, x := range ws {
		t := false
		switch {
		case is(x, stDisc) && within(ws, i, 1, 3, stCust):
			// خصم للزبون مو أخذ من الموظف
		case is(x, stTake):
			t = !(i+1 < len(ws) && is(ws[i+1], stPayer))
		case is(x, stCut):
			t = within(ws, i, 1, 3, []string{"من=", "from="})
		case is(x, stPay):
			// الدافع الشركة/الزبون، أو الدفع للموظف = مو أخذ
			toStaff := false
			for j := i + 1; j < len(ws) && j <= i+3; j++ {
				if (strings.HasPrefix(ws[j], "ل") && is(ws[j], stStaff)) || ws[j] == "له" || ws[j] == "لهم" || ws[j] == "لها" {
					toStaff = true
				}
			}
			t = !toStaff && !(i+1 < len(ws) && is(ws[i+1], stPayer))
		}
		if !t {
			continue
		}
		if neg(i) {
			negTake = true
		} else if take == "" {
			take = x
		}
	}
	// «من راتبه» = أخذ من الراتب أي فعل چان (ينقص، يسترد، ينزّل…) — إلا إذا الفعل منفي
	if take == "" && !negTake {
		for i := 0; i+1 < len(ws); i++ {
			if ws[i] == "من" || ws[i] == "from" {
				j := i + 1
				if j+1 < len(ws) && is(ws[j], []string{"his=", "her=", "their=", "the=", "its=", "اصل=", "مجموع="}) {
					j++
				}
				if is(ws[j], stWage) {
					take = "من " + ws[j]
					break
				}
			}
		}
	}
	// «على الموظف/عليه» + فلوس = إلزام بدفع
	if take == "" {
		for i, x := range ws {
			on := x == "عليه" || x == "عليها" || x == "عليهم" || x == "عليك" || x == "عليكم"
			if x == "علي" { // «على» بعد التوحيد
				j := i + 1
				if j < len(ws) && is(ws[j], []string{"كل=", "اي="}) {
					j++
				}
				on = j < len(ws) && is(ws[j], stStaff)
			}
			if !on {
				continue
			}
			for j := i + 1; j < len(ws) && j <= i+8; j++ {
				if amount(ws, j) || bare(ws, j) || is(ws[j], stMoney) || is(ws[j], stWage) || is(ws[j], stTake) || is(ws[j], stPay) {
					take = x
					break
				}
			}
			if take != "" {
				break
			}
		}
	}
	if take != "" {
		// شنو ينأخذ؟ فلوس (راتب، مبلغ، رقم بلا وحدة، يوم/ساعة شغل، قيمة)
		obj, extra := false, false
		allowAt := []int{}
		for i, x := range ws {
			if is(x, stAllowed) || ((x == "بلا" || x == "بدون" || x == "without") && i+1 < len(ws) && is(ws[i+1], []string{"راتب", "اجر=", "pay="})) {
				allowAt = append(allowAt, i)
			}
		}
		tied := func(i int) bool { // المبلغ لاحق كلمة مسموحة («سلفة لا تتجاوز 500 ألف»)
			for _, a := range allowAt {
				if i-a >= 0 && i-a <= 6 {
					return true
				}
			}
			return false
		}
		leaveNear := func(i int) bool { return within(ws, i, -3, 3, stLeave) }
		for i, x := range ws {
			switch {
			case is(x, stWage):
				obj = true
			case is(x, stMoney) || is(x, stCost):
				obj, extra = true, true
			case amount(ws, i) || bare(ws, i):
				obj = true
				extra = extra || !tied(i)
			case is(x, stDayUnit):
				obj = true
				extra = extra || !leaveNear(i)
			}
		}
		if obj {
			switch {
			case viol:
				return "«" + take + "» فلوس على مخالفة (خصم/دفع)"
			case len(allowAt) > 0 && !extra:
				// قسط السلفة، أيام «بلا راتب»، ضريبة — النقص المعتمد
			case has(ws, stBalance) && !wage && !moneyN && !anyAmt:
				// من رصيد الإجازات مو فلوس
			default:
				return "«" + take + "» (أخذ فلوس من الموظف)"
			}
		}
	}

	// ٤: مخالفة ويا فلوس بنفس الجملة
	if viol && (moneyN || wage || anyAmt) && !(negTake || negMoney) {
		return "مخالفة ويا فلوس (راتب/مبلغ) بنفس الفقرة"
	}
	if viol && anyAmt {
		return "مخالفة ويا مبلغ بنفس الفقرة"
	}
	return ""
}
