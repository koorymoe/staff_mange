package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func fakeGeminiTTS(t *testing.T, pcm []byte, calls *int32, status int) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(calls, 1)
		if r.Header.Get("x-goog-api-key") != "gk" {
			w.WriteHeader(401)
			return
		}
		if status != 0 {
			w.WriteHeader(status)
			return
		}
		var in struct {
			Contents []struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"contents"`
			GenerationConfig struct {
				ResponseModalities []string `json:"responseModalities"`
				SpeechConfig       struct {
					VoiceConfig struct {
						PrebuiltVoiceConfig struct {
							VoiceName string `json:"voiceName"`
						} `json:"prebuiltVoiceConfig"`
					} `json:"voiceConfig"`
				} `json:"speechConfig"`
			} `json:"generationConfig"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if len(in.GenerationConfig.ResponseModalities) != 1 || in.GenerationConfig.ResponseModalities[0] != "AUDIO" ||
			in.GenerationConfig.SpeechConfig.VoiceConfig.PrebuiltVoiceConfig.VoiceName != "Charon" ||
			len(in.Contents) != 1 || strings.ContainsAny(in.Contents[0].Parts[0].Text, "*🙂") {
			w.WriteHeader(400)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"candidates": []any{map[string]any{"content": map[string]any{
			"parts": []any{map[string]any{"inlineData": map[string]any{"mimeType": "audio/L16;codec=pcm;rate=24000",
				"data": base64.StdEncoding.EncodeToString(pcm)}}}}}}})
	}))
}

// (دازاي 12-07) صوت Gemini: PCM خام يتلف WAV صحيح (ترويسة 44 بايت، 24kHz، 16-bit، mono).
func TestGeminiTTSWav(t *testing.T) {
	if NewGeminiTTS("", "", "", 0) != nil {
		t.Fatal("بلا مفتاح = مطفي")
	}
	pcm := make([]byte, 4800) // 0.1 ثانية
	for i := range pcm {
		pcm[i] = byte(i)
	}
	var calls int32
	srv := fakeGeminiTTS(t, pcm, &calls, 0)
	defer srv.Close()
	g := NewGeminiTTS("gk", "", "", 0).WithURL(srv.URL)
	if g.model != "gemini-2.5-flash-preview-tts" || g.voice != "Charon" {
		t.Fatalf("الافتراضي: %s %s", g.model, g.voice)
	}
	for i := 0; i < 2; i++ {
		wav, err := g.Speak(context.Background(), "**هلا** سيدنا 🙂")
		if err != nil {
			t.Fatal(err)
		}
		checkWav(t, wav, pcm, 24000)
	}
	if calls != 1 {
		t.Fatalf("نفس النص ينحفظ — الطلبات %d", calls)
	}
}

func checkWav(t *testing.T, wav, pcm []byte, rate int) {
	t.Helper()
	if len(wav) != 44+len(pcm) || string(wav[0:4]) != "RIFF" || string(wav[8:12]) != "WAVE" ||
		string(wav[12:16]) != "fmt " || string(wav[36:40]) != "data" {
		t.Fatalf("ترويسة WAV غلط: %q", wav[:44])
	}
	le32 := func(o int) int { return int(binary.LittleEndian.Uint32(wav[o:])) }
	le16 := func(o int) int { return int(binary.LittleEndian.Uint16(wav[o:])) }
	if le32(4) != 36+len(pcm) || le32(16) != 16 || le16(20) != 1 || le16(22) != 1 ||
		le32(24) != rate || le32(28) != rate*2 || le16(32) != 2 || le16(34) != 16 || le32(40) != len(pcm) {
		t.Fatalf("حقول WAV غلط")
	}
	if !bytes.Equal(wav[44:], pcm) {
		t.Fatal("الصوت نفسه تغيّر")
	}
}

func TestPCMToWAVOddLength(t *testing.T) {
	w := PCMToWAV([]byte{1, 2, 3}, 16000, 1, 16)
	checkWav(t, w, []byte{1, 2}, 16000)
}

