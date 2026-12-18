package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ═══ 🔊 صوت كمال الاحتياطي — Gemini TTS (دازاي 12-07) ═══
// ElevenLabs يبقى الأساسي. إذا مو مربوط أو فشل، نحچي بـGemini بنفس مفتاح GEMINI_API_KEY.
// Gemini يرجّع PCM خام (16-bit mono 24kHz) بـbase64 — نلفّه WAV حتى المتصفح يشغّله.
// سقف يومي (GEMINI_DAILY_CAP) حتى الصوت ما ياكل الفاتورة.

const geminiTTSStyle = "Read the following Arabic text aloud in a calm, clear, natural Iraqi (Baghdadi) male voice, at a normal pace. Read it exactly as written, do not add anything:\n"

var ErrGeminiTTSCap = errors.New("خلص سقف صوت Gemini لليوم")

type GeminiTTS struct {
	key, model, voice, url string
	style                  string // تعليمات الأسلوب قبل النص (القراءة الطويلة تبدّلها)
	http                   *http.Client
	cap                    int
	mu                     sync.Mutex
	day                    string
	used                   int
	cache                  map[string][]byte
	order                  []string
}

// NewGeminiTTS nil إذا ماكو مفتاح. dailyCap ≤ 0 = بلا سقف.
func NewGeminiTTS(key, model, voice string, dailyCap int) *GeminiTTS {
	if strings.TrimSpace(key) == "" {
		return nil
	}
	if model == "" {
		model = "gemini-2.5-flash-preview-tts"
	}
	if voice == "" {
		voice = "Charon" // صوت رجالي هادي
	}
	return &GeminiTTS{key: key, model: model, voice: voice, cap: dailyCap, style: geminiTTSStyle,
		url:  "https://generativelanguage.googleapis.com/v1beta/models/" + model + ":generateContent",
		http: &http.Client{Timeout: 45 * time.Second}, cache: map[string][]byte{}}
}

func (g *GeminiTTS) take() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.cap <= 0 {
		return true
	}
	day := time.Now().In(debriefLoc).Format("2006-01-02")
	if day != g.day {
		g.day, g.used = day, 0
	}
	if g.used >= g.cap {
		return false
	}
	g.used++
	return true
}

var pcmRateRe = regexp.MustCompile(`rate=(\d+)`)

