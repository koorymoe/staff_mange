// Package llm — شكل المزوّد الخارجي (AI-PORT ٤.٥). هالحزمة **ما تنادي أي مزوّد** بنفسها:
// بيها الواجهة (Provider) والمزوّد الوهمي للاختبار (Fake) والمطفي (Off) بس.
// الطريق الوحيد لأي مزوّد = بوابة agents.Gateway (السقف + الخصوصية). اختبار يفحص إن ماكو
// استيراد لـSDK مزوّد بأي مكان بالسيرفر.
package llm

import (
	"context"
	"errors"
	"sync"
)

// Message سطر بالمحادثة. ماكو صور ولا صوت: البوابة ترفضهن قبل ما يوصلن هنا.
type Message struct {
	Role string `json:"role"` // user · assistant
	Text string `json:"text"`
}

// Request اللي يطلع فعلاً للمزوّد — بعد التنظيف. هذا اللي يفحصه اختبار «الطُعم».
type Request struct {
	Agent    string    `json:"agent"` // رمز الوكيل (مو اسمه)
	Model    string    `json:"model"`
	System   string    `json:"system"`
	Messages []Message `json:"messages"`
	MaxOut   int       `json:"maxOut"`
}

// Response رد المزوّد ويا الاستهلاك (البوابة تحسب الكلفة منه).
type Response struct {
	Text      string
	TokensIn  int
	TokensOut int
}

// Provider مزوّد ذكاء خارجي. التنفيذ الحقيقي ينضاف بالمرحلة ٢ هنا بس، ومفتاحه بالبيئة.
type Provider interface {
	Name() string
	Complete(ctx context.Context, r Request) (Response, error)
}

// ErrOff ماكو مزوّد مشغّل (الافتراضي) — الميزة ترجع لقواعدها (الدرجة ٠).
var ErrOff = errors.New("llm: ماكو مزوّد ذكاء مشغّل")

// Off المزوّد الافتراضي: يرفض كلشي بلا ما يطلع شي.
type Off struct{}

func (Off) Name() string { return "off" }
func (Off) Complete(context.Context, Request) (Response, error) {
	return Response{}, ErrOff
}

// Fake مزوّد وهمي للاختبار: يحفظ كل طلب وصله حرفياً ويرجع رد ثابت.
// Reply تگدر ترجع نص بيه رموز «موظف#1» حتى تفحص إن البوابة ترجّع الأسماء بالسيرفر بس.
type Fake struct {
	mu        sync.Mutex
	Calls     []Request
	Reply     func(Request) string
	TokensIn  int
	TokensOut int
	Err       error
}

func (*Fake) Name() string { return "fake" }

func (f *Fake) Complete(_ context.Context, r Request) (Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Calls = append(f.Calls, r)
	if f.Err != nil {
		return Response{}, f.Err
	}
	text := "تمام"
	if f.Reply != nil {
		text = f.Reply(r)
	}
	in, out := f.TokensIn, f.TokensOut
	if in == 0 {
		in = 1000
	}
	if out == 0 {
		out = 200
	}
	return Response{Text: text, TokensIn: in, TokensOut: out}, nil
}

// Sent كل الطلبات اللي وصلت (نسخة).
func (f *Fake) Sent() []Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Request(nil), f.Calls...)
}

// Price سعر الموديل بالدولار لكل مليون توكن (دخول، خروج). الموديل المو معروف ياخذ أغلى سعر
// حتى السقف ما ينكسر بالغلط. الأسعار من صفحة المزوّد وتتحدث هنا بس.
func Price(model string) (in, out float64) {
	switch model {
	case "haiku": // claude-haiku-5-5 (حتى 100 ألف توكن دخول)
		return 0.10, 0.50
	case "sonnet": // claude-sonnet-5-5
		return 2, 10
	case "fake":
		return 1, 5
	}
	return 15, 75
}

// Cost كلفة طلب بالدولار.
func Cost(model string, tokensIn, tokensOut int) float64 {
	pi, po := Price(model)
	return (float64(tokensIn)*pi + float64(tokensOut)*po) / 1e6
}
