package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
)

type fakeEar string

func (f fakeEar) Transcribe(context.Context, []byte, string) (string, error) { return string(f), nil }

// (ع 12-18) الأذن الأساسية: اختيار المالك ← Scribe إذا مربوط ← اختيار الخادم ← أول واحد.
func TestEarsPrimary(t *testing.T) {
	all := []NamedSTT{{Name: "gemini", P: fakeEar("g")}, {Name: "deepgram", P: fakeEar("d")}, {Name: "elevenlabs", P: fakeEar("e")}}
	s := NewVoiceSettings(nil, "")
	e := NewEars(all, "gemini", s)
	if e.Primary() != "elevenlabs" || e.Chain()[0].Name != "elevenlabs" || len(e.Chain()) != 3 {
		t.Fatalf("التلقائي لازم Scribe: %s", e.Primary())
	}
	if err := s.SetEar("deepgram", ""); err != nil {
		t.Fatal(err)
	}
	if e.Primary() != "deepgram" || e.Chain()[0].Name != "deepgram" {
		t.Fatalf("اختيار المالك ما انطبق: %s", e.Primary())
	}
	_ = s.SetEar("soniox", "") // مو مربوط = يرجع للتلقائي
	if e.Primary() != "elevenlabs" {
		t.Fatalf("أذن مو مربوطة لازم تنتجاوز: %s", e.Primary())
	}
	noEleven := NewEars(all[:2], "deepgram", NewVoiceSettings(nil, ""))
	if noEleven.Primary() != "deepgram" {
		t.Fatalf("بلا Scribe = اختيار الخادم: %s", noEleven.Primary())
	}
	if NewEars(nil, "gemini", nil).Primary() != "" || (*Ears)(nil).Chain() != nil {
		t.Fatal("بلا مزوّدات = فاضي")
	}
}

// الصوت: اختيار المالك يغلب صوت الخادم، وبلا الاثنين ElevenLabs يتجاوز (Ready=false).
func TestVoiceSettingsVoice(t *testing.T) {
	s := NewVoiceSettings(nil, "envVoice123")
	el := NewElevenLabsTTSFor("k", "", s)
	if !el.Ready() || el.voiceID() != "envVoice123" {
		t.Fatal("صوت الخادم لازم يشتغل")
	}
	_ = s.SetVoice("libVoice456", "صوت", "")
	if el.voiceID() != "libVoice456" {
		t.Fatal("اختيار المالك ما انطبق")
	}
	_ = s.SetVoice("", "", "")
	if el.voiceID() != "envVoice123" {
		t.Fatal("الرجوع لصوت الخادم")
	}
	none := NewElevenLabsTTSFor("k", "", NewVoiceSettings(nil, ""))
	if none.Ready() {
		t.Fatal("بلا صوت = مو جاهز")
	}
	if c := NewTTSChain(none, nil); c.Enabled() || c.Status()["elevenlabs"] {
		t.Fatal("سلسلة بلا صوت لازم مطفية")
	}
	if _, err := NewTTSChain(none, nil).Speak(context.Background(), "هلا"); err != ErrTTSOff {
		t.Fatalf("لازم ErrTTSOff: %v", err)
	}
}

// v4 انرفض؟ ينزل درجة: بلا إعدادات ← الموديل السابق، ويتذكّر.
func TestElevenTTSModelLadder(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	reject := map[string]bool{"eleven_v4_turbo": true}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		m, _ := in["model_id"].(string)
		_, full := in["voice_settings"]
		mu.Lock()
		seen = append(seen, m+map[bool]string{true: "+", false: "-"}[full])
		mu.Unlock()
		if reject[m] {
			w.WriteHeader(400)
			_, _ = w.Write([]byte(`{"detail":"model not allowed"}`))
			return
		}
		_, _ = w.Write([]byte("MP3:" + m))
	}))
	defer srv.Close()
	e := NewElevenLabsTTS("k", "v1234567", "").WithBase(srv.URL)
	if e.model != TTSReplyModel || e.fallback != "eleven_flash_v2_5" {
		t.Fatalf("الافتراضي لازم v4 Turbo: %s/%s", e.model, e.fallback)
	}
	b, err := e.Speak(context.Background(), "هلا")
	if err != nil || string(b) != "MP3:eleven_flash_v2_5" {
		t.Fatalf("النزول ما اشتغل: %q %v", b, err)
	}
	if strings.Join(seen, ",") != "eleven_v4_turbo+,eleven_v4_turbo-,eleven_flash_v2_5+" || e.Model() != "eleven_flash_v2_5" {
		t.Fatalf("الدرجات: %v (%s)", seen, e.Model())
	}
	seen = nil
	if _, err := e.Speak(context.Background(), "شلونك"); err != nil || strings.Join(seen, ",") != "eleven_flash_v2_5+" {
		t.Fatalf("لازم يتذكّر الدرجة الي نجحت: %v %v", seen, err)
	}
	// المفتاح مرفوض (401) = ما ينزل درجة
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(401) }))
	defer bad.Close()
	e2 := NewElevenLabsTTS("k", "v1234567", "").WithBase(bad.URL)
	if _, err := e2.Speak(context.Background(), "هلا"); err == nil || e2.step.Load() != 0 {
		t.Fatalf("401 ما لازم ينزل: %v", err)
	}
}

