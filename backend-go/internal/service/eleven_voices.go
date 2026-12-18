package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ═══ 🎙️ مكتبة أصوات ElevenLabs العربية (ع 12-18) ═══
// «رقيلي السمع والصوت»: المالك يتصفّح الأصوات العربية المشتركة، يسمع العينة، ويختار صوت كمال
// وماتركس. الطلب لـElevenLabs ما بيه أي اسم موظف أو زبون — فلاتر بس (اللغة، الجنس، اللهجة، بحث).
// الأصوات الي إلها سعر خاص (أغلى من الباقة) ما تطلع حتى الكلفة تبقى مثل ما هي.

// LibraryVoice صوت من المكتبة.
type LibraryVoice struct {
	ID      string `json:"id"`
	OwnerID string `json:"ownerId"`
	Name    string `json:"name"`
	Gender  string `json:"gender"`
	Age     string `json:"age"`
	Accent  string `json:"accent"`
	Style   string `json:"style"`
	UseCase string `json:"useCase"`
	Locale  string `json:"locale"`
	Preview bool   `json:"preview"`
}

// VoiceQuery فلاتر التصفح.
type VoiceQuery struct {
	Gender, Accent, Search string
	Page                   int
}

// ElevenVoices عميل المكتبة. nil بلا مفتاح.
type ElevenVoices struct {
	key, base string
	http      *http.Client
	mu        sync.Mutex
	previews  map[string]string // معرّف الصوت ← رابط العينة
	names     map[string]string // معرّف الصوت ← اسمه (لصوت الخادم)
}

func NewElevenVoices(key string) *ElevenVoices {
	if strings.TrimSpace(key) == "" {
		return nil
	}
	return &ElevenVoices{key: key, base: "https://api.elevenlabs.io", http: &http.Client{Timeout: 20 * time.Second},
		previews: map[string]string{}, names: map[string]string{}}
}

// WithBase لخادم وهمي بالاختبار.
func (v *ElevenVoices) WithBase(u string) *ElevenVoices {
	if v != nil {
		v.base = u
	}
	return v
}

var (
	voiceIDRe    = regexp.MustCompile(`^[A-Za-z0-9]{8,64}$`)
	voiceOwnerRe = regexp.MustCompile(`^[A-Za-z0-9]{8,128}$`)
	voiceWordRe  = regexp.MustCompile(`^[\p{L}\p{N} _-]{0,40}$`)
)

// ValidVoiceID معرّف صوت سليم (يدخل بالمسار).
func ValidVoiceID(id string) bool { return voiceIDRe.MatchString(id) }

// ValidVoiceOwner معرّف صاحب صوت سليم.
func ValidVoiceOwner(id string) bool { return voiceOwnerRe.MatchString(id) }

func (v *ElevenVoices) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.base+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("xi-api-key", v.key)
	resp, err := v.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("elevenlabs voices %d: %s", resp.StatusCode, short(raw))
	}
	return json.Unmarshal(raw, out)
}

