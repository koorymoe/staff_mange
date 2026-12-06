package audit_test

import (
	"context"
	"net/http/httptest"
	"testing"

	"alamani/internal/apps/audit"
	"alamani/internal/core"
	"alamani/internal/platform/dbtest"
)

func TestAuditLog(t *testing.T) {
	conn := dbtest.Open(t)
	ctx := context.Background()
	who := core.Actor{Kind: core.Staff, ID: "00000000-0000-0000-0000-000000000001"}

	// كتابة عادية ويا التغييرات
	if err := audit.Record(ctx, conn, audit.Entry{ActorKind: "system", Action: "system.health", TargetType: "x", TargetID: "1", Changes: map[string]any{"a": []int{1, 2}}}); err != nil {
		t.Fatal(err)
	}
	var outcome, changes string
	conn.QueryRow(`SELECT outcome, changes::text FROM audit_log WHERE target_id = '1'`).Scan(&outcome, &changes)
	if outcome != "ok" || changes != `{"a": [1, 2]}` {
		t.Errorf("السطر: %s %s", outcome, changes)
	}

	// المعاملة: لو رجعت، السطر يرجع وياها
	tx, _ := conn.BeginTx(ctx, nil)
	audit.Record(ctx, tx, audit.Entry{ActorKind: "system", Action: "system.health", TargetType: "x", TargetID: "rolled"})
	tx.Rollback()
	var n int
	conn.QueryRow(`SELECT count(*) FROM audit_log WHERE target_id = 'rolled'`).Scan(&n)
	if n != 0 {
		t.Error("سطر من معاملة راجعة بقى بالسجل")
	}

	// القاعدة ترفض السطر الغلط
	for why, e := range map[string]audit.Entry{
		"فعل بصيغة غلط":   {ActorKind: "system", Action: "Bad Action"},
		"نوع ممثل غلط":    {ActorKind: "robot", Action: "system.health"},
		"نتيجة مو معروفة": {ActorKind: "system", Action: "system.health", Outcome: "maybe"},
		"هدف بلا رقم":     {ActorKind: "system", Action: "system.health", TargetType: "x"},
	} {
		if audit.Record(ctx, conn, e) == nil {
			t.Errorf("القاعدة قبلت: %s", why)
		}
	}

	// الرفض ينسجل بلا معاملة، ويا الـIP من Caddy (مسجّل بروكسي)
	trust(t, "127.0.0.1")
	req := httptest.NewRequest("GET", "/api/v1/x", nil)
	req.RemoteAddr = "127.0.0.1:41000" // Caddy على نفس الجهاز
	req.Header.Set("X-Real-IP", "203.0.113.7")
	audit.Recorder{DB: conn}.Denied(ctx, who, "system.catalog", "no_grant", req)
	var ip, reason, kind string
	conn.QueryRow(`SELECT ip, reason, actor_kind FROM audit_log WHERE outcome = 'denied'`).Scan(&ip, &reason, &kind)
	if ip != "203.0.113.7" || reason != "no_grant" || kind != "staff" {
		t.Errorf("الرفض: ip=%q reason=%q kind=%q", ip, reason, kind)
	}
	if got := audit.ClientIP(httptest.NewRequest("GET", "/", nil)); got == "" {
		t.Error("بلا X-Real-IP لازم ياخذ RemoteAddr")
	}
	spoof := httptest.NewRequest("GET", "/", nil)
	spoof.RemoteAddr = "198.51.100.9:5000" // مباشرة من برّا
	spoof.Header.Set("X-Real-IP", "10.0.0.5")
	if got := audit.ClientIP(spoof); got != "198.51.100.9" {
		t.Errorf("TestRule_2_1_NoSpoofedIP (الهيدر من برّا ما ينصدّق): %q", got)
	}
	audit.Recorder{}.Denied(ctx, who, "system.catalog", "x", req) // بلا قاعدة: ما يطيح

	// يُضاف بس
	for _, bad := range []string{`UPDATE audit_log SET reason = 'x'`, `DELETE FROM audit_log`} {
		if _, err := conn.Exec(bad); err == nil {
			t.Errorf("القاعدة قبلت: %s", bad)
		}
	}
}

