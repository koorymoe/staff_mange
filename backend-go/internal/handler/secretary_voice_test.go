package handler

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
	"staffmange-api/internal/middleware"
	"staffmange-api/internal/repository"
	"staffmange-api/internal/service"
)

// (دازاي 12-07) 🔊 /speak: ElevenLabs أول، وإذا فشل Gemini (wav)، وبلا مزوّد 404.
func TestSecretarySpeakFallback(t *testing.T) {
	elFail := false
	el := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if elFail {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte("ID3mp3"))
	}))
	defer el.Close()
	gm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"candidates": []any{map[string]any{"content": map[string]any{
			"parts": []any{map[string]any{"inlineData": map[string]any{"mimeType": "audio/L16;codec=pcm;rate=24000",
				"data": base64.StdEncoding.EncodeToString([]byte{1, 0, 2, 0})}}}}}}})
	}))
	defer gm.Close()
	call := func(h *SecretarySpeakHandler, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.Speak(w, httptest.NewRequest(http.MethodPost, "/api/secretary/speak", strings.NewReader(body)))
		return w
	}
	if w := call(NewSecretarySpeakHandler(service.NewTTSChain(nil, nil)), `{"text":"هلا"}`); w.Code != http.StatusNotFound {
		t.Fatalf("بلا مزوّد لازم 404: %d", w.Code)
	}
	h := NewSecretarySpeakHandler(service.NewTTSChain(
		service.NewElevenLabsTTS("k", "v", "").WithBase(el.URL),
		service.NewGeminiTTS("gk", "", "", 0).WithURL(gm.URL)))
	if w := call(h, `{"text":"  "}`); w.Code != http.StatusBadRequest {
		t.Fatalf("فاضي: %d", w.Code)
	}
	w := call(h, `{"text":"هلا سيدنا"}`)
	if w.Code != 200 || w.Header().Get("Content-Type") != "audio/mpeg" || w.Header().Get("X-TTS-Provider") != "elevenlabs" {
		t.Fatalf("ElevenLabs: %d %v", w.Code, w.Header())
	}
	elFail = true
	w = call(h, `{"text":"نص جديد"}`)
	if w.Code != 200 || w.Header().Get("Content-Type") != "audio/wav" || !bytes.HasPrefix(w.Body.Bytes(), []byte("RIFF")) {
		t.Fatalf("Gemini احتياط: %d %v", w.Code, w.Header())
	}
}

type voiceBrain struct{ last service.SecretaryTurn }

func (b *voiceBrain) Reply(_ context.Context, t service.SecretaryTurn) (*service.SecretaryResult, error) {
	b.last = t
	return &service.SecretaryResult{Reply: "تدلل سيدنا. هسه أحچي وياك بالصوت."}, nil
}

type fakeSTT struct{ text string }

func (f fakeSTT) Transcribe(context.Context, []byte, string) (string, error) { return f.text, nil }

