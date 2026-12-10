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

// مراجعة الهجوم L20 (الجولة الثانية): شغل يعلگ بكود ما يحترم المهلة ما يوقف اللي بعده،
// والمرة الجاية لنفس الشغل تنعبر لحد ما يخلص — وبعدها يرجع يشتغل.
func TestFix_L20_StuckSweepDoesNotBlockOthers(t *testing.T) {
	oldL, oldG := sweepLimit, sweepGrace
	sweepLimit, sweepGrace = 30*time.Millisecond, 30*time.Millisecond
	defer func() { sweepLimit, sweepGrace = oldL, oldG }()
	release := make(chan struct{})
	returned := make(chan struct{})
	go func() {
		sweep("stuck", func(ctx context.Context) { <-release }) // ما يسمع للمهلة
		close(returned)
	}()
	select {
	case <-returned:
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("TestFix_L20_StuckSweep: الشغل العالگ وقّف اللي بعده")
	}
	again := false
	sweep("stuck", func(ctx context.Context) { again = true })
	if again {
		t.Error("TestFix_L20_StuckSweep: نفس الشغل اشتغل مرتين سوا")
	}
	other := false
	sweep("other", func(ctx context.Context) { other = true })
	if !other {
		t.Error("TestFix_L20_StuckSweep: الشغل الثاني ما اشتغل")
	}
	close(release)
	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, busy := sweepBusy.Load("stuck"); !busy || time.Now().After(deadline) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	sweep("stuck", func(ctx context.Context) { again = true })
	if !again {
		t.Error("TestFix_L20_StuckSweep: بعد ما خلص ما رجع يشتغل")
	}
}

// (12-10) واجهة v2 تحت /v2/ والقديمة بالمكان الرئيسي: كل وحدة تاخذ ملفاتها وصفحاتها، والـAPI ما يتأثر.
func TestWebUnderPrefix(t *testing.T) {
	old, v2 := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(old, "index.html"), []byte("old"), 0o644)
	os.WriteFile(filepath.Join(v2, "index.html"), []byte("v2"), 0o644)
	os.MkdirAll(filepath.Join(v2, "assets"), 0o755)
	os.WriteFile(filepath.Join(v2, "assets", "a.js"), []byte("js"), 0o644)
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("api")) })
	h := withWebAt(withWeb(api, old), "/v2/", v2)
	for path, want := range map[string]string{"/": "old", "/my-tasks": "old", "/v2/": "v2", "/v2/admin/structure": "v2", "/v2/assets/a.js": "js", "/api/v1/x": "api"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Body.String() != want {
			t.Errorf("%s: %q (المتوقع %q)", path, w.Body.String(), want)
		}
		if path != "/api/v1/x" && w.Header().Get("X-Frame-Options") != "DENY" {
			t.Errorf("%s بلا هيدرات الأمان", path)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/v2", nil))
	if w.Code != http.StatusMovedPermanently {
		t.Errorf("/v2 بلا شرطة: %d", w.Code)
	}
}
