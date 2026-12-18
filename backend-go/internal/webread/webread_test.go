package webread

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/text/encoding/charmap"
)

type netConn = net.Conn

func encode1256(t *testing.T, s string) []byte {
	b, err := charmap.Windows1256.NewEncoder().Bytes([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestCheckURLRejects(t *testing.T) {
	bad := []string{
		"", "ftp://example.com/x", "file:///etc/passwd", "gopher://example.com", "javascript:alert(1)",
		"http://user:pass@example.com/", "https://example.com:8080/", "http://example.com:22",
		"http://localhost/", "http://LOCALHOST./x", "http://db:5432/", "http://backend/api", "http://whisper",
		"http://printer.local/", "http://metadata.google.internal/", "http://router.lan", "http://a.localhost",
		"http://127.0.0.1/", "http://127.1.2.3/", "http://0.0.0.0/", "http://10.1.2.3/", "http://172.17.0.2/",
		"http://192.168.1.1/", "http://169.254.169.254/latest/meta-data/", "http://100.64.0.1/",
		"http://[::1]/", "http://[fd00::1]/", "http://[fe80::1]/", "http://[::ffff:127.0.0.1]/",
		"http://[::ffff:10.0.0.1]/", "http://[64:ff9b::a00:1]/", "http://[2002:a00:1::]/",
		"http://2130706433/", "http://0x7f.1/", "http://017700000001/", "http://224.0.0.1/", "http://255.255.255.255/",
	}
	for _, s := range bad {
		if _, err := CheckURL(s); err == nil {
			t.Errorf("CheckURL(%q) قبل رابط لازم ينرفض", s)
		}
	}
}

func TestCheckURLAccepts(t *testing.T) {
	good := []string{
		"https://example.com", "http://example.com/a?b=c#frag", "https://www.alamani.iq/ar/about",
		"https://EXAMPLE.com:443/x", "http://8.8.8.8/", "https://[2606:4700:4700::1111]/",
		"https://xn--mgbh0fb.xn--kgbechtv/", "https://sub.domain.co.uk/path",
	}
	for _, s := range good {
		u, err := CheckURL(s)
		if err != nil {
			t.Errorf("CheckURL(%q) رفض رابط سليم: %v", s, err)
			continue
		}
		if u.Fragment != "" {
			t.Errorf("CheckURL(%q) خلّى الـfragment", s)
		}
	}
}

func TestBlockedIP(t *testing.T) {
	for _, s := range []string{"127.0.0.1", "10.0.0.5", "172.31.255.255", "192.168.0.10", "169.254.169.254",
		"100.100.100.100", "0.1.2.3", "::1", "fc00::5", "fe80::1", "::ffff:192.168.1.1", "198.18.0.1", "240.0.0.1"} {
		if !BlockedIP(netip.MustParseAddr(s)) {
			t.Errorf("%s لازم يكون ممنوع", s)
		}
	}
	for _, s := range []string{"8.8.8.8", "1.1.1.1", "142.250.185.78", "2606:4700:4700::1111", "172.32.0.1", "11.0.0.1"} {
		if BlockedIP(netip.MustParseAddr(s)) {
			t.Errorf("%s عنوان عام وانمنع", s)
		}
	}
}

// القارئ الحقيقي ما يوصل لسيرفر على 127.0.0.1 حتى لو الرابط عبر الفحص الأولي — الفحص وقت الاتصال.
func TestFetchBlocksLoopbackAtDial(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("السيرفر الداخلي انوصل — الحارس فشل")
	}))
	defer srv.Close()
	// نتجاوز CheckURL (المنفذ واسم الـIP) حتى نفحص حارس الاتصال نفسه
	f := New()
	req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	_, err := f.client.Do(req)
	if err == nil || !errors.Is(err, ErrBlocked) {
		t.Fatalf("لازم ErrBlocked، صار: %v", err)
	}
}

// سيرفر اختبار: نعبّر 127.0.0.1 بس (عنوان سيرفر الاختبار)، والباقي يبقى ممنوع.
func testFetcher() *Fetcher {
	return NewWith(Options{Allow: func(ip netip.Addr) bool { return ip == netip.MustParseAddr("127.0.0.1") }})
}

// يبدّل منفذ سيرفر الاختبار بالرابط ويخلي الفحص الأولي يعبر: الرابط اسم عام (example.test) والنقل
// يروح لسيرفر الاختبار.
func viaTestServer(f *Fetcher, srv *httptest.Server) {
	addr := strings.TrimPrefix(srv.URL, "http://")
	tr := f.client.Transport.(*http.Transport)
	dial := tr.DialContext
	tr.DialContext = func(ctx context.Context, network, _ string) (netConn, error) {
		return dial(ctx, network, addr)
	}
}

func TestFetchRedirectToInternalBlocked(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/go-meta":
			http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
		case "/go-db":
			http.Redirect(w, r, "http://db:5432/", http.StatusFound)
		case "/go-port":
			http.Redirect(w, r, "http://example.test:6379/", http.StatusFound)
		}
	}))
	defer srv.Close()
	f := testFetcher()
	viaTestServer(f, srv)
	for _, p := range []string{"/go-meta", "/go-db", "/go-port"} {
		_, err := f.Fetch(context.Background(), "http://example.test"+p)
		if err == nil {
			t.Errorf("%s: التحويل لعنوان داخلي عبر", p)
		}
	}
}

