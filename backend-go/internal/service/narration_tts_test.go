package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// ElevenLabs بالقراءة الطويلة: الجملة الي قبل والي بعد توصل (لاتصال النبرة)، والأرقام كلام.
func TestElevenNarrationStitching(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		if !strings.Contains(r.URL.RawQuery, "mp3_44100_128") {
			t.Errorf("القراءة الطويلة لازم بجودة أعلى: %s", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte("ID3mp3"))
	}))
	defer srv.Close()
	e := NewElevenLabsTTS("k", "v", "eleven_multilingual_v2").WithBase(srv.URL)
	if _, err := e.speak(context.Background(), "الإيراد 25,000 د.ع", "قبل", "بعد", true); err != nil {
		t.Fatal(err)
	}
	if got["text"] != "الإيراد خمسة وعشرون ألف دينار" || got["previous_text"] != "قبل" || got["next_text"] != "بعد" {
		t.Fatalf("الطلب: %+v", got)
	}
	// eleven_v3 ما يقبل الربط — ما ننرسله
	got = nil
	e3 := NewElevenLabsTTS("k", "v", "eleven_v3").WithBase(srv.URL)
	if _, err := e3.speak(context.Background(), "هلا", "قبل", "بعد", true); err != nil {
		t.Fatal(err)
	}
	if _, ok := got["previous_text"]; ok {
		t.Fatal("eleven_v3 انرسل إله previous_text")
	}
}

// السلسلة: المزوّد المفضّل أول، والفشل الدائم (4xx) يتجاوزه شوية، والمقطع ينحفظ على القرص.
func TestNarrationChain(t *testing.T) {
	calls := map[string]int{}
	elevenDown := true
	n := &NarrationTTS{dir: t.TempDir()}
	n.list = []narrator{
		{name: "elevenlabs", downUntil: new(time.Time), run: func(_ context.Context, text, _, _ string) ([]byte, string, error) {
			calls["elevenlabs"]++
			if elevenDown {
				return nil, "", errors.New("elevenlabs tts 401: bad key")
			}
			return []byte("E:" + text), "audio/mpeg", nil
		}},
		{name: "gemini", downUntil: new(time.Time), run: func(_ context.Context, text, _, _ string) ([]byte, string, error) {
			calls["gemini"]++
			return []byte("G:" + text), "audio/mpeg", nil
		}},
	}
	ctx := context.Background()
	a, err := n.Narrate(ctx, "مقطع أول", "", "", "elevenlabs")
	if err != nil || a.Provider != "gemini" || calls["elevenlabs"] != 1 {
		t.Fatalf("الاحتياط ما اشتغل: %+v %v %v", a, err, calls)
	}
	// المفتاح مرفوض = ما نعيد ElevenLabs لكل مقطع
	if _, err := n.Narrate(ctx, "مقطع ثاني", "", "", "elevenlabs"); err != nil || calls["elevenlabs"] != 1 {
		t.Fatalf("رجع جرّب مزوّد رافض: %v", calls)
	}
	// المحفوظ يرجع بلا أي طلب
	before := calls["gemini"]
	a, err = n.Narrate(ctx, "مقطع أول", "", "", "gemini")
	if err != nil || !a.Cached || calls["gemini"] != before || string(a.Data) != "G:مقطع أول" {
		t.Fatalf("الحفظ: %+v %v", a, err)
	}
	// المفضّل يبدي أول
	elevenDown = false
	*n.list[0].downUntil = time.Time{}
	a, _ = n.Narrate(ctx, "مقطع ثالث", "", "", "gemini")
	if a.Provider != "gemini" {
		t.Fatalf("المفضّل ما بدى أول: %s", a.Provider)
	}
	a, _ = n.Narrate(ctx, "مقطع رابع", "", "", "elevenlabs")
	if a.Provider != "elevenlabs" {
		t.Fatalf("المفضّل ما بدى أول: %s", a.Provider)
	}
}
