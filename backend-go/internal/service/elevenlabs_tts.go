package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ═══ 🔊 كمال يحچي (دازاي 11-17) ═══
// «نسويله صوت… اريده يرد علي بكلام مفهوم وصحيح». رد كمال المكتوب يتحوّل لصوت عراقي من
// ElevenLabs (نفس مفتاح Scribe). النص ينظّف قبل (بلا إيموجي ولا تنسيق)، وكل نص ينحفظ صوته
// بالذاكرة حتى إعادة السماع ما تنحسب مرتين.
//
// المفتاح ELEVENLABS_API_KEY، والصوت ELEVENLABS_VOICE_ID (من مكتبة الأصوات — مثل صوت الاستقبال)،
// أو الي يختاره المالك من شاشة «الصوت» (VoiceSettings). بلا مفتاح أو صوت = الميزة مطفية.
//
// (ع 12-18) «رقيلي السمع والصوت»: الرد بـEleven v4 Turbo (~100ms وبنفس سعر Flash)، والملخص الطويل
// بـEleven v4. إذا المزوّد رفض الموديل الجديد أو إعداداته (حساب قديم، باقة ما تشمله…) ينزل درجة
// بنفسه: نفس الموديل بلا إعدادات ← الموديل السابق (Flash v2.5 / Multilingual v2) — ويتذكّر الدرجة
// الي نجحت حتى ما يعيد الرفض بكل رد.

const (
	ttsMaxRunes  = 1500
	ttsCacheSize = 64
	// TTSReplyModel موديل الرد السريع، وTTSLongModel موديل القراءة الطويلة.
	TTSReplyModel = "eleven_v4_turbo"
	TTSLongModel  = "eleven_v4"
)

var ErrTTSOff = errors.New("صوت كمال غير مربوط على الخادم")

type ElevenLabsTTS struct {
	key, voice, model, base string
	// fallback الموديل السابق إذا الجديد انرفض (فاضي = ماكو نزول).
	fallback string
	// voiceFn الصوت الي اختاره المالك (يغلب voice) — nil = voice الثابت.
	voiceFn func() string
	// step أول درجة نجحت: ٠ كامل، ١ بلا إعدادات، ٢ الموديل السابق.
	step  atomic.Int32
	http  *http.Client
	mu    sync.Mutex
	cache map[string][]byte
	order []string
}

// ttsFallback الموديل السابق لكل موديل جديد.
func ttsFallback(model string) string {
	switch model {
	case "eleven_v4_turbo":
		return "eleven_flash_v2_5"
	case "eleven_v4":
		return "eleven_multilingual_v2"
	}
	return ""
}

func NewElevenLabsTTS(key, voice, model string) *ElevenLabsTTS {
	if strings.TrimSpace(key) == "" || strings.TrimSpace(voice) == "" {
		return nil
	}
	return newEleven(key, voice, model)
}

// NewElevenLabsTTSFor بالصوت الي يختاره المالك (وإلا صوت الخادم). nil بلا مفتاح؛ وبلا أي صوت
// يرجّع ErrTTSOff وقت الطلب حتى السلسلة تنتقل للاحتياط.
func NewElevenLabsTTSFor(key, model string, s *VoiceSettings) *ElevenLabsTTS {
	if strings.TrimSpace(key) == "" {
		return nil
	}
	t := newEleven(key, "", model)
	t.voiceFn = s.VoiceID
	return t
}

func newEleven(key, voice, model string) *ElevenLabsTTS {
	if model == "" {
		model = TTSReplyModel
	}
	return &ElevenLabsTTS{key: key, voice: voice, model: model, fallback: ttsFallback(model), base: "https://api.elevenlabs.io",
		http: &http.Client{Timeout: 40 * time.Second}, cache: map[string][]byte{}}
}

// voiceID الصوت الحالي.
func (t *ElevenLabsTTS) voiceID() string {
	if t == nil {
		return ""
	}
	if t.voiceFn != nil {
		if v := t.voiceFn(); v != "" {
			return v
		}
	}
	return t.voice
}

// Ready مربوط وبيه صوت.
func (t *ElevenLabsTTS) Ready() bool { return t != nil && t.voiceID() != "" }

// Model الموديل الي يشتغل فعلاً (بعد أي نزول).
func (t *ElevenLabsTTS) Model() string {
	if t == nil {
		return ""
	}
	if t.step.Load() >= 2 && t.fallback != "" {
		return t.fallback
	}
	return t.model
}

// SpeakText النص الي ينگال: نظيف ومقصوص.
func SpeakText(s string) string {
	// (ع 12-18) «بدون اخطاء بالكلام»: الأرقام والتواريخ والعملات والرموز كلام قبل المزوّد
	s = speakable(NormalizeSpeech(s))
	if r := []rune(s); len(r) > ttsMaxRunes {
		s = string(r[:ttsMaxRunes])
	}
	return strings.TrimSpace(s)
}

// Speak يرجّع mp3.
func (t *ElevenLabsTTS) Speak(ctx context.Context, text string) ([]byte, error) {
	if !t.Ready() {
		return nil, ErrTTSOff
	}
	text = SpeakText(text)
	if text == "" {
		return nil, errors.New("لا يوجد كلام ليُقال")
	}
	sum := sha256.Sum256([]byte(t.voiceID() + "|" + t.model + "|" + text))
	key := hex.EncodeToString(sum[:])
	t.mu.Lock()
	if b, ok := t.cache[key]; ok {
		t.mu.Unlock()
		return b, nil
	}
	t.mu.Unlock()
	b, err := t.speak(ctx, text, "", "", false)
	if err != nil {
		return nil, err
	}
	t.mu.Lock()
	if _, ok := t.cache[key]; !ok {
		t.cache[key] = b
		t.order = append(t.order, key)
		if len(t.order) > ttsCacheSize {
			delete(t.cache, t.order[0])
			t.order = t.order[1:]
		}
	}
	t.mu.Unlock()
	return b, nil
}