func TestGeminiTTSDailyCap(t *testing.T) {
	var calls int32
	srv := fakeGeminiTTS(t, []byte{0, 0}, &calls, 0)
	defer srv.Close()
	g := NewGeminiTTS("gk", "", "", 1).WithURL(srv.URL)
	if _, err := g.Speak(context.Background(), "أول"); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Speak(context.Background(), "أول"); err != nil {
		t.Fatal("المحفوظ ما ينحسب من السقف")
	}
	if _, err := g.Speak(context.Background(), "ثاني"); !errors.Is(err, ErrGeminiTTSCap) {
		t.Fatalf("السقف لازم يوقف: %v", err)
	}
}

// ElevenLabs أول، وإذا فشل أو مو مربوط Gemini — ولا واحد = ErrTTSOff.
func TestTTSChainFallback(t *testing.T) {
	var elCalls, gCalls int32
	elOK := true
	el := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&elCalls, 1)
		if !elOK {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte("MP3"))
	}))
	defer el.Close()
	gs := fakeGeminiTTS(t, []byte{1, 0, 2, 0}, &gCalls, 0)
	defer gs.Close()

	if NewTTSChain(nil, nil).Enabled() {
		t.Fatal("بلا مزوّد = مطفي")
	}
	if _, err := NewTTSChain(nil, nil).Speak(context.Background(), "هلا"); !errors.Is(err, ErrTTSOff) {
		t.Fatalf("بلا مزوّد: %v", err)
	}
	if st := NewTTSChain(nil, NewGeminiTTS("gk", "", "", 0)).Status(); st["elevenlabs"] || !st["gemini"] {
		t.Fatalf("الحالة: %v", st)
	}

	chain := NewTTSChain(NewElevenLabsTTS("k", "v", "").WithBase(el.URL), NewGeminiTTS("gk", "", "", 0).WithURL(gs.URL))
	a, err := chain.Speak(context.Background(), "هلا سيدنا")
	if err != nil || a.Provider != "elevenlabs" || a.ContentType != "audio/mpeg" || string(a.Data) != "MP3" || gCalls != 0 {
		t.Fatalf("ElevenLabs أول: %+v %v (gemini %d)", a, err, gCalls)
	}
	elOK = false
	a, err = chain.Speak(context.Background(), "نص ثاني")
	if err != nil || a.Provider != "gemini" || a.ContentType != "audio/wav" || string(a.Data[:4]) != "RIFF" || gCalls != 1 {
		t.Fatalf("فشل ElevenLabs = Gemini: %+v %v", a, err)
	}
	// Gemini بس (ElevenLabs مو مربوط)
	only := NewTTSChain(nil, NewGeminiTTS("gk", "", "", 0).WithURL(gs.URL))
	if a, err := only.Speak(context.Background(), "ثالث"); err != nil || a.Provider != "gemini" {
		t.Fatalf("Gemini بس: %+v %v", a, err)
	}
	// الاثنين فشلوا = خطأ واضح بلا مفاتيح
	var bad int32
	gbad := fakeGeminiTTS(t, nil, &bad, http.StatusInternalServerError)
	defer gbad.Close()
	both := NewTTSChain(NewElevenLabsTTS("secret-el", "v", "").WithBase(el.URL), NewGeminiTTS("gk", "", "", 0).WithURL(gbad.URL))
	_, err = both.Speak(context.Background(), "رابع")
	if err == nil || errors.Is(err, ErrTTSOff) || strings.Contains(err.Error(), "secret-el") || strings.Contains(err.Error(), "gk") {
		t.Fatalf("الفشل الكامل: %v", err)
	}
}

// (مراجعة 12-07) ElevenLabs إذا علّگ ما ياكل كل الوقت — Gemini يلحگ يحچي.
func TestTTSChainSlowPrimary(t *testing.T) {
	old := ttsProviderWait
	ttsProviderWait = 100 * time.Millisecond
	defer func() { ttsProviderWait = old }()
	release := make(chan struct{})
	el := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer el.Close()
	defer close(release)
	var gCalls int32
	gs := fakeGeminiTTS(t, []byte{1, 0}, &gCalls, 0)
	defer gs.Close()
	chain := NewTTSChain(NewElevenLabsTTS("k", "v", "").WithBase(el.URL), NewGeminiTTS("gk", "", "", 0).WithURL(gs.URL))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	a, err := chain.Speak(ctx, "هلا")
	if err != nil || a.Provider != "gemini" {
		t.Fatalf("البطيء لازم ينطفر: %+v %v", a, err)
	}
}
