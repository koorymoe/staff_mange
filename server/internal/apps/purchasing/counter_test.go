package purchasing_test

import (
	"strings"
	"testing"

	"alamani/internal/apps/notifications"
	"alamani/internal/apps/purchasing"
	"alamani/internal/apps/workflow"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// قبول النظام (assets): العدّاد إذا تأخر عن الأرقام الموجودة (استيراد، ترميم) كل طلب جديد چان يطلع 500
// (رقم مكرر) وما يتصلّح. هسه الرقم الجاي = بعد أكبر رقم موجود بنفس السنة، والعدّاد يلحگه.
func TestFix_Accept_CounterBehindCodes(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		wf := workflow.New(e.DB)
		workflow.Mount(rt, wf)
		notifications.Mount(rt, notifications.NewService(e.DB))
		purchasing.Mount(rt, purchasing.New(e.DB, wf))
	})
	_, tok := e.Staff("req", "طالب مواد")
	ask := func() string {
		t.Helper()
		id := e.Must(tok, 201, "POST", "/api/v1/me/purchasing", map[string]any{"kind": "internal", "note": "احتياج", "lines": []any{map[string]any{"description": "كيبل شبكة", "qty": 2}}})["id"].(string)
		var code string
		e.DB.QueryRow(`SELECT code FROM material_requests WHERE id = $1`, id).Scan(&code)
		return code
	}
	first := ask()
	if !strings.HasSuffix(first, "-0001") {
		t.Fatalf("أول رقم: %s", first)
	}
	// العدّاد يرجع لورا (مثل بعد استيراد)
	if _, err := e.DB.Exec(`UPDATE material_counters SET last = 0`); err != nil {
		t.Fatal(err)
	}
	if c := ask(); !strings.HasSuffix(c, "-0002") {
		t.Errorf("TestFix_Accept_CounterBehindCodes: الرقم بعد ما تأخر العدّاد %s (المتوقع -0002)", c)
	}
	if c := ask(); !strings.HasSuffix(c, "-0003") {
		t.Errorf("TestFix_Accept_CounterBehindCodes: العدّاد لحگ؟ %s", c)
	}
}
