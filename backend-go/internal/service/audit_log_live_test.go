package service

import (
	"os"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
)

// TestAuditLog_Live (المرحلة ٢ — 12-10): السطر ينكتب بالخلفية، والفلاتر تشتغل، وأفعال
// المالك ودخوله الخفي ما تطلع لغيره، والسجل ما يتعدّل ولا ينحذف.
func TestAuditLog_Live(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود بالبيئة — تخطي اختبار القاعدة الحية")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer db.Close()
	const emp = "__al_emp"
	db.Exec(`DELETE FROM "Employee" WHERE id = $1`, emp)
	db.MustExec(`INSERT INTO "Employee"(id, name, status, role) VALUES ($1, 'تجربة السجل', 'ACTIVE', 'TECHNICIAN')`, emp)
	defer db.Exec(`DELETE FROM "Employee" WHERE id = $1`, emp)

	svc := NewAuditLogService(db)
	tag := "t" + time.Now().Format("150405.000000")
	svc.Record(AuditEntry{ActorID: emp, Action: "aud_" + tag + ".edit", Method: "PUT", Pattern: "PUT /x/{id}", TargetID: "r1", Outcome: "ok", Status: 200, IP: "10.0.0.1"})
	svc.Record(AuditEntry{ActorID: emp, Action: "aud_" + tag + ".edit", Method: "PUT", Pattern: "PUT /x/{id}", TargetID: "r2", Outcome: "denied", Status: 404})
	svc.Record(AuditEntry{ActorID: emp, Action: "aud_" + tag + ".secret", Method: "POST", Pattern: "POST /s", Outcome: "ok", Status: 200})
	svc.Record(AuditEntry{ActorID: emp, Stealth: true, Action: "aud_" + tag + ".edit", Method: "PUT", Pattern: "PUT /x/{id}", TargetID: "r3", Outcome: "ok", Status: 200})
	svc.Flush(3 * time.Second)

	label := func(a string) string { return "وصف " + a }
	list := func(f AuditFilter, hidden ...string) []AuditLogRow {
		f.Action = "aud_" + tag
		rows, err := svc.List(f, hidden, label)
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	all := list(AuditFilter{})
	if len(all) != 4 {
		t.Fatalf("المالك يشوف ٤، طلع %d", len(all))
	}
	if all[0].Actor == nil || *all[0].Actor != "تجربة السجل" || all[0].ActionAr == "" {
		t.Fatalf("الاسم أو الوصف ناقص: %+v", all[0])
	}
	if n := len(list(AuditFilter{HideStealth: true}, "aud_"+tag+".secret")); n != 2 {
		t.Fatalf("غير المالك يشوف ٢ (بلا فعل المالك وبلا الدخول الخفي)، طلع %d", n)
	}
	if n := len(list(AuditFilter{Outcome: "denied"})); n != 1 {
		t.Fatalf("فلتر المرفوض: %d", n)
	}
	if n := len(list(AuditFilter{Who: "تجربة"})); n != 4 {
		t.Fatalf("فلتر الاسم: %d", n)
	}
	if n := len(list(AuditFilter{Target: "r2"})); n != 1 {
		t.Fatalf("فلتر السجل: %d", n)
	}
	today := time.Now().In(time.FixedZone("Baghdad", 3*3600)).Format("2006-01-02")
	if n := len(list(AuditFilter{From: today, To: today})); n != 4 {
		t.Fatalf("فلتر اليوم: %d", n)
	}
	if n := len(list(AuditFilter{Limit: 2})); n != 2 {
		t.Fatalf("الحد: %d", n)
	}
	if n := len(list(AuditFilter{Before: all[1].At.Format(time.RFC3339Nano)})); n < 1 || n > 2 {
		t.Fatalf("الصفحة الجاية: %d", n)
	}
	// السجل ما يتعدّل ولا ينحذف
	if _, err := db.Exec(`UPDATE "AuditLog" SET outcome = 'ok' WHERE id = $1`, all[0].ID); err == nil {
		t.Fatal("التعديل لازم ينرفض")
	}
	if _, err := db.Exec(`DELETE FROM "AuditLog" WHERE id = $1`, all[0].ID); err == nil {
		t.Fatal("الحذف لازم ينرفض")
	}
}
