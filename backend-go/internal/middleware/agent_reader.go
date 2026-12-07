package middleware

import (
	"context"
	"crypto/subtle"
	"log"
	"net/http"
	"strings"
)

// ═══ 🔑 مفتاح المراجعة — دازاي 11-29 ═══
// «اريدك انت تدخل ع النظام وتشوف النظام نفس ما اني اشوفه… وشوف الرواتب».
// Claude يدخل بترويسة X-Agent-Reader-Token ويشوف النظام بعين المالك — **قراءة بس**:
// أي طلب غير GET/HEAD ينرفض (٤٠٣) قبل ما يوصل للمعالج. المفتاح من .env على السيرفر
// (AGENT_READER_TOKEN، ٣٢ حرف أو أكثر)؛ فاضي = مطفي، وشيله من .env يوقفه فوراً بعد إعادة التشغيل.
// كل طلب ينكتب بسجل السيرفر.

const AgentReaderHeader = "X-Agent-Reader-Token"

// contextAgentReader الطلب داخل بمفتاح المراجعة (حتى بالتجربة لما الكتابة مفتوحة وماكو stealth).
const contextAgentReader contextKey = "agentReader"

// IsAgentReader الطلب من مفتاح المراجعة (ذكاء خارجي)؟ (ل) 12-07: التصدير الكامل للنقل
// (صور الموظفين وأسماؤهم ورواتبهم) ما يطلع بالمفتاح — «ما تروح لأي ذكاء خارجي».
func IsAgentReader(r *http.Request) bool {
	v, _ := r.Context().Value(contextAgentReader).(bool)
	return v
}

// WithAgentReader للاختبارات بس: يأشر الطلب كأنه من مفتاح المراجعة.
func WithAgentReader(ctx context.Context) context.Context {
	return context.WithValue(ctx, contextAgentReader, true)
}

var (
	agentReaderToken string
	agentReaderOwner func() string
	// agentWrite (دازاي 11-29) على سيرفر التجربة بس: «تريد تحذف تريد تحفظ كله ما يأثر ع نظامنا».
	// ينفتح بـAGENT_KEY_WRITE=test-server-only — أي قيمة ثانية = قراءة بس.
	agentWrite bool
)

// SetAgentWrite يفتح الكتابة بالمفتاح (سيرفر التجربة بس).
func SetAgentWrite(v string) {
	agentWrite = v == "test-server-only"
	if agentWrite {
		log.Printf("[agent-reader] ⚠️ الكتابة بالمفتاح مفتوحة — هذا لازم يكون سيرفر التجربة بس")
	}
}

// SetAgentReader يفعّل المفتاح. owner يرجّع معرّف المالك الي ينشاف النظام بعينه.
func SetAgentReader(token string, owner func() string) {
	token = strings.TrimSpace(token)
	if token != "" && len(token) < 32 {
		log.Printf("[agent-reader] AGENT_READER_TOKEN قصير (أقل من ٣٢ حرف) — المفتاح مطفي")
		return
	}
	agentReaderToken, agentReaderOwner = token, owner
}

// agentReader يرجّع context المالك إذا الترويسة صح. ok=false = مو طلب مفتاح المراجعة.
// denied=true = المفتاح صح بس الطلب كتابة (مرفوض).
func agentReader(r *http.Request) (ctx context.Context, ok, denied bool) {
	got := r.Header.Get(AgentReaderHeader)
	if got == "" || agentReaderToken == "" || agentReaderOwner == nil {
		return nil, false, false
	}
	if subtle.ConstantTimeCompare([]byte(got), []byte(agentReaderToken)) != 1 {
		return nil, false, false
	}
	if !agentWrite && r.Method != http.MethodGet && r.Method != http.MethodHead {
		log.Printf("[agent-reader] مرفوض (كتابة): %s %s", r.Method, r.URL.Path)
		return nil, true, true
	}
	id := agentReaderOwner()
	if id == "" {
		return nil, false, false
	}
	log.Printf("[agent-reader] %s %s", r.Method, r.URL.Path)
	ctx = context.WithValue(r.Context(), ContextEmployeeID, id)
	ctx = context.WithValue(ctx, ContextRole, "OWNER")
	ctx = context.WithValue(ctx, ContextRealm, "staff")
	ctx = context.WithValue(ctx, contextAgentReader, true)
	if !agentWrite { // بالتجربة يشتغل مثل المالك تماماً (حتى الكتابات تنحفظ)
		ctx = context.WithValue(ctx, ContextStealthBy, "agent-reader")
	}
	return ctx, true, false
}
