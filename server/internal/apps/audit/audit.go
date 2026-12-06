// Package audit — سجل كل كتابة وكل رفض. يُضاف بس، ما يتعدل ولا ينحذف (القاعدة تمنع).
package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"sync/atomic"

	"alamani/internal/core"
	"alamani/internal/platform/db"
)

func init() {
	db.Register(db.Migration{Version: 1, App: "audit", Name: "audit_log", SQL: `
CREATE TABLE audit_log (
	id          bigserial PRIMARY KEY,
	at          timestamptz NOT NULL DEFAULT now(),
	actor_kind  text NOT NULL CHECK (actor_kind IN ('anonymous','staff','customer','agent','partner','system')),
	actor_id    uuid,
	action      text NOT NULL CHECK (action ~ '^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$'),
	target_type text,
	target_id   text,
	changes     jsonb NOT NULL DEFAULT '{}'::jsonb,
	outcome     text NOT NULL CHECK (outcome IN ('ok','denied','failed')),
	reason      text,
	ip          text,
	CHECK ((target_type IS NULL) = (target_id IS NULL))
);
CREATE INDEX audit_log_target ON audit_log (target_type, target_id, at DESC);
CREATE INDEX audit_log_actor  ON audit_log (actor_id, at DESC);
CREATE FUNCTION audit_log_append_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'audit_log: السجل يُضاف بس — ما يتعدل ولا ينحذف'; END $$;
CREATE TRIGGER audit_log_no_change BEFORE UPDATE OR DELETE ON audit_log
	FOR EACH ROW EXECUTE FUNCTION audit_log_append_only();
`})
}

// Entry سطر بالسجل. Changes: {"field": {"old": x, "new": y}} أو أي شي يوضح شنو صار.
type Entry struct {
	ActorKind  string
	ActorID    string // فاضي = بلا حساب
	Action     core.Action
	TargetType string
	TargetID   string
	Changes    any
	Outcome    string // ok · denied · failed
	Reason     string
	IP         string
}

