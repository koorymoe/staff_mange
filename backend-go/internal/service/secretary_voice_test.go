package service

import (
	"strings"
	"testing"
)

// (دازاي 12-07) «من اطلب منه يحچي وياي صوت يحچي» — كل طرق الطلب بالعراقي والفصحى، والرجوع للكتابة.
func TestDetectVoiceIntent(t *testing.T) {
	on := []string{
		"احچي وياي بالصوت", "احجي وياي صوت", "أحچي ويّاي بالصّوت", "احچي وياي", "حاجيني",
		"رد علي بصوت", "ردّ عليّ بالصوت", "ردلي بالصوت رجاءً", "كلمني صوت", "كلّمني",
		"خليني اسمع صوتك", "خلّيني أسمع صوتك", "اريد اسمع صوتك", "احكي معي بالصوت", "تكلم معي",
		"جاوبني بصوت", "ممكن تحچي ويانا بالصوت؟", "اقرالي الجواب بصوتك", "رد صوتي لو سمحت",
		// (مراجعة 12-07) صيغ عراقية زيادة وأغلاط كتابة
		"احجي ويايه بالصوت", "حجيني بالصوت", "تكدر تحجي بالصوت؟", "اريدك ترد علي بالصوت", "ردودك خليها صوت",
		"احجيلي بالصوت", "سولف وياي بالصوت", "كلمني بالصوت", "ابي اسمعك", "ابغى اسمع صوتك", "ممكن تتكلم بصوت",
		"جاوبني صوتيا", "خلي ردك صوت", "رد بصوت", "ردّ صوت", "حچي وياي", "اريد اسمع ردك", "احچي", "احكي رجاءً",
		"كمال احچي وياي", "إحجي وياي بلصوت", "خليني اسمعك", "ردّك يكون بالصوت", "حاجيني يا كمال",
	}
	for _, s := range on {
		if got := DetectVoiceIntent(s); got != VoiceIntentOn {
			t.Errorf("%q لازم يشغّل الصوت — طلع %d", s, got)
		}
	}
	off := []string{
		"بس كتابة", "بس كتابه", "لا تحچي", "لاتحجي", "اكتبلي", "اكتبلي بس", "لا ترد بصوت",
		"لا تردّ بالصوت", "بلا صوت", "طفي الصوت", "كتابة بس رجاءً", "بطل تحچي", "لا تحكي",
	}
	for _, s := range off {
		if got := DetectVoiceIntent(s); got != VoiceIntentOff {
			t.Errorf("%q لازم يطفي الصوت — طلع %d", s, got)
		}
	}
	none := []string{
		"", "شكو ماكو اليوم؟", "اسمع الرسالة الصوتية مال احمد", "اكتبلي مهمة لأحمد يراجع الحجز باچر الصبح",
		"شنو صار بحجز الكرادة", "سوّي تذكير الساعة عشرة", "منو اكثر واحد شغال هالشهر؟",
		// (مراجعة 12-07) جمل بيها «صوت/رد/حچي» عادية — ما تغيّر الوضع
		"شنو صوت المكينة", "سجّل صوت", "سجل صوت المكينة وارسله", "صوت الزبون ما ينسمع بالمكالمة",
		"اريد اسجل صوت للدعاية", "الكاميرا بيها صوت؟ تكلمت ويا الفني", "رد على الزبون، صوته كان عالي",
		"كلمني عن مبيعات اليوم", "احچي وياي عن الحجوزات", "لا تحچي لأحمد عن الموضوع", "لا تحكي ويا احمد",
		"اسمع صوت المولدة شنو بيه", "صوت المكينة عالي رد عليهم", "كتابة عقد", "احچيلي شنو صار اليوم",
		"لا تحچي بالموضوع ويا احد", "الصوت مال الكاميرا مقطوع", "خلي صوت التنبيه اعلى", "مو صوت المكينة هذا",
		"اريد رد على رسالة احمد", "سجلت رسالة صوتية للفريق", "تكلم ويا احمد عن الحجز",
	}
	for _, s := range none {
		if got := DetectVoiceIntent(s); got != VoiceIntentNone {
			t.Errorf("%q ما بيه طلب صوت — طلع %d", s, got)
		}
	}
}

func TestSplitSpeech(t *testing.T) {
	if len(SplitSpeech("  ", 400)) != 0 {
		t.Fatal("الفاضي ما يطلع قطع")
	}
	short := SplitSpeech("**هلا** سيدنا 🙂. شلونك؟", 400)
	if len(short) != 1 || strings.ContainsAny(short[0], "*🙂") || !strings.Contains(short[0], "شلونك") {
		t.Fatalf("رد قصير = قطعة وحدة نظيفة: %q", short)
	}
	// رد طويل جداً (أطول من 1500 حرف): ولا حرف يضيع، وكل قطعة ≤ 400
	var b strings.Builder
	for i := 0; i < 60; i++ {
		b.WriteString("- الحجز رقم ")
		b.WriteString(strings.Repeat("ب", i%7+1))
		b.WriteString(" انكمل اليوم والكادر رجع للشركة بسلامة، والزبون راضي.\n")
	}
	long := b.String()
	parts := SplitSpeech(long, 400)
	if len(parts) < 4 {
		t.Fatalf("لازم يتقطع: %d", len(parts))
	}
	joined := 0
	for _, p := range parts {
		if n := len([]rune(p)); n > 400 || n == 0 {
			t.Fatalf("قطعة بطول %d", n)
		}
		joined += strings.Count(p, "انكمل")
	}
	if joined != 60 {
		t.Fatalf("ضاعت جمل: %d من 60", joined)
	}
	// جملة وحدة طويلة بلا نقاط تنقص على المسافات بلا ما تقطع كلمة
	one := strings.TrimSpace(strings.Repeat("كلمة ", 300))
	parts = SplitSpeech(one, 400)
	words := 0
	for _, p := range parts {
		if len([]rune(p)) > 400 {
			t.Fatalf("قطعة أطول من 400")
		}
		for _, w := range strings.Fields(p) {
			if w != "كلمة" {
				t.Fatalf("كلمة انقطعت: %q", w)
			}
			words++
		}
	}
	if words != 300 {
		t.Fatalf("الكلمات %d", words)
	}
}

// القطعة الطويلة بالسيرفر ما تنقص قبل 1500 — وقطع الصوت ≤ 400 فما توصلها أبداً.
func TestSplitSpeechUnderTTSLimit(t *testing.T) {
	for _, p := range SplitSpeech(strings.Repeat("هلا والله. ", 400), SpeechChunkRunes) {
		if SpeakText(p) != p {
			t.Fatalf("القطعة لازم تنگال كاملة: %q", p)
		}
	}
}

// كمال يعرف إن صوته ينسمع، وبالصوت يجاوب قصير بلا تنسيق.
func TestSecretaryVoiceBlock(t *testing.T) {
	plain := secretaryVoiceBlock(SecretaryTurn{})
	if !strings.Contains(plain, "ما أگدر أحچي") || strings.Contains(plain, "ينسمع بالصوت هسه") {
		t.Fatalf("الكتابة: %s", plain)
	}
	v := secretaryVoiceBlock(SecretaryTurn{Voice: true, VoiceMode: true})
	for _, want := range []string{"ينسمع بالصوت هسه", "ممنوع جداول", "إيموجي", "البطاقات تشتغل عادي", "وضع الصوت شغّال"} {
		if !strings.Contains(v, want) {
			t.Errorf("الصوت لازم يگول %q", want)
		}
	}
}
