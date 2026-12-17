package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// ═══ 🎨 صور تصورية بـGemini (ع 12-17) ═══
// «المفروض يكدر يصمم صورة ونتيجه قويه». المخططات الدقيقة (أبعاد، رموز، كابلات) يرسمها محرّك
// internal/drawing بالمسطرة — نموذج الصور ما يضبط أبعاد ولا يكتب أرقام صحيحة. هنا بس الصور
// التصورية: واجهة بيت، لوبي مستشفى، غرفة سيرفر، بوستر خدمة.
//
// 🔴 القيد القائم: ماكو صورة موظف أو زبون تروح للمزوّد — نرسل **وصف نصي بس**، والوصف ينفحص
// من الأسماء قبل ما يطلع (MatrixDrawingService.render).
//
// الموديل من البيئة (GEMINI_IMAGE_MODEL) — وإذا انسحب (404) ننزل للي بعده بالقائمة.

var ErrImageCap = errors.New("خلص سقف الصور التصورية لليوم")

type GeminiImage struct {
	key    string
	models []string
	http   *http.Client
	cap    int
	mu     sync.Mutex
	day    string
	used   int
	base   string
}

// NewGeminiImage nil إذا ماكو مفتاح.
func NewGeminiImage(key, model string, dailyCap int) *GeminiImage {
	if strings.TrimSpace(key) == "" {
		return nil
	}
	models := []string{}
	for _, m := range []string{model, "gemini-3.1-flash-image", "gemini-2.5-flash-image"} {
		m = strings.TrimSpace(m)
		dup := m == ""
		for _, x := range models {
			dup = dup || x == m
		}
		if !dup {
			models = append(models, m)
		}
	}
	if dailyCap <= 0 || dailyCap > 60 {
		dailyCap = 60
	}
	return &GeminiImage{key: key, models: models, cap: dailyCap, http: &http.Client{Timeout: 90 * time.Second},
		base: "https://generativelanguage.googleapis.com/v1beta/models/"}
}

func (g *GeminiImage) take() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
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

var imageAspects = map[string]bool{"1:1": true, "4:3": true, "3:4": true, "16:9": true, "9:16": true, "3:2": true, "2:3": true}

type geminiImageResp struct {
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text       string `json:"text"`
				Thought    bool   `json:"thought"`
				InlineData *struct {
					MimeType string `json:"mimeType"`
					Data     string `json:"data"`
				} `json:"inlineData"`
			} `json:"parts"`
		} `json:"content"`
		FinishReason string `json:"finishReason"`
	} `json:"candidates"`
	PromptFeedback *struct {
		BlockReason string `json:"blockReason"`
	} `json:"promptFeedback"`
}

// Generate يرجّع الصورة ونوعها والموديل الي رسمها.
func (g *GeminiImage) Generate(ctx context.Context, prompt, aspect string) ([]byte, string, string, error) {
	if g == nil {
		return nil, "", "", errors.New("الصور التصورية مطفية (ماكو GEMINI_API_KEY بالسيرفر)")
	}
	if !g.take() {
		return nil, "", "", ErrImageCap
	}
	if !imageAspects[aspect] {
		aspect = "16:9"
	}
	var lastErr error
	for _, model := range g.models {
		for _, withAspect := range []bool{true, false} {
			gen := map[string]any{"responseModalities": []string{"TEXT", "IMAGE"}}
			if withAspect {
				gen["imageConfig"] = map[string]any{"aspectRatio": aspect}
			}
			body, _ := json.Marshal(map[string]any{
				"contents":         []any{map[string]any{"role": "user", "parts": []any{map[string]any{"text": prompt}}}},
				"generationConfig": gen,
			})
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.base+model+":generateContent", bytes.NewReader(body))
			if err != nil {
				return nil, "", "", err
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("x-goog-api-key", g.key)
			resp, err := g.http.Do(req)
			if err != nil {
				return nil, "", "", err
			}
			raw, err := io.ReadAll(io.LimitReader(resp.Body, 40<<20))
			resp.Body.Close()
			if err != nil {
				return nil, "", "", err
			}
			switch {
			case resp.StatusCode == http.StatusNotFound:
				lastErr = fmt.Errorf("الموديل %s مو متوفر", model)
			case resp.StatusCode == http.StatusBadRequest && withAspect:
				lastErr = fmt.Errorf("gemini image 400")
				continue // نجرب بلا imageConfig (موديل قديم)
			case resp.StatusCode != http.StatusOK:
				return nil, "", "", fmt.Errorf("gemini image %d", resp.StatusCode)
			default:
				var out geminiImageResp
				if err := json.Unmarshal(raw, &out); err != nil {
					return nil, "", "", errors.New("gemini image: رد غير مفهوم")
				}
				if out.PromptFeedback != nil && out.PromptFeedback.BlockReason != "" {
					return nil, "", "", errors.New("المزوّد رفض الوصف (" + out.PromptFeedback.BlockReason + ") — غيّر الوصف")
				}
				for _, c := range out.Candidates {
					for i := len(c.Content.Parts) - 1; i >= 0; i-- {
						p := c.Content.Parts[i]
						if p.Thought || p.InlineData == nil || !strings.HasPrefix(p.InlineData.MimeType, "image/") {
							continue
						}
						b, err := base64.StdEncoding.DecodeString(p.InlineData.Data)
						if err != nil || len(b) == 0 {
							continue
						}
						return b, p.InlineData.MimeType, model, nil
					}
				}
				return nil, "", "", errors.New("المزوّد ما رجّع صورة — جرّب وصف أوضح")
			}
			break
		}
	}
	if lastErr == nil {
		lastErr = errors.New("ماكو موديل صور متوفر")
	}
	return nil, "", "", lastErr
}
