// Package webread يفتح رابط خارجي ويقراه (ع 12-18): «من ادزله رابط موقع… اريده يزوره ويشوفه
// وينطيني عليه تقرير». كمال وماتركس يستعملونه عبر أداة open_link.
//
// 🔴 الحارس (SSRF): الرابط يجي من مستخدم (وممكن من صفحة انقرت قبله)، فلازم ما يوصل لأي شي داخلي:
// القاعدة، الباك إند، حاويات الدوكر، عنوان بيانات السحابة 169.254.169.254، الشبكة المحلية.
//   - http وhttps بس، المنفذ 80 أو 443 بس، وبلا user:pass بالرابط.
//   - أسماء داخلية (localhost، اسم بلا نقطة مثل db أو backend، ‎.local، ‎.internal…) مرفوضة قبل أي اتصال.
//   - العنوان يتفحص **وقت الاتصال نفسه** (Dialer.Control) على الـIP الحقيقي — فلا خدعة DNS
//     (اسم عام يرجّع 127.0.0.1) ولا تحويل (redirect) لعنوان داخلي تعبر.
//   - بلا بروكسي البيئة: الاتصال مباشر حتى الفحص يشوف العنوان الحقيقي.
package webread

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"syscall"
)

// ErrBlocked الرابط يأشر على عنوان داخلي أو ممنوع.
var ErrBlocked = errors.New("الرابط ممنوع: يأشر على عنوان داخلي أو خاص")

// RejectError رابط مرفوض قبل الاتصال (سبب مفهوم للمستخدم).
type RejectError struct{ Msg string }

func (e *RejectError) Error() string { return e.Msg }

func reject(format string, a ...any) error { return &RejectError{Msg: fmt.Sprintf(format, a...)} }

// blockedPrefixes عناوين مو «إنترنت عام»: خاصة، محلية، محجوزة، أو تحمل IPv4 داخلها.
var blockedPrefixes = func() []netip.Prefix {
	var out []netip.Prefix
	for _, s := range []string{
		// IPv4
		"0.0.0.0/8",       // «هذا الجهاز»
		"10.0.0.0/8",      // خاص
		"100.64.0.0/10",   // CGNAT
		"127.0.0.0/8",     // loopback
		"169.254.0.0/16",  // link-local + بيانات السحابة 169.254.169.254
		"172.16.0.0/12",   // خاص — شبكات الدوكر هنا
		"192.0.0.0/24",    // IETF
		"192.0.2.0/24",    // توثيق
		"192.88.99.0/24",  // 6to4 relay
		"192.168.0.0/16",  // خاص
		"198.18.0.0/15",   // قياس
		"198.51.100.0/24", // توثيق
		"203.0.113.0/24",  // توثيق
		"224.0.0.0/4",     // multicast
		"240.0.0.0/4",     // محجوز + broadcast
		// IPv6
		"::/128", "::1/128",
		"::ffff:0:0/96", // IPv4 داخل IPv6 (يتفحص بعد Unmap، وهذا احتياط)
		"64:ff9b::/96",  // NAT64 — ممكن يوصل IPv4 داخلي
		"64:ff9b:1::/48",
		"100::/64",      // discard
		"2001::/32",     // Teredo
		"2001:db8::/32", // توثيق
		"2002::/16",     // 6to4 — يحمل IPv4
		"fc00::/7",      // ULA (خاص)
		"fe80::/10",     // link-local
		"fec0::/10",     // site-local قديم
		"ff00::/8",      // multicast
	} {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()

// BlockedIP هل العنوان ممنوع؟ (أي شي مو إنترنت عام)
func BlockedIP(ip netip.Addr) bool {
	if !ip.IsValid() {
		return true
	}
	ip = ip.Unmap()
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsMulticast() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsInterfaceLocalMulticast() {
		return true
	}
	for _, p := range blockedPrefixes {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

// internalSuffixes نطاقات داخلية بالاسم — ترفض قبل الاتصال (رسالة أوضح من فشل الـIP).
var internalSuffixes = []string{".localhost", ".local", ".internal", ".lan", ".home", ".corp", ".intranet", ".localdomain", ".home.arpa", ".in-addr.arpa", ".ip6.arpa"}

var numericLabelRe = regexp.MustCompile(`^(0x[0-9a-f]*|[0-9]+)$`)

// CheckURL يفحص الرابط قبل الاتصال ويرجّعه مرتّب. (الفحص الحقيقي للعنوان وقت الاتصال.)
func CheckURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, reject("الرابط فارغ")
	}
	if len(raw) > 2048 {
		return nil, reject("الرابط طويل كلش")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, reject("الرابط مو صحيح")
	}
	u.Scheme = strings.ToLower(u.Scheme)
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, reject("بس روابط http أو https (هذا %q)", u.Scheme)
	}
	if u.User != nil {
		return nil, reject("الرابط بيه اسم مستخدم أو كلمة سر — ممنوع")
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "" {
		return nil, reject("الرابط بلا عنوان موقع")
	}
	switch p := u.Port(); p {
	case "", "80", "443":
	default:
		return nil, reject("المنفذ %s ممنوع — بس 80 و443", p)
	}
	if ip, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		if BlockedIP(ip) {
			return nil, ErrBlocked
		}
	} else {
		if host == "localhost" || !strings.Contains(host, ".") {
			return nil, ErrBlocked
		}
		for _, s := range internalSuffixes {
			if strings.HasSuffix(host, s) {
				return nil, ErrBlocked
			}
		}
		// آخر مقطع رقم (مثل 2130706433 أو 0x7f.1 أو 10.1): مو اسم موقع — ماكو نطاق أعلى رقمي،
		// وبعض المحللات تفهمها IP بصيغة غريبة.
		if numericLabelRe.MatchString(host[strings.LastIndex(host, ".")+1:]) {
			return nil, ErrBlocked
		}
	}
	u.Fragment, u.RawFragment = "", ""
	return u, nil
}

// dialControl يفحص الـIP الحقيقي لحظة الاتصال — هنا ينصاد DNS rebinding والتحويل لعنوان داخلي.
func dialControl(allow func(netip.Addr) bool) func(network, address string, _ syscall.RawConn) error {
	return func(network, address string, _ syscall.RawConn) error {
		if network != "tcp4" && network != "tcp6" && network != "tcp" {
			return ErrBlocked
		}
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return ErrBlocked
		}
		ip, err := netip.ParseAddr(host)
		if err != nil {
			return ErrBlocked
		}
		if allow != nil && allow(ip) {
			return nil
		}
		if BlockedIP(ip) {
			return ErrBlocked
		}
		return nil
	}
}
