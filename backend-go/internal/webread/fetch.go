package webread

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html/charset"
)

const (
	maxPageBytes = 3 << 20  // صفحة أو نص: ٣ ميغا
	maxPDFBytes  = 10 << 20 // PDF: ١٠ ميغا (يروح للنموذج كوثيقة)
	maxRedirects = 5
	fetchTimeout = 25 * time.Second
)

// Kind نوع الي انفتح.
type Kind string

const (
	KindHTML  Kind = "html"
	KindText  Kind = "text"
	KindPDF   Kind = "pdf"
	KindImage Kind = "image"
	KindOther Kind = "other"
)

// Link رابط لكيناه بالصفحة.
type Link struct {
	URL  string
	Text string
}

// Page الي رجع من الرابط.
type Page struct {
	URL         string // الرابط الأخير (بعد التحويلات)
	Status      int
	Kind        Kind
	ContentType string
	Bytes       int
	Truncated   bool // الصفحة أكبر من الحد وانقصت

	Title       string
	Description string
	SiteName    string
	Lang        string
	Text        string   // النص المقروء
	Links       []Link   // روابط الصفحة (مطلقة، http/https)
	Contacts    []string // tel: وmailto:
	Images      []string // نص الصور البديل (alt)
	JSONLD      string   // بيانات منظمة (منتج، شركة، سعر…) إذا موجودة
	ScriptHeavy bool     // نص قليل وسكربتات كثيرة = الصفحة تنبني بجافاسكربت
	PDF         []byte
}

// Fetcher يفتح الروابط بالحارس.
type Fetcher struct {
	client *http.Client
}

// Options للاختبار بس: allow يعبّر عناوين معيّنة (سيرفر الاختبار على 127.0.0.1)،
// وproxy يمرر الطلب ببروكسي (الفحص الحي بمكان ما يطلع للنت إلا ببروكسي).
type Options struct {
	Allow func(netip.Addr) bool
	Proxy func(*http.Request) (*url.URL, error)
}

// New القارئ الحقيقي: بلا بروكسي، وكل عنوان داخلي ممنوع.
func New() *Fetcher { return NewWith(Options{}) }

// NewWith مثل New بخيارات الاختبار.
func NewWith(o Options) *Fetcher {
	dialer := &net.Dialer{Timeout: 8 * time.Second, KeepAlive: -1, Control: dialControl(o.Allow)}
	tr := &http.Transport{
		Proxy:                  o.Proxy, // nil = اتصال مباشر (مقصود: الحارس يشوف العنوان الحقيقي)
		DialContext:            dialer.DialContext,
		ForceAttemptHTTP2:      true,
		TLSHandshakeTimeout:    8 * time.Second,
		ResponseHeaderTimeout:  15 * time.Second,
		MaxResponseHeaderBytes: 64 << 10,
		DisableKeepAlives:      true,
		MaxIdleConns:           1,
	}
	c := &http.Client{
		Transport: tr,
		Timeout:   fetchTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return errors.New("تحويلات كثيرة")
			}
			_, err := CheckURL(req.URL.String())
			return err
		},
	}
	return &Fetcher{client: c}
}

const userAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36"

// Fetch يفتح الرابط ويرجّع محتواه مقروء.
func (f *Fetcher) Fetch(ctx context.Context, raw string) (*Page, error) {
	u, err := CheckURL(raw)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errors.New("الرابط مو صحيح")
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,text/plain;q=0.8,application/pdf;q=0.8,*/*;q=0.5")
	req.Header.Set("Accept-Language", "ar,en;q=0.8")
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, friendlyErr(err)
	}
	defer resp.Body.Close()

	p := &Page{URL: resp.Request.URL.String(), Status: resp.StatusCode}
	ct := resp.Header.Get("Content-Type")
	mt, _, _ := mime.ParseMediaType(ct)
	mt = strings.ToLower(mt)
	p.ContentType = mt

	limit := int64(maxPageBytes)
	if mt == "application/pdf" {
		limit = maxPDFBytes
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil && len(body) == 0 {
		return nil, fmt.Errorf("انقطع التحميل: %v", err)
	}
	if int64(len(body)) > limit {
		body, p.Truncated = body[:limit], true
	}
	p.Bytes = len(body)
	if mt == "" || mt == "application/octet-stream" || mt == "binary/octet-stream" {
		mt = strings.ToLower(strings.SplitN(http.DetectContentType(body), ";", 2)[0])
		if bytes.HasPrefix(body, []byte("%PDF-")) {
			mt = "application/pdf"
		}
		p.ContentType = mt
	}

	switch {
	case mt == "text/html" || mt == "application/xhtml+xml":
		p.Kind = KindHTML
		r, err := charset.NewReader(bytes.NewReader(body), ct)
		if err != nil {
			r = bytes.NewReader(body)
		}
		extractHTML(r, resp.Request.URL, p)
	case mt == "application/pdf":
		if p.Truncated {
			return nil, fmt.Errorf("ملف PDF أكبر من %d ميغا", maxPDFBytes>>20)
		}
		if !bytes.HasPrefix(body, []byte("%PDF-")) {
			return nil, errors.New("الملف يگول PDF بس محتواه مو PDF")
		}
		p.Kind, p.PDF = KindPDF, body
	case strings.HasPrefix(mt, "text/") || mt == "application/json" || mt == "application/xml" ||
		strings.HasSuffix(mt, "+xml") || strings.HasSuffix(mt, "+json"):
		p.Kind = KindText
		r, err := charset.NewReader(bytes.NewReader(body), ct)
		if err != nil {
			r = bytes.NewReader(body)
		}
		b, _ := io.ReadAll(r)
		p.Text = strings.ToValidUTF8(string(b), "")
	case strings.HasPrefix(mt, "image/"):
		p.Kind = KindImage
	default:
		p.Kind = KindOther
	}
	return p, nil
}

// friendlyErr رسالة مفهومة بدل خطأ الشبكة الخام.
func friendlyErr(err error) error {
	if errors.Is(err, ErrBlocked) {
		return ErrBlocked
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return errors.New("الموقع ما موجود (اسمه ما ينحل) — تأكد من الرابط")
	}
	if errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "Client.Timeout") {
		return errors.New("الموقع ما رد بالوقت — بطيء أو واقف")
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "تحويلات كثيرة"):
		return errors.New("الموقع يحوّل من رابط لرابط بلا نهاية")
	case strings.Contains(msg, "certificate"), strings.Contains(msg, "x509"), strings.Contains(msg, "tls"):
		return errors.New("شهادة أمان الموقع (HTTPS) مو سليمة — ما فتحته")
	case strings.Contains(msg, "connection refused"):
		return errors.New("الموقع رفض الاتصال")
	}
	// رفض الحارس للتحويل (CheckRedirect) يجي ملفوف بـurl.Error
	var re *RejectError
	if errors.As(err, &re) {
		return re
	}
	return errors.New("ما گدرت أفتح الموقع")
}
