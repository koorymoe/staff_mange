package whatsapp

// بوابة WhatsApp Business Cloud API (Meta) — منقولة من القديم (internal/whatsapp/client.go، دازاي 10-23).
// بلا مفاتيح: الإرسال يرجع ErrOff، والـwebhook يرفض كلشي (ماكو سر للتوقيع).
// المفاتيح بـ.env السيرفر بس: WA_TOKEN · WA_PHONE_ID · WA_APP_SECRET · WA_VERIFY_TOKEN.

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

var ErrOff = errors.New("الواتساب مو مربوط بعد — يحتاج مفاتيح Meta بـ.env السيرفر")

const graphBase = "https://graph.facebook.com/v20.0"

type Client struct {
	token, phoneID, appSecret, verifyToken string
	http                                   *http.Client
	base                                   string
}

func NewClient(token, phoneID, appSecret, verifyToken string) *Client {
	return &Client{token: token, phoneID: phoneID, appSecret: appSecret, verifyToken: verifyToken,
		http: &http.Client{Timeout: 20 * time.Second}, base: graphBase}
}

// ClientFromEnv يقرا المفاتيح من البيئة (نفس أسماء القديم).
func ClientFromEnv() *Client {
	return NewClient(os.Getenv("WA_TOKEN"), os.Getenv("WA_PHONE_ID"), os.Getenv("WA_APP_SECRET"), os.Getenv("WA_VERIFY_TOKEN"))
}

// WithBase يبدّل عنوان Graph API — للاختبار بس.
func (c *Client) WithBase(base string) *Client { c.base = base; return c }

func (c *Client) On() bool { return c != nil && c.token != "" && c.phoneID != "" && c.appSecret != "" }

func (c *Client) VerifyToken(t string) bool {
	return c != nil && c.verifyToken != "" && hmac.Equal([]byte(t), []byte(c.verifyToken))
}

// ValidSignature X-Hub-Signature-256 = sha256=HMAC(body, appSecret).
func (c *Client) ValidSignature(body []byte, header string) bool {
	if c == nil || c.appSecret == "" || !strings.HasPrefix(header, "sha256=") {
		return false
	}
	got, err := hex.DecodeString(strings.TrimPrefix(header, "sha256="))
	if err != nil {
		return false
	}
	m := hmac.New(sha256.New, []byte(c.appSecret))
	m.Write(body)
	return hmac.Equal(got, m.Sum(nil))
}

// SendText رسالة نصية (Meta تقبلها بس داخل ٢٤ ساعة من آخر رسالة للزبون).
func (c *Client) SendText(ctx context.Context, to, text string) (string, error) {
	if !c.On() {
		return "", ErrOff
	}
	raw, _ := json.Marshal(map[string]any{"messaging_product": "whatsapp", "to": to, "type": "text",
		"text": map[string]any{"body": text, "preview_url": false}})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/"+c.phoneID+"/messages", bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("الواتساب رفض الإرسال (%d)", resp.StatusCode)
	}
	var out struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	_ = json.Unmarshal(data, &out)
	if len(out.Messages) == 0 {
		return "", nil
	}
	return out.Messages[0].ID, nil
}

// Inbound وارد من الزبون.
type Inbound struct {
	MetaID string
	From   string
	Name   string
	Kind   string // text · audio · call · other
	Text   string
	At     time.Time
}

// ParseWebhook يطلّع الوارد: النص والأزرار، والفويس (كملاحظة — التحويل لنص بعدين)، والمكالمات اللي خلصت.
func ParseWebhook(body []byte) ([]Inbound, error) {
	var p struct {
		Entry []struct {
			Changes []struct {
				Value struct {
					Contacts []struct {
						Profile struct {
							Name string `json:"name"`
						} `json:"profile"`
						WaID string `json:"wa_id"`
					} `json:"contacts"`
					Messages []struct {
						ID        string `json:"id"`
						From      string `json:"from"`
						Timestamp string `json:"timestamp"`
						Type      string `json:"type"`
						Text      struct {
							Body string `json:"body"`
						} `json:"text"`
						Button struct {
							Text string `json:"text"`
						} `json:"button"`
					} `json:"messages"`
					Calls []struct {
						ID        string `json:"id"`
						From      string `json:"from"`
						Event     string `json:"event"`
						Direction string `json:"direction"`
						Timestamp string `json:"timestamp"`
						Duration  int    `json:"duration"`
						StartTime string `json:"start_time"`
					} `json:"calls"`
				} `json:"value"`
			} `json:"changes"`
		} `json:"entry"`
	}
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, err
	}
	unix := func(ts string) time.Time {
		var sec int64
		if _, err := fmt.Sscan(ts, &sec); err == nil && sec > 0 {
			return time.Unix(sec, 0)
		}
		return time.Now()
	}
	var out []Inbound
	for _, e := range p.Entry {
		for _, ch := range e.Changes {
			names := map[string]string{}
			for _, ct := range ch.Value.Contacts {
				names[ct.WaID] = ct.Profile.Name
			}
			for _, m := range ch.Value.Messages {
				in := Inbound{MetaID: m.ID, From: m.From, Name: names[m.From], At: unix(m.Timestamp), Kind: "text", Text: m.Text.Body}
				switch m.Type {
				case "text":
				case "button":
					in.Text = m.Button.Text
				case "audio":
					in.Kind, in.Text = "audio", "🎤 فويس — افتح الواتساب على التلفون حتى تسمعه"
				default:
					in.Kind, in.Text = "other", "📎 رسالة نوعها «"+m.Type+"» — تنشاف من تلفون الشركة"
				}
				if strings.TrimSpace(in.Text) == "" {
					in.Kind, in.Text = "other", "رسالة فارغة"
				}
				out = append(out, in)
			}
			for _, c := range ch.Value.Calls {
				if !strings.EqualFold(c.Event, "terminate") || strings.EqualFold(c.Direction, "BUSINESS_INITIATED") || c.From == "" {
					continue
				}
				t := "📞 مكالمة فايتة — ما أحد رد"
				if c.StartTime != "" || c.Duration > 0 {
					t = fmt.Sprintf("📞 مكالمة انردّ عليها (%d ثانية)", c.Duration)
				}
				out = append(out, Inbound{MetaID: c.ID, From: c.From, Name: names[c.From], At: unix(c.Timestamp), Kind: "call", Text: t})
			}
		}
	}
	return out, nil
}
