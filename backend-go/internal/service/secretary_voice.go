package service

import (
	"regexp"
	"strings"
	"unicode"
)

// ═══ 🗣️ كمال يحچي ويسمع (دازاي 12-07) ═══
// «لازم يفهم الرسالة الصوتية الموجهة اله ويرد بصوت ايضا، من اطلب منه يحچي وياي صوت يحچي».
// هنا: كشف طلب «احچي وياي بالصوت» أو «بس كتابة» من النص أو من نص البصمة،
// وتقطيع الرد لجمل قصيرة حتى الصوت يبدي بسرعة وما ينقص شي.

// VoiceIntent شنو طلب المدير بخصوص الصوت.
type VoiceIntent int

const (
	VoiceIntentNone VoiceIntent = iota
	VoiceIntentOn
	VoiceIntentOff
)

// normVoiceAr توحيد الكتابة العربية: بلا تشكيل ولا تطويل، والهمزات والياء والتاء
// المربوطة والحروف العراقية (چ گ ڤ پ) لشكل واحد.
func normVoiceAr(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 0x064B && r <= 0x065F, r == 0x0670, r == 0x0640:
			continue
		case r == 'أ' || r == 'إ' || r == 'آ' || r == 'ٱ':
			b.WriteRune('ا')
		case r == 'ى' || r == 'ئ':
			b.WriteRune('ي')
		case r == 'ؤ':
			b.WriteRune('و')
		case r == 'ة':
			b.WriteRune('ه')
		case r == 'چ':
			b.WriteRune('ج')
		case r == 'گ' || r == 'ڭ':
			b.WriteRune('ك')
		case r == 'ڤ':
			b.WriteRune('ف')
		case r == 'پ':
			b.WriteRune('ب')
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		default:
			b.WriteRune(' ')
		}
	}
	return " " + strings.Join(strings.Fields(b.String()), " ") + " "
}

// (مراجعة 12-07) الكشف صار على الكلمات مو على أجزاء الكلمات: «رد» كان يلگى نفسه بـ«اريد»،
// و«سمع» بـ«ينسمع»، فـ«صوت الزبون ما ينسمع» كانت تشغّل الصوت. هسه لازم فعل حچي/سماع
// موجّه لكمال قريب (≤3 كلمات) من «بالصوت/بصوت/صوتك»، أو عبارة صريحة مثل «احچي وياي».

// كلمات الصوت: «صوتيه» (رسالة/بصمة صوتية) ما تنحسب عمداً، و«صوت المكينة» (صوت + ال…) هم لا.
var voiceTokens = map[string]bool{"صوت": true, "بالصوت": true, "بصوت": true, "صوتك": true, "بصوتك": true, "صوتيا": true, "صوتا": true, "صوتي": true, "بالصوتي": true}

// أفعال الحچي/الرد الموجّهة لكمال (كلمة كاملة بعد التوحيد).
var talkTokens = setOf("احجي", "حجي", "تحجي", "احجيلي", "حجيلي", "احجيني", "حجيني", "حاجيني", "تحاجيني", "حاجي",
	"احكي", "تحكي", "احكيلي", "احكيني", "حكيني", "تكلم", "تتكلم", "اتكلم", "تكلملي", "كلمني", "تكلمني", "تحدث", "تتحدث", "حدثني",
	"سولف", "تسولف", "سولفلي", "رد", "ترد", "ردلي", "رديلي", "ردني", "جاوب", "تجاوب", "جاوبني", "جاوبلي", "تجاوبني",
	"اقرا", "تقرا", "اقرالي", "قرالي", "اقراها", "اقراه", "انطق", "ردك", "ردودك", "جوابك", "اجوبتك", "خليها")

// أفعال السماع: تكفي ويا «صوتك/بالصوت/ردك»، مو ويا «صوت المولدة».
var hearTokens = setOf("اسمع", "نسمع", "اسمعني", "سمعني", "تسمعني", "اسمعه", "اسمعها")
var hearObjects = setOf("صوتك", "بصوتك", "بالصوت", "ردك", "ردودك", "جوابك", "بصوت")

// «احچي وياي» لحالها تكفي — بس مو «احچي وياي عن الحجوزات» (هذا طلب معلومة).
var talkWith = setOf("وياي", "ويايه", "ويانا", "معي", "معاي", "معانا")
var talkAlone = setOf("احجي", "حجي", "تحجي", "احكي", "تكلم", "اتكلم", "حاجيني", "احجيني", "حجيني", "كلمني", "سولف", "تسولف", "اسمعك")