const arabicPage = `<!doctype html><html lang="ar"><head>
<meta charset="windows-1256"><title>شركة النور للطاقة</title>
<meta name="description" content="ألواح شمسية وانفرترات بأسعار الجملة">
<meta property="og:site_name" content="النور">
<script>var x = "لا تقرا هذا";</script>
<script type="application/ld+json">{"@type":"Product","name":"لوح 550 واط","offers":{"price":"95000","priceCurrency":"IQD"}}</script>
<style>.a{color:red}</style>
</head><body>
<nav><a href="/">الرئيسية</a> <a href="/about">من نحن</a></nav>
<h1>عروض الشتاء</h1>
<p>لوح شمسي 550 واط بسعر <b>95,000</b> دينار.</p>
<div style="display:none">نص مخفي ما ينقرا</div>
<ul><li>انفرتر 6 كيلو</li><li>بطارية ليثيوم</li></ul>
<table><tr><th>المنتج</th><th>السعر</th></tr><tr><td>انفرتر</td><td>650,000</td></tr></table>
<img src="/p.jpg" alt="صورة اللوح">
<footer>للتواصل: <a href="tel:+9647700000000">اتصل بنا</a> <a href="mailto:info@example.test">الإيميل</a>
<a href="https://other.example/x#top">شريكنا</a> <a href="javascript:void(0)">لا</a></footer>
</body></html>`

func TestFetchArabicHTML(t *testing.T) {
	// الصفحة بترميز windows-1256 (شائع بالمواقع العربية القديمة) — لازم تنقرا عربي سليم
	enc := encode1256(t, arabicPage)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write(enc)
	}))
	defer srv.Close()
	f := testFetcher()
	viaTestServer(f, srv)
	p, err := f.Fetch(context.Background(), "http://shop.example.test/offers")
	if err != nil {
		t.Fatal(err)
	}
	if p.Kind != KindHTML || p.Title != "شركة النور للطاقة" || p.Description != "ألواح شمسية وانفرترات بأسعار الجملة" || p.SiteName != "النور" || p.Lang != "ar" {
		t.Fatalf("الميتا غلط: %+v", p)
	}
	for _, want := range []string{"# عروض الشتاء", "لوح شمسي 550 واط بسعر 95,000 دينار.", "- انفرتر 6 كيلو", "المنتج | السعر", "انفرتر | 650,000", "للتواصل"} {
		if !strings.Contains(p.Text, want) {
			t.Errorf("النص ناقصه %q:\n%s", want, p.Text)
		}
	}
	for _, bad := range []string{"لا تقرا هذا", "color:red", "نص مخفي", "الرئيسية"} {
		if strings.Contains(p.Text, bad) {
			t.Errorf("النص بيه شي لازم ينشال %q", bad)
		}
	}
	if !strings.Contains(p.JSONLD, "95000") {
		t.Errorf("JSON-LD ناقص: %q", p.JSONLD)
	}
	links := map[string]string{}
	for _, l := range p.Links {
		links[l.URL] = l.Text
	}
	if links["http://shop.example.test/about"] != "من نحن" || links["https://other.example/x"] != "شريكنا" {
		t.Errorf("الروابط غلط: %+v", p.Links)
	}
	for u := range links {
		if strings.Contains(u, "javascript") || strings.Contains(u, "#") {
			t.Errorf("رابط ما لازم ينجمع: %s", u)
		}
	}
	if fmt.Sprint(p.Contacts) != "[+9647700000000 info@example.test]" {
		t.Errorf("التواصل غلط: %v", p.Contacts)
	}
	if len(p.Images) != 1 || p.Images[0] != "صورة اللوح" {
		t.Errorf("الصور غلط: %v", p.Images)
	}
}

func TestFetchPDFAndImage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/doc":
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write([]byte("%PDF-1.4\n1 0 obj<<>>endobj\n%%EOF"))
		case "/pic":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte("\x89PNG\r\n\x1a\n"))
		case "/json":
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_, _ = w.Write([]byte(`{"سعر": 5}`))
		}
	}))
	defer srv.Close()
	f := testFetcher()
	viaTestServer(f, srv)
	p, err := f.Fetch(context.Background(), "http://files.example.test/doc")
	if err != nil || p.Kind != KindPDF || len(p.PDF) == 0 {
		t.Fatalf("PDF: %v %+v", err, p)
	}
	p, err = f.Fetch(context.Background(), "http://files.example.test/pic")
	if err != nil || p.Kind != KindImage {
		t.Fatalf("صورة: %v %+v", err, p)
	}
	p, err = f.Fetch(context.Background(), "http://files.example.test/json")
	if err != nil || p.Kind != KindText || p.Text != `{"سعر": 5}` {
		t.Fatalf("JSON: %v %+v", err, p)
	}
}

func TestFetchSizeCap(t *testing.T) {
	big := "<html><body><p>" + strings.Repeat("ا", maxPageBytes) + "</p></body></html>"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(big))
	}))
	defer srv.Close()
	f := testFetcher()
	viaTestServer(f, srv)
	p, err := f.Fetch(context.Background(), "http://big.example.test/")
	if err != nil {
		t.Fatal(err)
	}
	if !p.Truncated || p.Bytes != maxPageBytes {
		t.Fatalf("الحد ما اشتغل: truncated=%v bytes=%d", p.Truncated, p.Bytes)
	}
}

func TestBaseHref(t *testing.T) {
	p := &Page{}
	base, _ := url.Parse("https://a.example/x/y")
	extractHTML(strings.NewReader(`<html><head><base href="https://cdn.example/root/"></head><body><a href="page">ص</a></body></html>`), base, p)
	if len(p.Links) != 1 || p.Links[0].URL != "https://cdn.example/root/page" {
		t.Fatalf("base href: %+v", p.Links)
	}
}
