package oldui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// fwd ينادي مسار v2 الأصلي من داخل السيرفر بنفس الشخص (نفس السياق: الممثل والجلسة والعنوان).
// الراوتر يفحص الصلاحية والنطاق مرة ثانية على الفعل الأصلي — يعني التوافق ما يگدر يفتح شي v2 ما يفتحه.
// والكتابة تروح لخدمة التطبيق الأصلي من معالجه (القاعدة ٤) — هنا نترجم الشكل بس.
func (s *Service) fwd(r *http.Request, method, path string, body any) (int, []byte) {
	var rd io.Reader = http.NoBody
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	in := httptest.NewRequest(method, path, rd).WithContext(r.Context())
	in.RemoteAddr = r.RemoteAddr
	for _, h := range []string{"X-Forwarded-For", "X-Real-Ip", "User-Agent"} {
		if v := r.Header.Get(h); v != "" {
			in.Header.Set(h, v)
		}
	}
	if body != nil {
		in.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	s.rt.ServeHTTP(rec, in)
	return rec.Code, rec.Body.Bytes()
}

// get ينادي ويفك الرد بـdst. الرد اللي مو 2xx ينرد للواجهة كما هو (نفس الرسالة ونفس الرقم) ويرجع false.
func (s *Service) get(w http.ResponseWriter, r *http.Request, method, path string, body, dst any) bool {
	code, b := s.fwd(r, method, path, body)
	if code < 200 || code > 299 {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(code)
		w.Write(b)
		return false
	}
	if dst != nil {
		if err := json.Unmarshal(b, dst); err != nil {
			httpx.Fail(w, err)
			return false
		}
	}
	return true
}

// pass ينادي ويرجع الرد كما هو (الشكل نفسه بالقديم وv2).
func (s *Service) pass(w http.ResponseWriter, r *http.Request, method, path string, body any) {
	code, b := s.fwd(r, method, path, body)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	w.Write(b)
}

// readBody يقرا جسم الطلب القديم كـmap (الواجهة القديمة ترسل حقول زايدة — نختار اللي نحتاجه ونرسله لـv2 بصرامته).
func readBody(r *http.Request) map[string]any {
	out := map[string]any{}
	if r.Body != nil {
		_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&out)
	}
	return out
}

// handle يسجّل مسار توافق على فعل v2 الأصلي. النطاق ينقرا بأول المعالج (القاعدة ٩) — والفلترة الحقيقية بالمسار الأصلي.
func (s *Service) handle(pattern string, act core.Action, h http.HandlerFunc) {
	s.rt.Handle(pattern, act, func(w http.ResponseWriter, r *http.Request) {
		if d, ok := core.Lookup(act); ok && d.UnitBound() {
			_ = core.ScopeOf(r)
		}
		h(w, r)
	})
}

func jsonUnmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }

// getList مثل get بس يقبل الشكلين من v2: مصفوفة خام أو {"list": [...]}.
func (s *Service) getList(w http.ResponseWriter, r *http.Request, path string, dst any) bool {
	var raw json.RawMessage
	if !s.get(w, r, "GET", path, nil, &raw) {
		return false
	}
	if len(raw) > 0 && raw[0] == '{' {
		var wrap struct {
			List json.RawMessage `json:"list"`
		}
		if err := json.Unmarshal(raw, &wrap); err != nil || wrap.List == nil {
			httpx.Fail(w, fmt.Errorf("oldui: رد %s مو قائمة", path))
			return false
		}
		raw = wrap.List
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		httpx.Fail(w, err)
		return false
	}
	return true
}
