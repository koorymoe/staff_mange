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

	// الرفض ينسجل بلا معاملة، ويا الـIP من Caddy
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
	if got := audit.ClientIP(spoof); got != "198.51.100.9:5000" {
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