func trust(t *testing.T, list string) {
	t.Helper()
	if err := audit.SetTrustedProxies(list); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { audit.SetTrustedProxies("") })
}

// مراجعة الهجوم C37: X-Real-IP ينصدّق بس من بروكسي مسجّل — مو من أي عنوان محلي/داخلي —
// والعنوان بلا منفذ (حد الدخول ومفتاحه، وعنوان السجل).
func TestFix_C37_RealIPOnlyFromConfiguredProxy(t *testing.T) {
	ip := func(remote, hdr string) string {
		r := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
		r.RemoteAddr = remote
		if hdr != "" {
			r.Header.Set("X-Real-IP", hdr)
		}
		return audit.ClientIP(r)
	}
	// بلا إعداد: ولا عنوان ينصدّق — حتى المحلي
	trust(t, "")
	if got := ip("127.0.0.1:41000", "10.3.0.7"); got != "127.0.0.1" {
		t.Errorf("بلا بروكسي مسجّل المحلي انصدّق: %q", got)
	}
	if got := ip("10.0.0.5:5000", "203.0.113.250"); got != "10.0.0.5" {
		t.Errorf("عنوان داخلي انصدّق: %q", got)
	}
	// البروكسي المسجّل بس
	trust(t, "127.0.0.1, 172.18.0.0/16")
	if got := ip("127.0.0.1:41000", "203.0.113.7"); got != "203.0.113.7" {
		t.Errorf("البروكسي المسجّل: %q", got)
	}
	if got := ip("172.18.0.3:41000", "203.0.113.8"); got != "203.0.113.8" {
		t.Errorf("شبكة البروكسي: %q", got)
	}
	if got := ip("192.168.1.20:5000", "203.0.113.9"); got != "192.168.1.20" {
		t.Errorf("عنوان داخلي مو مسجّل انصدّق: %q", got)
	}
	if got := ip("127.0.0.1:41000", "not-an-ip"); got != "127.0.0.1" {
		t.Errorf("قيمة مو عنوان انصدّقت: %q", got)
	}
	// المنفذ ما يدخل بالمفتاح
	if ip("198.51.100.9:5000", "") != ip("198.51.100.9:6000", "") {
		t.Error("كل اتصال ياخذ عنوان جديد (المنفذ)")
	}
	if audit.SetTrustedProxies("nope") == nil || audit.SetTrustedProxies("10.0.0.0/99") == nil {
		t.Error("إعداد غلط انقبل")
	}
}

// مراجعة الهجوم C11، C37 (الجولة الثانية): السيرفر ورا بروكسي وTRUSTED_PROXIES مو مضبوط = كل الناس
// تبين بعنوان واحد (قفل الدخول يرجع للحساب كله). هيدر البروكسي من عنوان محلي مو مسجّل ينلاحظ وينبّه.
func TestFix_C11_C37_UnconfiguredProxyIsNoticed(t *testing.T) {
	req := func(remote, hdr, val string) {
		r := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
		r.RemoteAddr = remote
		if hdr != "" {
			r.Header.Set(hdr, val)
		}
		audit.ClientIP(r)
	}
	trust(t, "")
	req("127.0.0.1:1", "", "")
	req("203.0.113.4:1", "X-Real-IP", "10.0.0.1") // من برّا: مو بروكسي — بس مهاجم
	if audit.ProxyHeadersIgnored() {
		t.Error("انلاحظ بلا سبب")
	}
	req("127.0.0.1:2", "X-Forwarded-For", "203.0.113.50")
	if !audit.ProxyHeadersIgnored() {
		t.Error("TestFix_C11_C37_UnconfiguredProxyIsNoticed: Caddy بلا TRUSTED_PROXIES ما انلاحظ")
	}
	// بعد الضبط ما ينلاحظ
	trust(t, "127.0.0.1")
	req("127.0.0.1:3", "X-Real-IP", "203.0.113.50")
	if audit.ProxyHeadersIgnored() {
		t.Error("البروكسي مسجّل وبعده ينلاحظ")
	}
}