// Search أصوات عربية بالفلاتر، الأكثر استعمالاً أول.
func (v *ElevenVoices) Search(ctx context.Context, q VoiceQuery) ([]LibraryVoice, bool, error) {
	if v == nil {
		return nil, false, ErrTTSOff
	}
	p := url.Values{}
	p.Set("language", "ar")
	p.Set("page_size", "30")
	p.Set("sort", "usage_character_count_1y")
	if q.Page > 0 && q.Page < 50 {
		p.Set("page", strconv.Itoa(q.Page))
	}
	for k, val := range map[string]string{"gender": q.Gender, "accent": q.Accent, "search": q.Search} {
		val = strings.TrimSpace(val)
		if val != "" && voiceWordRe.MatchString(val) {
			p.Set(k, val)
		}
	}
	var out struct {
		Voices []struct {
			VoiceID     string   `json:"voice_id"`
			OwnerID     string   `json:"public_owner_id"`
			Name        string   `json:"name"`
			Gender      string   `json:"gender"`
			Age         string   `json:"age"`
			Accent      string   `json:"accent"`
			Descriptive string   `json:"descriptive"`
			UseCase     string   `json:"use_case"`
			Locale      string   `json:"locale"`
			PreviewURL  string   `json:"preview_url"`
			Rate        *float64 `json:"rate"`
			FiatRate    *float64 `json:"fiat_rate"`
		} `json:"voices"`
		HasMore bool `json:"has_more"`
	}
	if err := v.get(ctx, "/v1/shared-voices?"+p.Encode(), &out); err != nil {
		return nil, false, err
	}
	list := make([]LibraryVoice, 0, len(out.Voices))
	v.mu.Lock()
	defer v.mu.Unlock()
	for _, x := range out.Voices {
		// سعر خاص = أغلى من الباقة — ما نعرضه
		if (x.Rate != nil && *x.Rate > 1) || (x.FiatRate != nil && *x.FiatRate > 0) {
			continue
		}
		if !ValidVoiceID(x.VoiceID) || !ValidVoiceOwner(x.OwnerID) {
			continue
		}
		preview := x.PreviewURL != "" && previewHostOK(x.PreviewURL)
		if preview && len(v.previews) < 2000 {
			v.previews[x.VoiceID] = x.PreviewURL
		}
		list = append(list, LibraryVoice{ID: x.VoiceID, OwnerID: x.OwnerID, Name: x.Name, Gender: x.Gender, Age: x.Age,
			Accent: x.Accent, Style: x.Descriptive, UseCase: x.UseCase, Locale: x.Locale, Preview: preview})
	}
	return list, out.HasMore, nil
}

// previewHostOK العينة من تخزين ElevenLabs بس (ما نصير وسيط لأي رابط).
func previewHostOK(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return h == "storage.googleapis.com" || h == "elevenlabs.io" || strings.HasSuffix(h, ".elevenlabs.io")
}

// Preview عينة صوت من آخر تصفح (mp3).
func (v *ElevenVoices) Preview(ctx context.Context, id string) ([]byte, string, error) {
	if v == nil {
		return nil, "", ErrTTSOff
	}
	v.mu.Lock()
	raw := v.previews[id]
	v.mu.Unlock()
	if raw == "" || !previewHostOK(raw) {
		return nil, "", errors.New("لا توجد عينة لهذا الصوت")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, "", err
	}
	resp, err := v.http.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("عينة الصوت %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 6<<20))
	if err != nil {
		return nil, "", err
	}
	ct := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(ct, "audio/") {
		ct = "audio/mpeg"
	}
	return b, ct, nil
}

// Add يضيف صوت المكتبة لحساب ElevenLabs (ما ياخذ خانة أصوات مخصّصة) ويرجّع معرّفه للاستعمال.
func (v *ElevenVoices) Add(ctx context.Context, ownerID, id, name string) (string, error) {
	if v == nil {
		return "", ErrTTSOff
	}
	if !ValidVoiceID(id) || !ValidVoiceOwner(ownerID) {
		return "", errors.New("معرّف الصوت غير صحيح")
	}
	if strings.TrimSpace(name) == "" {
		name = "Kamal"
	}
	body, _ := json.Marshal(map[string]any{"new_name": name, "bookmarked": true})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("%s/v1/voices/add/%s/%s", v.base, ownerID, id), bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("xi-api-key", v.key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := v.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("elevenlabs add voice %d: %s", resp.StatusCode, short(raw))
	}
	var out struct {
		VoiceID string `json:"voice_id"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || !ValidVoiceID(out.VoiceID) {
		return id, nil
	}
	return out.VoiceID, nil
}

// Name اسم صوت بالحساب (لصوت الخادم) — يتخزّن.
func (v *ElevenVoices) Name(ctx context.Context, id string) string {
	if v == nil || !ValidVoiceID(id) {
		return ""
	}
	v.mu.Lock()
	n, ok := v.names[id]
	v.mu.Unlock()
	if ok {
		return n
	}
	var out struct {
		Name string `json:"name"`
	}
	if err := v.get(ctx, "/v1/voices/"+id, &out); err != nil {
		return ""
	}
	v.mu.Lock()
	v.names[id] = out.Name
	v.mu.Unlock()
	return out.Name
}
