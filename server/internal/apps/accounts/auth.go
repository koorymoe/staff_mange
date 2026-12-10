package accounts

import (
	"context"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// CookieName اسم كوكي الجلسة. نظام المولدات المستقل (cmd/power) يغيّره حتى ما يتلاگى ويا نظام الشركة على نفس الجهاز.
var CookieName = "alm_session"

type sessionKey struct{}

func sessionFrom(ctx context.Context) string {
	s, _ := ctx.Value(sessionKey{}).(string)
	return s
}

// Authenticate يبني الممثل من التوكن (Bearer لتطبيق الزبائن والوكلاء، أو الكوكي للواجهة).
// توكن غلط أو منتهي = Anonymous، والراوتر يقرر (401 للمحمي).
// الكوكي ويا طلب يكتب لازم يجي ويا X-Requested-With — حماية من CSRF.
func (s *Service) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, fromCookie := "", false
		if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
			token = strings.TrimSpace(h[7:])
		} else if c, err := r.Cookie(CookieName); err == nil {
			token, fromCookie = c.Value, true
		}
		if token != "" {
			if fromCookie && !safeMethod(r.Method) && r.Header.Get("X-Requested-With") != "alamani-web" { // مراجعة 12-04: القيمة بالضبط
				httpx.Error(w, http.StatusForbidden, "طلب مرفوض (CSRF)")
				return
			}
			if a, sid, ok := s.Resolve(r.Context(), token); ok {
				ctx := core.WithActor(r.Context(), a)
				r = r.WithContext(context.WithValue(ctx, sessionKey{}, sid))
			}
		}
		next.ServeHTTP(w, r)
	})
}

func safeMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions
}

// limiter حد بسيط بالذاكرة لكل IP (للدخول). يكفي لسيرفر واحد.
type limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	hits   map[string][]time.Time
}

func newLimiter(max int, window time.Duration) *limiter {
	return &limiter{max: max, window: window, hits: map[string][]time.Time{}}
}

func (l *limiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	// مراجعة 12-04: المفتاح بلا منفذ (كل اتصال چان ياخذ عدّاد جديد)، والقديمة تنشال حتى الخريطة ما تكبر للأبد
	if h, _, err := net.SplitHostPort(key); err == nil {
		key = h
	}
	if len(l.hits) > 10000 {
		for k, ts := range l.hits {
			if len(ts) == 0 || now.Sub(ts[len(ts)-1]) >= l.window {
				delete(l.hits, k)
			}
		}
	}
	keep := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if now.Sub(t) < l.window {
			keep = append(keep, t)
		}
	}
	if len(keep) >= l.max {
		l.hits[key] = keep
		return false
	}
	l.hits[key] = append(keep, now)
	return true
}

// loginGuard يعد المحاولات لكل مفتاح (اسم المستخدم + العنوان) بالذاكرة — يكفي لسيرفر واحد.
// المحاولة تنحسب **قبل** فحص كلمة السر: المتزامنة ما تعبر الحد.
type loginGuard struct {
	mu sync.Mutex
	m  map[string]*loginTries
}

type loginTries struct {
	n            int
	first, until time.Time
}

// begin يحجز محاولة. allowed=false: المفتاح مقفول. lockedNow: هالمحاولة كمّلت الحد (لو طلعت غلط = مقفول).
func (g *loginGuard) begin(key string, now time.Time) (allowed, lockedNow bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.m == nil {
		g.m = map[string]*loginTries{}
	}
	if len(g.m) > 10000 { // القديمة تنشال حتى الخريطة ما تكبر للأبد
		for k, t := range g.m {
			if !t.until.After(now) && now.Sub(t.first) >= lockFor {
				delete(g.m, k)
			}
		}
	}
	t := g.m[key]
	if t == nil {
		t = &loginTries{}
		g.m[key] = t
	}
	if t.until.After(now) {
		return false, false
	}
	if t.n == 0 || now.Sub(t.first) >= lockFor {
		t.n, t.first = 0, now
	}
	t.n++
	if t.n >= maxFailed {
		t.n, t.until = 0, now.Add(lockFor)
		return true, true
	}
	return true, false
}

// clear بعد دخول صحيح: المفتاح يرجع نظيف.
func (g *loginGuard) clear(key string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.m, key)
}
