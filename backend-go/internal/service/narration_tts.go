package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ═══ 🎧 صوت كمال للقراءة الطويلة (ع 12-18) ═══
// «اريدها بصوت حلو وواضح… ملخصات طويله مدتها مثلا 40 دقيقه… بدون اخطاء بالكلام».
// الرد القصير يمر بـTTSChain (أسرع موديل). القراءة الطويلة تمر من هنا:
//   - موديل أعلى جودة (ElevenLabs Multilingual v2 «الأثبت بالقراءات الطويلة»، وGemini بأسلوب مذيع).
//   - ElevenLabs يستلم الجملة الي قبل والي بعد (previous_text/next_text) حتى نبرة المقاطع تتصل.
//   - نفس المزوّد يكمل للآخر (prefer) حتى الصوت ما يتبدّل بنص الملخص.
//   - كل مقطع ينحفظ على القرص: الإعادة والتقديم والرجوع ببلاش وبلا انتظار.
//   - إذا مزوّد فشل يعيد مرة بعد ثانيتين قبل ما ينتقل للاحتياط.

// NarrationAudio مقطع صوت جاهز.
type NarrationAudio struct {
	Data        []byte
	ContentType string
	Provider    string
	Cached      bool
}

type narrator struct {
	name string
	run  func(ctx context.Context, text, prev, next string) ([]byte, string, error)
	// ready nil = جاهز دائماً؛ وإلا المزوّد يتجاوز بلا محاولة (مثلاً ماكو صوت مختار).
	ready func() bool
	// downUntil: المزوّد رفض الطلب نفسه (مفتاح، موديل، صلاحية) — نتجاوزه شوية بدل ما نعيد كل مقطع
	downUntil *time.Time
}

var ttsStatusRe = regexp.MustCompile(`tts (\d{3})`)

// permanentTTSError رفض ما تفيده الإعادة (4xx غير 408/429).
func permanentTTSError(err error) bool {
	m := ttsStatusRe.FindStringSubmatch(err.Error())
	if m == nil {
		return false
	}
	code, _ := strconv.Atoi(m[1])
	return code >= 400 && code < 500 && code != 408 && code != 429
}

// NarrationTTS سلسلة القراءة الطويلة.
type NarrationTTS struct {
	list []narrator
	dir  string
	mu   sync.Mutex
	el *ElevenLabsTTS
	// tag الصوت والموديل الحاليين — يدخلن بمفتاح الحفظ حتى تبديل الصوت ما يرجّع مقاطع بالصوت القديم.
	tag func() string
}

const (
	narrationCacheMax = 3000 // ملف — الأقدم ينمسح
	narrationTimeout  = 75 * time.Second
	geminiNarrateText = "اقرأ النص العربي التالي بصوت رجل عراقي هادئ وواضح، مثل مذيع نشرة إذاعية محترف: إيقاع ثابت ومتوسط، وقفات طبيعية عند الفواصل والنقاط، ونطق صحيح لكل كلمة. اقرأه كما هو حرفياً بلا أي إضافة:\n"
)

// NewNarrationTTS longEleven/longGemini موديلات القراءة الطويلة (فاضي = الافتراضي الأعلى جودة).
// voices صوت ElevenLabs (اختيار المالك وإلا صوت الخادم). dir مجلد حفظ المقاطع (فاضي = بلا حفظ).
func NewNarrationTTS(elevenKey string, voices *VoiceSettings, longEleven, geminiKey, longGemini, geminiModel, geminiVoice string, geminiCap int, dir string) *NarrationTTS {
	n := &NarrationTTS{dir: dir}
	if longEleven == "" {
		longEleven = TTSLongModel
	}
	if e := NewElevenLabsTTSFor(elevenKey, longEleven, voices); e != nil {
		e.http.Timeout = narrationTimeout
		n.list = append(n.list, narrator{name: "elevenlabs", downUntil: new(time.Time), ready: e.Ready, run: func(ctx context.Context, text, prev, next string) ([]byte, string, error) {
			b, err := e.speak(ctx, text, prev, next, true)
			return b, "audio/mpeg", err
		}})
		n.tag = func() string { return e.voiceID() + "|" + e.Model() }
		n.el = e
	}
	if longGemini == "" {
		longGemini = geminiModel
	}
	models := []string{longGemini}
	if geminiModel != "" && geminiModel != longGemini {
		models = append(models, geminiModel) // الموديل الأعلى ممكن ما يشتغل بالمفتاح المجاني
	}
	for _, m := range models {
		g := NewGeminiTTS(geminiKey, m, geminiVoice, geminiCap)
		if g == nil {
			continue
		}
		g.http.Timeout = narrationTimeout
		g.style = geminiNarrateText
		n.list = append(n.list, narrator{name: "gemini", downUntil: new(time.Time), run: func(ctx context.Context, text, _, _ string) ([]byte, string, error) {
			wav, err := g.Speak(ctx, text)
			if err != nil {
				return nil, "", err
			}
			// ٥٠ ثانية WAV ≈ ٢٫٤ ميگا — mp3 أخف بعشر مرات على نت الموبايل
			if mp3, err := narrationMP3(ctx, wav); err == nil {
				return mp3, "audio/mpeg", nil
			}
			return wav, "audio/wav", nil
		}})
	}
	return n
}