// Scribe v3 انرفض؟ نفس البصمة بـv2، ويتذكّر.
func TestElevenSTTFallback(t *testing.T) {
	var models []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseMultipartForm(1 << 20)
		m := r.FormValue("model_id")
		models = append(models, m)
		if m == "scribe_v3" {
			w.WriteHeader(422)
			return
		}
		_, _ = w.Write([]byte(`{"text":"هلا كمال"}`))
	}))
	defer srv.Close()
	e := NewElevenLabsSTT("k", "")
	e.url = srv.URL
	if e.Model() != "scribe_v3" {
		t.Fatalf("الافتراضي لازم scribe_v3: %s", e.Model())
	}
	txt, err := e.Transcribe(context.Background(), []byte("mp3"), "audio/mpeg")
	if err != nil || txt != "هلا كمال" || e.Model() != "scribe_v2" {
		t.Fatalf("النزول: %q %v %s", txt, err, e.Model())
	}
	models = nil
	_, _ = e.Transcribe(context.Background(), []byte("mp3"), "audio/mpeg")
	if strings.Join(models, ",") != "scribe_v2" {
		t.Fatalf("لازم يتذكّر: %v", models)
	}
}

// المكتبة: عربي بس، الأصوات بسعر خاص ما تطلع، والعينة من تخزين ElevenLabs بس.
func TestElevenVoicesSearch(t *testing.T) {
	var q string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/v1/shared-voices"):
			q = r.URL.RawQuery
			_, _ = io.WriteString(w, `{"has_more":true,"voices":[
				{"voice_id":"abcdEFGH1234","public_owner_id":"owner1234567","name":"Ahmed","gender":"male","accent":"iraqi","preview_url":"https://storage.googleapis.com/eleven-public-prod/x.mp3","rate":1},
				{"voice_id":"pricy1234567","public_owner_id":"owner1234567","name":"Pricy","rate":2},
				{"voice_id":"evil12345678","public_owner_id":"owner1234567","name":"Evil","preview_url":"https://evil.example.com/a.mp3"},
				{"voice_id":"bad/id","public_owner_id":"owner1234567","name":"Bad"}]}`)
		case r.URL.Path == "/v1/voices/add/owner1234567/abcdEFGH1234":
			_, _ = io.WriteString(w, `{"voice_id":"added123456789"}`)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	v := NewElevenVoices("k").WithBase(srv.URL)
	list, more, err := v.Search(context.Background(), VoiceQuery{Gender: "male", Search: "x&y=1"})
	if err != nil || !more {
		t.Fatalf("Search: %v", err)
	}
	if !strings.Contains(q, "language=ar") || !strings.Contains(q, "gender=male") || strings.Contains(q, "search=") {
		t.Fatalf("الفلاتر: %s", q)
	}
	if len(list) != 2 || list[0].Name != "Ahmed" || !list[0].Preview || list[1].Name != "Evil" {
		t.Fatalf("القائمة: %+v", list)
	}
	if _, _, err := v.Preview(context.Background(), "evil12345678"); err == nil {
		t.Fatal("عينة من خارج ElevenLabs لازم تنرفض")
	}
	if _, _, err := v.Preview(context.Background(), "unknown12345"); err == nil {
		t.Fatal("صوت مو بالتصفح = ماكو عينة")
	}
	id, err := v.Add(context.Background(), "owner1234567", "abcdEFGH1234", "كمال")
	if err != nil || id != "added123456789" {
		t.Fatalf("Add: %s %v", id, err)
	}
	if _, err := v.Add(context.Background(), "owner/../x", "abcdEFGH1234", ""); err == nil {
		t.Fatal("معرّف صاحب غلط لازم ينرفض")
	}
	if NewElevenVoices("") != nil {
		t.Fatal("بلا مفتاح = nil")
	}
}