// هذني بيهن المخاطَب (ني/ك) فيكفن بلا «وياي».
var nameless = setOf("كلمني", "حاجيني", "احجيني", "حجيني", "اسمعك")
var topicWords = setOf("عن", "على", "بخصوص", "بموضوع", "حول")

// عبارات الرجوع للكتابة — تغلب على «صوت» (مثل «لا ترد بصوت»).
var voiceOffPhrases = []string{
	" بس كتابه ", " كتابه بس ", " بالكتابه بس ", " رد كتابه ", " رد بالكتابه ", " ردلي كتابه ", " جاوب كتابه ",
	" ارجع للكتابه ", " رجع للكتابه ", " ارجع كتابه ", " رجع كتابه ", " رجعها كتابه ", " خليها كتابه ", " خلي الرد كتابه ",
	" بطل صوت ", " بلا صوت ", " بدون صوت ", " من غير صوت ", " طفي الصوت ", " وقف الصوت ", " سكر الصوت ", " اطفي الصوت ",
	" لا ترد بصوت ", " لا ترد بالصوت ", " لا تجاوب بصوت ", " لا تجاوب بالصوت ", " مااريد صوت ", " ما اريد صوت ", " لا اريد صوت ",
	" ما ابي صوت ", " لا ابي صوت ", " كافي صوت ", " كافي حجي ", " بلا حجي ", " بدون حجي ",
	" مو بالصوت ", " مو بصوت ", " مو صوت اكتب ", " مو صوت اكتبلي ", " مو صوت كتابه ",
	" اكتبلي بس ", " اكتب بس ", " بس اكتب ", " بس اكتبلي ",
}

// «لا تحچي» تطفي — بس مو «لا تحچي لأحمد» أو «لا تحچي ويا الزبون» (هذا أمر شغل).
var stopTalk = [][2]string{{"لا", "تحجي"}, {"لا", "تحكي"}, {"لا", "تتكلم"}, {"بطل", "تحجي"}, {"بطل", "حجي"}, {"بطل", "تحكي"}, {"لاتحجي", ""}, {"لاتحكي", ""}}
var otherParty = setOf("ويا", "وي", "مع", "عن", "على", "قدام", "امام", "بالموضوع", "بيه", "بيها", "وياه", "وياهم", "معه", "معهم")

// رسالة كلها «اكتب/كتابة» (مع كلمات مجاملة) = رجوع للكتابة؛ «اكتبلي مهمة لأحمد» أو «كتابة عقد» لا.
var offAlone = setOf("اكتبلي", "اكتب", "كتابه", "بالكتابه", "اسكت")
var fillers = setOf("لي", "بس", "رجاء", "رجاءا", "لو", "سمحت", "من", "فضلك", "خلاص", "هسه", "حبيبي", "عيني", "ارجوك", "يرحم", "والديك", "سيدنا", "كمال", "يا", "اخي")

func setOf(ws ...string) map[string]bool {
	m := make(map[string]bool, len(ws))
	for _, w := range ws {
		m[w] = true
	}
	return m
}

// قبل العبارة نفي («مو بس كتابة») = مو إطفاء.
var negations = setOf("مو", "مش", "موب", "مب")