// ElevenModel موديل ElevenLabs للقراءة الطويلة (بعد أي نزول) — للعرض.
func (n *NarrationTTS) ElevenModel() string {
	if n == nil {
		return ""
	}
	return n.el.Model()
}

// Enabled أكو مزوّد واحد على الأقل.
func (n *NarrationTTS) Enabled() bool {
	if n == nil {
		return false
	}
	for _, p := range n.list {
		if p.ready == nil || p.ready() {
			return true
		}
	}
	return false
}

func (n *NarrationTTS) cachePath(key, ext string) string {
	return filepath.Join(n.dir, key+ext)
}

func narrationKey(tag, text string) string {
	if tag != "" {
		text = tag + "|" + text
	}
	sum := sha256.Sum256([]byte("narrate|" + text))
	return hex.EncodeToString(sum[:])
}

func (n *NarrationTTS) fromCache(key string) *NarrationAudio {
	if n.dir == "" {
		return nil
	}
	for _, c := range []struct{ ext, ct string }{{".mp3", "audio/mpeg"}, {".wav", "audio/wav"}} {
		if b, err := os.ReadFile(n.cachePath(key, c.ext)); err == nil && len(b) > 0 {
			return &NarrationAudio{Data: b, ContentType: c.ct, Cached: true, Provider: "cache"}
		}
	}
	return nil
}

func (n *NarrationTTS) store(key string, a *NarrationAudio) {
	if n.dir == "" {
		return
	}
	if err := os.MkdirAll(n.dir, 0o750); err != nil {
		return
	}
	ext := ".mp3"
	if a.ContentType == "audio/wav" {
		ext = ".wav"
	}
	tmp := n.cachePath(key, ext) + ".tmp"
	if err := os.WriteFile(tmp, a.Data, 0o640); err != nil {
		return
	}
	_ = os.Rename(tmp, n.cachePath(key, ext))
	n.prune()
}

// prune يخلّي المجلد تحت narrationCacheMax ملف (الأقدم ينمسح أول).
func (n *NarrationTTS) prune() {
	n.mu.Lock()
	defer n.mu.Unlock()
	entries, err := os.ReadDir(n.dir)
	if err != nil || len(entries) <= narrationCacheMax {
		return
	}
	type f struct {
		name string
		at   time.Time
	}
	files := make([]f, 0, len(entries))
	for _, e := range entries {
		if info, err := e.Info(); err == nil && !e.IsDir() {
			files = append(files, f{e.Name(), info.ModTime()})
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].at.Before(files[j].at) })
	for _, x := range files[:len(files)-narrationCacheMax+narrationCacheMax/10] {
		_ = os.Remove(filepath.Join(n.dir, x.name))
	}
}

// Narrate صوت مقطع. prev/next الكلام الي قبله وبعده (لاتصال النبرة)، prefer المزوّد الي حچى
// المقطع السابق — يبدي بيه حتى الصوت ما يتبدّل بالنص.
func (n *NarrationTTS) Narrate(ctx context.Context, text, prev, next, prefer string) (*NarrationAudio, error) {
	if !n.Enabled() {
		return nil, ErrTTSOff
	}
	text = SpeakText(text)
	if text == "" {
		return nil, errors.New("لا يوجد كلام ليُقال")
	}
	tag := ""
	if n.tag != nil {
		tag = n.tag()
	}
	key := narrationKey(tag, text)
	if a := n.fromCache(key); a != nil {
		return a, nil
	}
	order := make([]narrator, 0, len(n.list))
	for _, p := range n.list {
		if p.name == prefer {
			order = append(order, p)
		}
	}
	for _, p := range n.list {
		if p.name != prefer {
			order = append(order, p)
		}
	}
	prev, next = tailRunes(SpeakText(prev), 300), headRunes(SpeakText(next), 300)
	var errs []string
	for _, p := range order {
		if p.ready != nil && !p.ready() {
			continue
		}
		n.mu.Lock()
		down := time.Now().Before(*p.downUntil)
		n.mu.Unlock()
		if down && len(order) > 1 {
			continue
		}
		for attempt := 0; attempt < 2; attempt++ {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			b, ct, err := p.run(ctx, text, prev, next)
			if err == nil && len(b) > 0 {
				a := &NarrationAudio{Data: b, ContentType: ct, Provider: p.name}
				n.store(key, a)
				return a, nil
			}
			if err == nil {
				err = errors.New("صوت فارغ")
			}
			errs = append(errs, p.name+": "+err.Error())
			if errors.Is(err, ErrGeminiTTSCap) {
				break // السقف خالص — الإعادة ما تفيد
			}
			if permanentTTSError(err) {
				n.mu.Lock()
				*p.downUntil = time.Now().Add(15 * time.Minute)
				n.mu.Unlock()
				break
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(2 * time.Second):
			}
		}
	}
	log.Printf("[narrate] كل المزوّدات فشلت: %s", strings.Join(errs, "؛ "))
	return nil, fmt.Errorf("تعذّر تحويل المقطع لصوت (%d محاولة)", len(errs))
}

func tailRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[len(r)-n:])
}

func headRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// narrationMP3 WAV ← mp3 بجودة كلام (24 كيلوهرتز، 64 كيلوبت) — أوضح من تحويل البصمات (16/48).
func narrationMP3(ctx context.Context, wav []byte) ([]byte, error) {
	bin, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, ErrNoFFmpeg
	}
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-hide_banner", "-loglevel", "error", "-f", "wav", "-i", "pipe:0",
		"-vn", "-ac", "1", "-ar", "24000", "-b:a", "64k", "-f", "mp3", "pipe:1")
	cmd.Stdin = bytes.NewReader(wav)
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		return nil, errors.New("ffmpeg: " + strings.TrimSpace(stderr.String()))
	}
	if out.Len() == 0 {
		return nil, errors.New("ffmpeg: ناتج فارغ")
	}
	return out.Bytes(), nil
}

// speak طلب ElevenLabs. stitch = نرسل الي قبل والي بعد (eleven_v3 ما يقبلهن).
// (ع 12-18) درجات: ٠ الموديل بإعداداته كاملة ← ١ نفس الموديل بلا إعدادات ولا ربط ← ٢ الموديل
// السابق بإعداداته. الرفض (400/403/404/422) ينزل درجة، والدرجة الي تنجح تنحفظ.
func (t *ElevenLabsTTS) speak(ctx context.Context, text, prev, next string, narration bool) ([]byte, error) {
	if !t.Ready() {
		return nil, ErrTTSOff
	}
	text = SpeakText(text)
	if text == "" {
		return nil, errors.New("لا يوجد كلام ليُقال")
	}
	last := 1
	if t.fallback != "" {
		last = 2
	}
	var err error
	for step := int(t.step.Load()); step <= last; step++ {
		model, full := t.model, step != 1
		if step == 2 {
			model = t.fallback
		}
		var b []byte
		b, err = t.speakOnce(ctx, model, text, prev, next, narration, full)
		if err == nil {
			if cur := t.step.Load(); int(cur) < step && t.step.CompareAndSwap(cur, int32(step)) {
				log.Printf("[tts] ElevenLabs رفض الدرجة %d — صار يشتغل بـ%s (كامل=%v)", cur, model, full)
			}
			return b, nil
		}
		if !ttsRejected(err) {
			return nil, err
		}
	}
	return nil, err
}

// ttsRejected رفض يخص الموديل أو الإعدادات (مو المفتاح ولا الزحمة).
func ttsRejected(err error) bool {
	m := ttsStatusRe.FindStringSubmatch(err.Error())
	if m == nil {
		return false
	}
	switch m[1] {
	case "400", "403", "404", "422":
		return true
	}
	return false
}

func (t *ElevenLabsTTS) speakOnce(ctx context.Context, model, text, prev, next string, narration, full bool) ([]byte, error) {
	payload := map[string]any{"text": text, "model_id": model}
	if full {
		payload["voice_settings"] = map[string]any{"stability": 0.5, "similarity_boost": 0.8}
	}
	if narration && full {
		// قراءة طويلة: ثبات أعلى (نفس النبرة للآخر) ووضوح الصوت
		payload["voice_settings"] = map[string]any{"stability": 0.62, "similarity_boost": 0.8, "style": 0, "use_speaker_boost": true}
		if !strings.HasPrefix(model, "eleven_v3") {
			if prev != "" {
				payload["previous_text"] = prev
			}
			if next != "" {
				payload["next_text"] = next
			}
		}
	}
	body, _ := json.Marshal(payload)
	format := "mp3_44100_64"
	if narration {
		format = "mp3_44100_128"
	}
	url := fmt.Sprintf("%s/v1/text-to-speech/%s?output_format=%s", t.base, t.voiceID(), format)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("xi-api-key", t.key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "audio/mpeg")
	resp, err := t.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		msg := strings.TrimSpace(string(b))
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return nil, fmt.Errorf("elevenlabs tts %d: %s", resp.StatusCode, msg)
	}
	return b, nil
}
