package accounts

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

const CookieName = "alm_session"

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
			if fromCookie && !safeMethod(r.Method) && r.Header.Get("X-Requested-With") == "" {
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