// DetectVoiceIntent يقرا الرسالة (نص أو نص البصمة) ويگول: شغّل الصوت، طفيه، أو ولا شي.
func DetectVoiceIntent(text string) VoiceIntent {
	n := normVoiceAr(text)
	tok := strings.Fields(n)
	if len(tok) == 0 {
		return VoiceIntentNone
	}
	at := func(i int) string {
		if i < 0 || i >= len(tok) {
			return ""
		}
		return tok[i]
	}
	// ── إطفاء ──
	for _, p := range voiceOffPhrases {
		idx := strings.Index(n, p)
		if idx < 0 {
			continue
		}
		before := strings.Fields(n[:idx])
		if len(before) > 0 && negations[before[len(before)-1]] {
			continue
		}
		return VoiceIntentOff
	}
	for i := range tok {
		for _, st := range stopTalk {
			next := i + 1
			if tok[i] != st[0] {
				continue
			}
			if st[1] != "" {
				if at(i+1) != st[1] {
					continue
				}
				next = i + 2
			}
			w := at(next)
			if otherParty[w] || (strings.HasPrefix(w, "ل") && w != "لي") || (strings.HasPrefix(w, "بال") && w != "بالصوت") {
				continue
			}
			return VoiceIntentOff
		}
	}
	onlyOff, sawOff := true, false
	for _, w := range tok {
		switch {
		case offAlone[w]:
			sawOff = true
		case fillers[w]:
		default:
			onlyOff = false
		}
	}
	if sawOff && onlyOff {
		return VoiceIntentOff
	}
	// ── تشغيل ──
	isVoice := func(i int) bool {
		w := at(i)
		if !voiceTokens[w] {
			return false
		}
		// «صوت المكينة/صوت الزبون» = صوت شي ثاني، مو «بالصوت»
		return !(w == "صوت" && strings.HasPrefix(at(i+1), "ال"))
	}
	near := func(i int, ok func(int) bool) bool {
		for j := i - 3; j <= i+3; j++ {
			if j != i && ok(j) {
				return true
			}
		}
		return false
	}
	for i, w := range tok {
		if talkTokens[w] && near(i, isVoice) {
			return VoiceIntentOn
		}
		if hearTokens[w] && near(i, func(j int) bool { return hearObjects[at(j)] }) {
			return VoiceIntentOn
		}
		if talkAlone[w] {
			j, with := i+1, false
			if talkWith[at(j)] {
				j, with = j+1, true
			}
			nx := at(j)
			if topicWords[nx] || (strings.HasPrefix(nx, "بال") && nx != "بالصوت") {
				continue // «احچي وياي عن الحجوزات / كلمني بالموضوع» = طلب معلومة
			}
			switch {
			case with, nameless[w]:
				return VoiceIntentOn
			case len(tok) <= 2: // «احچي» أو «احچي رجاءً» لحالها
				return VoiceIntentOn
			}
		}
	}
	return VoiceIntentNone
}

var drawingTokenRe = regexp.MustCompile(`\[\[drawing:[0-9a-f-]{36}\]\]`)

// SpeechChunkRunes أطول قطعة تنرسل للصوت مرة وحدة — قصيرة حتى أول صوت يطلع بسرعة.
const SpeechChunkRunes = 400

// SplitSpeech ينظّف الرد ويقطّعه على حدود الجمل (. ! ؟ ، وأسطر) بقطع ≤ max حرف.
// ولا حرف يضيع: الجملة الطويلة تنقص على المسافات.
func SplitSpeech(text string, max int) []string {
	if max <= 0 {
		max = SpeechChunkRunes
	}
	// (ع 12-18) رمز الرسمة ([[drawing:…]]) بطاقة بالشاشة، مو كلام
	text = drawingTokenRe.ReplaceAllString(text, "")
	// (ع 12-18) الأرقام والتواريخ والرموز تصير كلام قبل التقطيع — حتى الطول يتحسب صح
	text = NormalizeSpeech(text)
	// الأسطر حدود جمل — نعلّمها بحرف خاص قبل التنظيف (speakable يبدّلها بمسافات)
	text = strings.NewReplacer("\r\n", " \uE000 ", "\n", " \uE000 ").Replace(text)
	clean := speakable(text)
	var sentences []string
	var cur []rune
	flush := func() {
		if s := strings.TrimSpace(string(cur)); s != "" {
			sentences = append(sentences, s)
		}
		cur = cur[:0]
	}
	for _, r := range clean {
		if r == '\uE000' {
			flush()
			continue
		}
		cur = append(cur, r)
		if r == '.' || r == '!' || r == '?' || r == '؟' || r == '؛' || r == ';' {
			flush()
		}
	}
	flush()
	var out []string
	var buf string
	push := func() {
		if s := strings.TrimSpace(buf); s != "" {
			out = append(out, s)
		}
		buf = ""
	}
	for _, s := range sentences {
		for _, part := range splitLong(s, max) {
			if buf != "" && len([]rune(buf))+1+len([]rune(part)) > max {
				push()
			}
			if buf == "" {
				buf = part
			} else {
				buf += " " + part
			}
		}
	}
	push()
	return out
}

// splitLong جملة أطول من max تنقص على الفوارز أو المسافات.
func splitLong(s string, max int) []string {
	var out []string
	for len([]rune(s)) > max {
		r := []rune(s)
		cut := -1
		for i := max; i > max/2; i-- {
			if r[i] == '،' || r[i] == ',' {
				cut = i + 1
				break
			}
		}
		if cut < 0 {
			for i := max; i > 0; i-- {
				if r[i] == ' ' {
					cut = i
					break
				}
			}
		}
		if cut <= 0 {
			cut = max
		}
		out = append(out, strings.TrimSpace(string(r[:cut])))
		s = strings.TrimSpace(string(r[cut:]))
	}
	if s != "" {
		out = append(out, s)
	}
	return out
}