// Execer ‹*sql.Tx› أو ‹*sql.DB›. الكتابة الناجحة تتسجل **بنفس المعاملة** (Tx) —
// لو السجل فشل، الكتابة كلها ترجع.
type Execer interface {
	ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error)
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func Record(ctx context.Context, x Execer, e Entry) error {
	if e.Outcome == "" {
		e.Outcome = "ok"
	}
	ch := []byte("{}")
	if e.Changes != nil {
		b, err := json.Marshal(e.Changes)
		if err != nil {
			return err
		}
		ch = b
	}
	_, err := x.ExecContext(ctx, `INSERT INTO audit_log
		(actor_kind, actor_id, action, target_type, target_id, changes, outcome, reason, ip)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		e.ActorKind, nullStr(e.ActorID), string(e.Action), nullStr(e.TargetType), nullStr(e.TargetID),
		ch, e.Outcome, nullStr(e.Reason), nullStr(e.IP))
	return err
}

// FromActor يملي منو سوّاها من الممثل.
func FromActor(a core.Actor, e Entry) Entry {
	e.ActorKind, e.ActorID = string(a.Kind), a.ID
	return e
}

// Recorder يسجل رفض المحرك (core.Recorder). الرفض بلا معاملة، فيكتب مباشرة.
type Recorder struct{ DB *sql.DB }

func (r Recorder) Denied(ctx context.Context, a core.Actor, code core.Action, reason string, req *http.Request) {
	if r.DB == nil {
		return
	}
	if err := Record(ctx, r.DB, FromActor(a, Entry{Action: code, Outcome: "denied", Reason: reason, IP: ClientIP(req)})); err != nil {
		log.Printf("audit: تعذر تسجيل الرفض: %v", err)
	}
}

// ClientIP عنوان الطالب (بلا منفذ). X-Real-IP نصدّقه **بس إذا الطلب جاي من بروكسي مسجّل** بـTRUSTED_PROXIES —
// مراجعة 12-04: چان أي واحد يگدر يكتب عنوان شبكة الشركة بالهيدر ويبصم من البيت (الحضور ٢.١).
// مراجعة الهجوم (C37): چان ينصدّق من أي عنوان داخلي/محلي — فحد الدخول ينكسر وعنوان السجل ينزوّر.
// والعنوان بلا منفذ: كل اتصال جديد چان ياخذ مفتاح جديد.
func ClientIP(r *http.Request) string {
	if r == nil {
		return ""
	}
	host := hostOnly(r.RemoteAddr)
	v := strings.TrimSpace(r.Header.Get("X-Real-IP"))
	if trustedProxy(host) {
		if ip := net.ParseIP(v); ip != nil { // قيمة مو عنوان = ما ننصدقها
			return ip.String()
		}
	} else if v != "" || r.Header.Get("X-Forwarded-For") != "" {
		noteIgnoredProxy(host)
	}
	return host
}

// مراجعة الهجوم C11، C37 (الجولة الثانية): هيدر بروكسي جاي من عنوان محلي/داخلي مو مسجّل = غالباً
// السيرفر ورا Caddy وTRUSTED_PROXIES مو مضبوط — كل الناس تبين بعنوان البروكسي: قفل الدخول يصير للكل،
// وحد الدقيقة للموقع كله، والحضور يشوف عنوان واحد. ننبّه بالسجل مرة (والفحص يقراه بـProxyHeadersIgnored).
var ignoredProxy atomic.Bool

func noteIgnoredProxy(host string) {
	ip := net.ParseIP(host)
	if ip == nil || !(ip.IsLoopback() || ip.IsPrivate()) {
		return
	}
	if ignoredProxy.CompareAndSwap(false, true) {
		log.Printf("⚠️ طلبات ويا X-Real-IP/X-Forwarded-For جاية من %s وهو مو بـTRUSTED_PROXIES — الهيدر ما ينصدّق وكل الناس تبين %s "+
			"(قفل الدخول، حد المحاولات، والحضور). ورا Caddy على نفس الجهاز: TRUSTED_PROXIES=127.0.0.1", host, host)
	}
}

// ProxyHeadersIgnored صار طلب من بروكسي مو مسجّل (شوف noteIgnoredProxy).
func ProxyHeadersIgnored() bool { return ignoredProxy.Load() }

func hostOnly(remote string) string {
	if h, _, err := net.SplitHostPort(remote); err == nil {
		return h
	}
	return remote
}

var proxies atomic.Pointer[[]*net.IPNet]

// SetTrustedProxies عناوين البروكسي اللي نصدّق X-Real-IP منها (مفصولة بفاصلة: عنوان أو CIDR).
// فاضي = ولا واحد (الافتراضي). Caddy على نفس الجهاز: TRUSTED_PROXIES=127.0.0.1 ويا header_up X-Real-IP {remote_host}.
func SetTrustedProxies(list string) error {
	var nets []*net.IPNet
	for _, p := range strings.Split(list, ",") {
		if p = strings.TrimSpace(p); p == "" {
			continue
		}
		if !strings.Contains(p, "/") {
			ip := net.ParseIP(p)
			if ip == nil {
				return fmt.Errorf("TRUSTED_PROXIES: عنوان غلط %q", p)
			}
			bits := 128
			if ip.To4() != nil {
				ip, bits = ip.To4(), 32
			}
			nets = append(nets, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
			continue
		}
		_, n, err := net.ParseCIDR(p)
		if err != nil {
			return fmt.Errorf("TRUSTED_PROXIES: %q مو CIDR", p)
		}
		nets = append(nets, n)
	}
	proxies.Store(&nets)
	ignoredProxy.Store(false)
	return nil
}

func trustedProxy(host string) bool {
	ip := net.ParseIP(host)
	nets := proxies.Load()
	if ip == nil || nets == nil {
		return false
	}
	for _, n := range *nets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}
