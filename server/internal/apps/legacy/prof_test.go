package legacy_test

import (
	"strings"
	"testing"

	"alamani/internal/apps/files"
	"alamani/internal/apps/legacy"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// TestFix_Prof_ImporterRowErrors (قبول professional): الصف اللي بيه أكثر من غلط يطلع كل أغلاطه مرة وحدة
// (الهاتف + الاسم المو رباعي) — مو الأول بس فالمالك يصلّح ويرفع ويلگى الثاني؛ والتقرير يعدّ المرفوض اللي انحفظ بالأرشيف
// (چان «0 أرشيف» والرسالة تگول «انحفظ بالأرشيف»).
func TestFix_Prof_ImporterRowErrors(t *testing.T) {
	dir := t.TempDir()
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		legacy.Mount(rt, legacy.New(e.DB, files.New(e.DB, dir)))
	})
	O := e.Owner
	head := []string{"old_id", "customer_code", "kind", "name", "contact_name", "phone", "phone2", "location", "location_url", "lat", "lng", "position", "vip", "vip_title", "vip_note", "false_claim_count", "created_at"}
	rows := [][]string{head,
		{"pf1", "9101", "person", "زيد كاظم", "", "078012", "", "النجف", "", "", "", "", "false", "", "", "0", "2026-11-03T10:00:00+03:00"},
		{"pf2", "9102", "", "ضرغام علي حسين جبار", "", "07701234529", "", "بغداد", "", "", "", "", "false", "", "", "0", "2026-11-01T10:00:00+03:00"},
	}
	rep := upload(t, e, O, 201, map[string][]byte{"15_customers.csv": csvBytes(rows)})
	var msg string
	if err := e.DB.QueryRow(`SELECT COALESCE(string_agg(message_ar, ' | '), '') FROM legacy_issues WHERE batch_id = $1 AND old_id = 'pf1' AND level = 'error'`, rep["id"]).Scan(&msg); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "مو عراقي") || !strings.Contains(msg, "رباعي") {
		t.Errorf("كل أغلاط الصف مرة وحدة (الهاتف والاسم): %q", msg)
	}
	f := fileRow(rep, "15_customers.csv")
	if f == nil || f["rejected"] != 1.0 || f["rejectedArchived"] != 1.0 {
		t.Errorf("المرفوض اللي انحفظ بالأرشيف ينعد: %v", f)
	}
}
