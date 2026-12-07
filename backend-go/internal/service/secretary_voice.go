package service

import (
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

// كلمات الصوت نفسه — «رسالة صوتية/بصمة صوتية» (صوتيه) ما تنحسب عمداً.
var voiceWords = []string{" صوت ", " بالصوت ", " بصوت ", " صوتك ", " بصوتك ", " صوتي ", " صوتيا ", " بالصوتي ", " صوتا "}

// أفعال الحچي/السماع ويا كلمة صوت.
var voiceVerbs = []string{"حجي", "حجا", "حاجي", "حكي", "حكا", "كلم", "تكلم", "رد", "جاوب", "سمع", "تحدث", "نطق", "اقرا", "قرالي"}

// عبارات تكفي لحالها (بلا كلمة صوت).
var voiceOnPhrases = []string{
	" احجي وياي ", " احجي ويايه ", " احجي ويانا ", " تحجي وياي ", " حجي وياي ", " حاجيني ", " احجيني ",
	" احكي معي ", " احكي وياي ", " تكلم وياي ", " تكلم معي ", " كلمني ", " خليني اسمعك ", " اريد اسمعك ",
	" سمعني ردك ", " اسمعني ردك ",
}

// عبارات الرجوع للكتابة — تغلب على «صوت» (مثل «لا ترد بصوت»).
var voiceOffPhrases = []string{
	" بس كتابه ", " كتابه بس ", " بالكتابه بس ", " رد كتابه ", " رد بالكتابه ", " ردلي كتابه ", " جاوب كتابه ",
	" لا تحجي ", " لاتحجي ", " لا تحكي ", " لاتحكي ", " لا تتكلم ", " بطل تحجي ", " بطل حجي ", " بطل صوت ",
	" بلا صوت ", " بدون صوت ", " من غير صوت ", " طفي الصوت ", " وقف الصوت ", " سكر الصوت ", " اطفي الصوت ",
	" لا ترد بصوت ", " لا ترد بالصوت ", " لا تجاوب بصوت ", " لا تجاوب بالصوت ", " مااريد صوت ", " ما اريد صوت ",
	" ما ابي صوت ", " كافي صوت ", " كافي حجي ", " اكتبلي بس ", " اكتب بس ", " بس اكتب ", " بس اكتبلي ",
}

// عبارات قصيرة تعني «اكتب ولا تحچي» بس إذا هي كل الرسالة تقريباً
// («اكتبلي مهمة لأحمد» طلب شغل، مو إطفاء صوت).
var voiceOffShort = []string{" اكتبلي ", " اكتب لي ", " اسكت ", " كتابه ", " بالكتابه "}

// DetectVoiceIntent يقرا الرسالة (نص أو نص البصمة) ويگول: شغّل الصوت، طفيه، أو ولا شي.
func DetectVoiceIntent(text string) VoiceIntent {
	n := normVoiceAr(text)
	if strings.TrimSpace(n) == "" {
		return VoiceIntentNone
	}
	for _, p := range voiceOffPhrases {
		if strings.Contains(n, p) {
			return VoiceIntentOff
		}
	}
	if len(strings.Fields(n)) <= 3 {
		for _, p := range voiceOffShort {
			if strings.Contains(n, p) {
				return VoiceIntentOff
			}
		}
	}
	for _, p := range voiceOnPhrases {
		if strings.Contains(n, p) {
			return VoiceIntentOn
		}
	}
	for _, w := range voiceWords {
		if !strings.Contains(n, w) {
			continue
		}
		for _, v := range voiceVerbs {
			if strings.Contains(n, v) {
				return VoiceIntentOn
			}
		}
	}
	return VoiceIntentNone
}

// SpeechChunkRunes أطول قطعة تنرسل للصوت مرة وحدة — قصيرة حتى أول صوت يطلع بسرعة.
const SpeechChunkRunes = 400

// SplitSpeech ينظّف الرد ويقطّعه على حدود الجمل (. ! ؟ ، وأسطر) بقطع ≤ max حرف.
// ولا حرف يضيع: الجملة الطويلة تنقص على المسافات.
func SplitSpeech(text string, max int) []string {
	if max <= 0 {
		max = SpeechChunkRunes
	}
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
