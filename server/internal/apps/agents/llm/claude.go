package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// ═══ المزوّد الحقيقي (م٢ — كمال) ═══
// النداء HTTP مباشر (بلا SDK — الحزمة هاي المكان الوحيد المسموح بيه عنوان مزوّد). المفتاح من البيئة بس
// (ANTHROPIC_API_KEY بـ.env المالك) — ماكو مفتاح = Off (ولا طلب يطلع). الطلب يوصل هنا بعد البوابة دائماً.

const claudeURL = "https://api.anthropic.com/v1/messages"

// modelID أسماء الموديلات المختصرة بملف الوكيل ← رمز الموديل الحالي.
var modelID = map[string]string{"haiku": "claude-haiku-5-5", "sonnet": "claude-sonnet-5-5"}

type Claude struct {
	Key    string
	Client *http.Client
	URL    string // للاختبار
}

// FromEnv المزوّد من البيئة: مفتاح موجود = Claude، ماكو = Off.
func FromEnv() Provider {
	if k := strings.TrimSpace(os.Getenv("ANTHROPIC_API_KEY")); k != "" {
		return &Claude{Key: k}
	}
	return Off{}
}

func (*Claude) Name() string { return "claude" }

func (c *Claude) Complete(ctx context.Context, r Request) (Response, error) {
	model, ok := modelID[r.Model]
	if !ok {
		return Response{}, fmt.Errorf("llm: موديل مو معروف «%s»", r.Model)
	}
	type msg struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	body := map[string]any{"model": model, "max_tokens": r.MaxOut, "messages": []msg{}, "output_config": map[string]any{"effort": "low"}}
	if r.System != "" {
		body["system"] = r.System
	}
	ms := []msg{}
	for _, m := range r.Messages {
		role := "user"
		if m.Role == "assistant" {
			role = "assistant"
		}
		ms = append(ms, msg{Role: role, Content: m.Text})
	}
	body["messages"] = ms
	b, _ := json.Marshal(body)
	url := c.URL
	if url == "" {
		url = claudeURL
	}
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(b))
	if err != nil {
		return Response{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", c.Key)
	req.Header.Set("anthropic-version", "2026-10-21")
	cl := c.Client
	if cl == nil {
		cl = &http.Client{Timeout: 90 * time.Second}
	}
	res, err := cl.Do(req)
	if err != nil {
		return Response{}, err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	var out struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		StopReason string `json:"stop_reason"`
		Usage      struct {
			In  int `json:"input_tokens"`
			Out int `json:"output_tokens"`
		} `json:"usage"`
		Error *struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return Response{}, fmt.Errorf("llm: رد مو مفهوم (%d)", res.StatusCode)
	}
	if res.StatusCode != 200 || out.Error != nil {
		why := ""
		if out.Error != nil {
			why = out.Error.Type
		}
		// الرسالة نفسها ما تنحفظ (ممكن بيها جزء من الطلب) — النوع والرقم بس
		return Response{TokensIn: out.Usage.In, TokensOut: out.Usage.Out}, fmt.Errorf("llm: المزوّد رفض (%d %s)", res.StatusCode, why)
	}
	if out.StopReason == "refusal" {
		return Response{TokensIn: out.Usage.In, TokensOut: out.Usage.Out}, errors.New("llm: المزوّد اعتذر عن الجواب")
	}
	var t strings.Builder
	for _, c := range out.Content {
		if c.Type == "text" {
			t.WriteString(c.Text)
		}
	}
	return Response{Text: t.String(), TokensIn: out.Usage.In, TokensOut: out.Usage.Out}, nil
}