// Speak يرجّع WAV.
func (g *GeminiTTS) Speak(ctx context.Context, text string) ([]byte, error) {
	if g == nil {
		return nil, ErrTTSOff
	}
	text = SpeakText(text)
	if text == "" {
		return nil, errors.New("لا يوجد كلام ليُقال")
	}
	sum := sha256.Sum256([]byte(g.voice + "|" + g.model + "|" + g.style + "|" + text))
	key := hex.EncodeToString(sum[:])
	g.mu.Lock()
	if b, ok := g.cache[key]; ok {
		g.mu.Unlock()
		return b, nil
	}
	g.mu.Unlock()
	if !g.take() {
		return nil, ErrGeminiTTSCap
	}
	body, _ := json.Marshal(map[string]any{
		"contents": []any{map[string]any{"parts": []any{map[string]any{"text": g.style + text}}}},
		"generationConfig": map[string]any{
			"responseModalities": []string{"AUDIO"},
			"speechConfig": map[string]any{"voiceConfig": map[string]any{
				"prebuiltVoiceConfig": map[string]any{"voiceName": g.voice}}},
		},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", g.key)
	resp, err := g.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("gemini tts %d", resp.StatusCode)
	}
	var out struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					InlineData *struct {
						MimeType string `json:"mimeType"`
						Data     string `json:"data"`
					} `json:"inlineData"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || len(out.Candidates) == 0 {
		return nil, errors.New("gemini tts: رد فارغ")
	}
	var pcm []byte
	rate := 24000
	for _, p := range out.Candidates[0].Content.Parts {
		if p.InlineData == nil || p.InlineData.Data == "" {
			continue
		}
		b, err := base64.StdEncoding.DecodeString(p.InlineData.Data)
		if err != nil {
			return nil, errors.New("gemini tts: صوت تالف")
		}
		if m := pcmRateRe.FindStringSubmatch(p.InlineData.MimeType); m != nil {
			if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
				rate = n
			}
		}
		pcm = append(pcm, b...)
	}
	if len(pcm) == 0 {
		return nil, errors.New("gemini tts: لا يوجد صوت")
	}
	wav := PCMToWAV(pcm, rate, 1, 16)
	g.mu.Lock()
	if _, ok := g.cache[key]; !ok {
		g.cache[key] = wav
		g.order = append(g.order, key)
		if len(g.order) > ttsCacheSize {
			delete(g.cache, g.order[0])
			g.order = g.order[1:]
		}
	}
	g.mu.Unlock()
	return wav, nil
}

// PCMToWAV يلف PCM خام (little-endian) بترويسة WAV القياسية (44 بايت).
func PCMToWAV(pcm []byte, sampleRate, channels, bits int) []byte {
	if len(pcm)%2 == 1 && bits == 16 {
		pcm = pcm[:len(pcm)-1]
	}
	blockAlign := channels * bits / 8
	var b bytes.Buffer
	b.Grow(44 + len(pcm))
	b.WriteString("RIFF")
	_ = binary.Write(&b, binary.LittleEndian, uint32(36+len(pcm)))
	b.WriteString("WAVE")
	b.WriteString("fmt ")
	_ = binary.Write(&b, binary.LittleEndian, uint32(16))
	_ = binary.Write(&b, binary.LittleEndian, uint16(1)) // PCM
	_ = binary.Write(&b, binary.LittleEndian, uint16(channels))
	_ = binary.Write(&b, binary.LittleEndian, uint32(sampleRate))
	_ = binary.Write(&b, binary.LittleEndian, uint32(sampleRate*blockAlign))
	_ = binary.Write(&b, binary.LittleEndian, uint16(blockAlign))
	_ = binary.Write(&b, binary.LittleEndian, uint16(bits))
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, uint32(len(pcm)))
	b.Write(pcm)
	return b.Bytes()
}

// ═══ سلسلة الصوت: ElevenLabs أول، وبعده Gemini ═══

type speechProvider interface {
	Speak(ctx context.Context, text string) ([]byte, error)
}

type namedSpeech struct {
	name, contentType string
	p                 speechProvider
	// ready nil = جاهز دائماً (ElevenLabs بلا صوت مختار = يتجاوز).
	ready func() bool
}

// SpeechAudio صوت جاهز ويا نوعه ومنو سوّاه.
type SpeechAudio struct {
	Data        []byte
	ContentType string
	Provider    string
}

// ttsProviderWait أطول انتظار لمزوّد وراه احتياط.
var ttsProviderWait = 20 * time.Second

// TTSChain كل مزوّدات الصوت المربوطة بالترتيب.
type TTSChain struct {
	list   []namedSpeech
	el     *ElevenLabsTTS
	gemini bool
}

// NewTTSChain أي واحد nil ينشال من السلسلة.
func NewTTSChain(eleven *ElevenLabsTTS, gemini *GeminiTTS) *TTSChain {
	c := &TTSChain{}
	if eleven != nil {
		c.list = append(c.list, namedSpeech{"elevenlabs", "audio/mpeg", eleven, eleven.Ready})
		c.el = eleven
	}
	if gemini != nil {
		c.list = append(c.list, namedSpeech{"gemini", "audio/wav", gemini, nil})
		c.gemini = true
	}
	return c
}

// Enabled أكو مزوّد واحد على الأقل.
func (c *TTSChain) Enabled() bool {
	if c == nil {
		return false
	}
	for _, p := range c.list {
		if p.ready == nil || p.ready() {
			return true
		}
	}
	return false
}

// Status للعرض بـ/api/ai/status — شغّال/مطفي بس.
func (c *TTSChain) Status() map[string]bool {
	if c == nil {
		return map[string]bool{"elevenlabs": false, "gemini": false}
	}
	return map[string]bool{"elevenlabs": c.el.Ready(), "gemini": c.gemini}
}

// Speak يجرب بالترتيب، وأول واحد ينجح يرجع.
func (c *TTSChain) Speak(ctx context.Context, text string) (*SpeechAudio, error) {
	if !c.Enabled() {
		return nil, ErrTTSOff
	}
	list := make([]namedSpeech, 0, len(c.list))
	for _, p := range c.list {
		if p.ready == nil || p.ready() {
			list = append(list, p)
		}
	}
	var errs []string
	for i, p := range list {
		if ctx.Err() != nil {
			break
		}
		// (مراجعة 12-07) الأول ما ياكل كل الوقت: إذا علّگ، الاحتياط يلحگ يحچي
		pctx, cancel := ctx, context.CancelFunc(func() {})
		if i < len(list)-1 {
			pctx, cancel = context.WithTimeout(ctx, ttsProviderWait)
		}
		b, err := p.p.Speak(pctx, text)
		cancel()
		if err == nil && len(b) > 0 {
			return &SpeechAudio{Data: b, ContentType: p.contentType, Provider: p.name}, nil
		}
		if err == nil {
			err = errors.New("صوت فارغ")
		}
		errs = append(errs, p.name+": "+err.Error())
	}
	return nil, fmt.Errorf("كل مزوّدات الصوت فشلت (%s)", strings.Join(errs, "؛ "))
}

// WithBase يوجّه ElevenLabs لعنوان ثاني (للاختبار بخادم وهمي).
func (t *ElevenLabsTTS) WithBase(u string) *ElevenLabsTTS {
	if t != nil {
		t.base = u
	}
	return t
}

// WithURL يوجّه Gemini TTS لعنوان ثاني (للاختبار بخادم وهمي).
func (g *GeminiTTS) WithURL(u string) *GeminiTTS {
	if g != nil {
		g.url = u
	}
	return g
}
