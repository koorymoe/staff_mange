package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// مراجعة الهجوم L5، L22: الواجهة وملفاتها ويا هيدرات الأمان (ما تنعرض بإطار موقع ثاني، ولا تخمين نوع).
func TestFix_L5_L22_WebSecurityHeaders(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html></html>"), 0o644)
	os.MkdirAll(filepath.Join(dir, "assets"), 0o755)
	os.WriteFile(filepath.Join(dir, "assets", "a.js"), []byte("1"), 0o644)
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	h := withWeb(api, dir)
	for _, path := range []string{"/", "/bookings/5", "/assets/a.js"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		hd := w.Header()
		if w.Code != 200 || hd.Get("X-Frame-Options") != "DENY" || hd.Get("X-Content-Type-Options") != "nosniff" ||
			hd.Get("Content-Security-Policy") != webCSP || hd.Get("Referrer-Policy") == "" {
			t.Errorf("TestFix_L5_L22 %s: %d %v", path, w.Code, hd)
		}
		if hd.Get("Strict-Transport-Security") != "" {
			t.Errorf("HSTS على http: %s", path)
		}
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("X-Forwarded-Proto", "https")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Header().Get("Strict-Transport-Security") == "" {
		t.Error("HSTS ورا TLS")
	}
	// الـAPI ياخذ nosniff بس — ملفاته تحط سياستها (files.go)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/me", nil))
	if w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("Content-Security-Policy") != "" {
		t.Errorf("الـAPI: %v", w.Header())
	}
}

// مراجعة الهجوم L20: شغل دوري يوقع (panic) ما يوقف السيرفر ولا اللي بعده، واللي يعلگ ينقطع بالمهلة.
func TestFix_L20_SweepIsolated(t *testing.T) {
	ran := false
	sweep("boom", func(ctx context.Context) { var m map[string]int; m["x"] = 1 })
	sweep("next", func(ctx context.Context) { ran = true })
	if !ran {
		t.Error("TestFix_L20: اللي بعد الواقع ما اشتغل")
	}
	old := sweepLimit
	sweepLimit = 50 * time.Millisecond
	defer func() { sweepLimit = old }()
	var got error
	start := time.Now()
	sweep("hang", func(ctx context.Context) { <-ctx.Done(); got = ctx.Err() })
	if !errors.Is(got, context.DeadlineExceeded) || time.Since(start) > 2*time.Second {
		t.Errorf("TestFix_L20: المهلة: %v", got)
	}
}