// (دازاي 12-07) وضع الصوت ينحفظ بالقاعدة، والرد يحمل speak للبصمة ولطلب «احچي وياي».
// يحتاج TEST_DATABASE_URL (قاعدة خاصة).
func TestSecretaryVoiceMode_Live(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL")
	}
	db := sqlx.MustConnect("postgres", url)
	defer db.Close()
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	const me = "svm-owner"
	clean := func() { db.Exec(`DELETE FROM "Employee" WHERE id = $1`, me) }
	clean()
	defer clean()
	db.MustExec(`INSERT INTO "Employee" (id, name, role, status) VALUES ($1, 'مالك تجربة الصوت', 'OWNER', 'ACTIVE')`, me)

	repo := repository.NewSecretaryRepository(db)
	h := NewSecretaryHandler(repo, repository.NewEmployeeRepository(db), nil, nil, nil)
	brain := &voiceBrain{}
	h.SetBrain(brain)
	h.SetTTS(service.NewTTSChain(nil, service.NewGeminiTTS("gk", "", "", 0)))
	stt := &fakeSTT{}
	h.SetSTT(stt)
	h.SetVoiceProviders("fake", []service.NamedSTT{{Name: "fake", P: stt}}, nil)
	as := func(r *http.Request) *http.Request {
		return r.WithContext(context.WithValue(r.Context(), middleware.ContextEmployeeID, me))
	}
	type reply struct {
		Speak     bool     `json:"speak"`
		VoiceMode bool     `json:"voiceMode"`
		Speech    []string `json:"speech"`
		Reply     string   `json:"reply"`
	}
	sendText := func(text string) reply {
		t.Helper()
		b, _ := json.Marshal(map[string]string{"text": text})
		w := httptest.NewRecorder()
		h.Message(w, as(httptest.NewRequest(http.MethodPost, "/api/secretary/message", bytes.NewReader(b))))
		if w.Code != 200 {
			t.Fatalf("message %q: %d %s", text, w.Code, w.Body.String())
		}
		var out reply
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return out
	}
	sendVoice := func(transcript string) reply {
		t.Helper()
		stt.text = transcript
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		fw, _ := mw.CreateFormFile("file", "voice")
		_, _ = fw.Write(append([]byte("RIFF\x24\x00\x00\x00WAVEfmt "), make([]byte, 64)...))
		_ = mw.Close()
		r := httptest.NewRequest(http.MethodPost, "/api/secretary/message", &body)
		r.Header.Set("Content-Type", mw.FormDataContentType())
		w := httptest.NewRecorder()
		h.Message(w, as(r))
		if w.Code != 200 {
			t.Fatalf("voice %q: %d %s", transcript, w.Code, w.Body.String())
		}
		var out reply
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return out
	}
	getMode := func() map[string]any {
		w := httptest.NewRecorder()
		h.VoiceMode(w, as(httptest.NewRequest(http.MethodGet, "/api/secretary/voice-mode", nil)))
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return out
	}

	// كتابة عادية = بلا صوت
	if r := sendText("شكو ماكو اليوم؟"); r.Speak || r.VoiceMode || len(r.Speech) != 0 || brain.last.Voice {
		t.Fatalf("الكتابة العادية بلا صوت: %+v", r)
	}
	// بصمة = الجواب صوت، بلا ما يتشغّل الوضع
	if r := sendVoice("شنو صار بحجز الكرادة"); !r.Speak || r.VoiceMode || len(r.Speech) == 0 || !brain.last.Voice || brain.last.VoiceMode {
		t.Fatalf("البصمة جوابها صوت: %+v", r)
	}
	if repo.VoiceMode(me) {
		t.Fatal("البصمة لحالها ما تشغّل الوضع")
	}
	// «احچي وياي بالصوت» بالكتابة = يتشغّل وينحفظ ويضل
	if r := sendText("احچي ويّاي بالصوت"); !r.Speak || !r.VoiceMode || !brain.last.VoiceMode {
		t.Fatalf("طلب الصوت: %+v", r)
	}
	if !repo.VoiceMode(me) {
		t.Fatal("وضع الصوت لازم ينحفظ")
	}
	if r := sendText("شكد عدنا حجوزات باچر؟"); !r.Speak || !r.VoiceMode {
		t.Fatalf("الوضع يضل شغّال للرسائل الجاية: %+v", r)
	}
	if m := getMode(); m["voiceMode"] != true || m["tts"] == nil {
		t.Fatalf("GET voice-mode: %v", m)
	}
	// «بس كتابة» بالبصمة = يطفي، وحتى جواب هالبصمة كتابة
	if r := sendVoice("بس كتابة"); r.Speak || r.VoiceMode {
		t.Fatalf("بس كتابة: %+v", r)
	}
	if repo.VoiceMode(me) {
		t.Fatal("الإطفاء لازم ينحفظ")
	}
	// «خليني اسمع صوتك» بالبصمة = يتشغّل
	if r := sendVoice("خلّيني أسمع صوتك"); !r.Speak || !r.VoiceMode {
		t.Fatalf("طلب صوت بالبصمة: %+v", r)
	}
	// الزر: PUT يطفي
	w := httptest.NewRecorder()
	h.SetVoiceMode(w, as(httptest.NewRequest(http.MethodPut, "/api/secretary/voice-mode", strings.NewReader(`{"on":false}`))))
	if w.Code != 200 || repo.VoiceMode(me) {
		t.Fatalf("PUT off: %d %v", w.Code, repo.VoiceMode(me))
	}
	w = httptest.NewRecorder()
	h.SetVoiceMode(w, as(httptest.NewRequest(http.MethodPut, "/api/secretary/voice-mode", strings.NewReader(`{}`))))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("بلا on لازم 400: %d", w.Code)
	}
	if m := getMode(); m["voiceMode"] != false {
		t.Fatalf("بعد الإطفاء: %v", m)
	}
	// كل مدير بوضعه — غيره ما يتأثر
	if repo.VoiceMode("svm-nobody") {
		t.Fatal("ماكو سطر = مطفي")
	}
}