// الحفظ بالقاعدة ويرجع بعد إعادة التشغيل.
func TestVoiceSettings_Live(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer db.Close()
	var before struct {
		Ear, VoiceID, VoiceName string
		Had                     bool
	}
	if err := db.QueryRow(`SELECT ear, "voiceId", "voiceName" FROM "AiVoiceSetting" WHERE key = 'main'`).Scan(&before.Ear, &before.VoiceID, &before.VoiceName); err == nil {
		before.Had = true
	}
	defer func() {
		if before.Had {
			db.Exec(`UPDATE "AiVoiceSetting" SET ear = $1, "voiceId" = $2, "voiceName" = $3 WHERE key = 'main'`, before.Ear, before.VoiceID, before.VoiceName)
		} else {
			db.Exec(`DELETE FROM "AiVoiceSetting" WHERE key = 'main'`)
		}
	}()
	s := NewVoiceSettings(db, "env1234567")
	if err := s.SetEar("deepgram", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.SetVoice("lib12345678", "صوت تجربة", ""); err != nil {
		t.Fatal(err)
	}
	again := NewVoiceSettings(db, "env1234567")
	if err := again.Load(); err != nil {
		t.Fatal(err)
	}
	if again.Ear() != "deepgram" || again.VoiceID() != "lib12345678" {
		t.Fatalf("ما انحفظ: %s %s", again.Ear(), again.VoiceID())
	}
	if _, n := again.Chosen(); n != "صوت تجربة" {
		t.Fatalf("الاسم: %s", n)
	}
	_ = again.SetVoice("", "", "")
	if again.VoiceID() != "env1234567" {
		t.Fatal("الرجوع لصوت الخادم")
	}
}

type errEar struct{ err error }

func (e errEar) Transcribe(context.Context, []byte, string) (string, error) { return "", e.err }

// (ع 12-18 «ليش ميفهم البصمة؟») كل أذن تحفظ آخر نجاح وآخر فشل ونوعه.
func TestEarHealth(t *testing.T) {
	for msg, kind := range map[string]string{
		"elevenlabs 401: invalid api key":  "key",
		"gemini 403":                       "key",
		"gemini 429":                       "quota",
		"تجاوز المهلة (25s)":               "timeout",
		"elevenlabs: ما فهم الصوت":         "empty",
		"elevenlabs 422: bad model":        "model",
		"gemini 503":                       "network",
		"dial tcp: lookup x: no such host": "network",
		"شي ثاني":                          "other",
	} {
		if got := EarFailKind(errors.New(msg)); got != kind {
			t.Errorf("%q = %s، المتوقع %s", msg, got, kind)
		}
	}
	chain := []NamedSTT{
		{Name: "t-bad", P: errEar{errors.New("gemini 401")}},
		{Name: "t-empty", P: fakeEar("  ")},
		{Name: "t-good", P: fakeEar("هلا")},
	}
	txt, name, err := TranscribeChain(context.Background(), chain, []byte("x"), "audio/mpeg")
	if err != nil || txt != "هلا" || name != "t-good" {
		t.Fatalf("السلسلة: %q %s %v", txt, name, err)
	}
	h := EarHealth()
	if h["t-bad"].Kind != "key" || h["t-bad"].LastFail == nil || h["t-bad"].Fails != 1 {
		t.Fatalf("الفشل ما انحفظ: %+v", h["t-bad"])
	}
	if h["t-empty"].Kind != "empty" || h["t-good"].LastOK == nil || h["t-good"].OK != 1 || h["t-good"].LastFail != nil {
		t.Fatalf("الحالة: %+v %+v", h["t-empty"], h["t-good"])
	}
}
