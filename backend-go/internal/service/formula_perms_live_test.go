package service

import (
	"os"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
	"staffmange-api/internal/formula"
	"staffmange-api/internal/repository"
)

// دازاي 12-16: «اريد انطي صلاحيه لمدير النظام انو يضيف معادلات يدويا او مع ماتركس او يعتمدهن».
// مفتاحا مالك: «كتابة المعادلات» (مسودة تنتظر) و«اعتماد المعادلات». مدير النظام بلاهن يشوف ويجرّب بس.
func TestFormulaPermissionsLive(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود")
	}
	db := sqlx.MustConnect("postgres", dsn)
	if err := database.Migrate(db, "", ""); err != nil {
		t.Fatal(err)
	}
	cleanup := func() {
		db.Exec(`DELETE FROM "FormulaVersion" WHERE "formulaId" IN (SELECT id FROM "Formula" WHERE name LIKE 'fx8 %')`)
		db.Exec(`DELETE FROM "FormulaDraft" WHERE name LIKE 'fx8 %'`)
		db.Exec(`DELETE FROM "Formula" WHERE name LIKE 'fx8 %'`)
		db.Exec(`DELETE FROM "Notification" WHERE "employeeId" LIKE 'fx8_%'`)
		db.Exec(`DELETE FROM "EmployeePermission" WHERE "employeeId" LIKE 'fx8_%'`)
		db.Exec(`DELETE FROM "OwnerGrant" WHERE "employeeId" LIKE 'fx8_%'`)
		db.Exec(`DELETE FROM "Employee" WHERE id LIKE 'fx8_%'`)
	}
	cleanup()
	t.Cleanup(func() { cleanup(); db.Close() })

	db.MustExec(`INSERT INTO "Employee"(id, name, role) VALUES
		('fx8_owner', 'fx8 المالك', 'OWNER'), ('fx8_admin', 'fx8 مدير بلا صلاحية', 'ADMIN'),
		('fx8_writer', 'fx8 مدير كاتب', 'ADMIN'), ('fx8_approver', 'fx8 معتمد', 'MONITOR'),
		('fx8_both', 'fx8 كاتب ومعتمد', 'ADMIN'), ('fx8_plain', 'fx8 موظف', 'SALES')`)
	grant := func(emp, perm string) {
		db.MustExec(`INSERT INTO "EmployeePermission"(id, "employeeId", "permissionId") SELECT gen_random_uuid()::text, $1, id FROM "Permission" WHERE name = $2`, emp, perm)
	}
	grant("fx8_writer", "formulas_write")
	grant("fx8_approver", "formulas_approve")
	grant("fx8_both", "formulas_write")
	grant("fx8_both", "formulas_approve")

	s := NewFormulaService(db, repository.NewNotificationRepository(db))

	// ١) الصلاحيات من القاعدة: المالك الاثنين، ومدير النظام بلا منح ولا وحدة.
	for _, c := range []struct {
		id         string
		write, app bool
	}{{"fx8_owner", true, true}, {"fx8_admin", false, false}, {"fx8_writer", true, false}, {"fx8_approver", false, true}, {"fx8_both", true, true}, {"fx8_plain", false, false}} {
		if w, a := s.Access(c.id); w != c.write || a != c.app {
			t.Errorf("%s: كتابة=%v اعتماد=%v، المتوقع %v %v", c.id, w, a, c.write, c.app)
		}
	}

	// ٢) أدوات ماتركس: الحفظ (formula_propose) بس لصاحب الكتابة — حتى مدير النظام بلاها ما ياخذها.
	names := func(ts []agentTool) string {
		out := []string{}
		for _, x := range ts {
			out = append(out, x.Name)
		}
		return strings.Join(out, ",")
	}
	if got := names(s.chatTools("fx8_admin", true)); strings.Contains(got, "formula_propose") || !strings.Contains(got, "formula_try") {
		t.Errorf("مدير النظام بلا صلاحية: %s", got)
	}
	if got := s.chatTools("fx8_plain", false); got != nil {
		t.Errorf("موظف بلا صلاحية ما ياخذ أدوات المعادلات: %s", names(got))
	}
	if got := names(s.chatTools("fx8_approver", false)); strings.Contains(got, "formula_propose") || !strings.Contains(got, "formula_fields") {
		t.Errorf("المعتمد بلا كتابة: %s", got)
	}
	if MatrixToolFilter("MONITOR", []string{"agent_matrix", "formulas_approve"})("formula_propose") {
		t.Error("فلتر ماتركس: الحفظ يحتاج «كتابة المعادلات»")
	}
	if !MatrixToolFilter("MONITOR", []string{"agent_matrix", "formulas_write"})("formula_propose") {
		t.Error("فلتر ماتركس: صاحب الكتابة يحفظ")
	}
	var propose agentTool
	for _, x := range s.chatTools("fx8_writer", true) {
		if x.Name == "formula_propose" {
			propose = x
		}
	}
	if propose.Run == nil {
		t.Fatal("صاحب الكتابة ما أخذ formula_propose")
	}
	out, err := propose.Run(map[string]any{"module": "pm_projects", "name": "fx8 من المحادثة", "expression": "قيمة_العقد", "resultType": formula.TMoney}, nil)
	if err != nil || !strings.Contains(out, "/formulas?draft=") {
		t.Fatalf("مسودة المحادثة: %q %v", out, err)
	}
	var by string
	db.Get(&by, `SELECT COALESCE("createdById", '') FROM "FormulaDraft" WHERE name = 'fx8 من المحادثة'`)
	if by != "fx8_writer" {
		t.Errorf("مسودة المحادثة لازم تنسجل باسم كاتبها: %q", by)
	}

	// ٣) الكتابة اليدوية بلا اعتماد = مسودة تنتظر، بنفس فحص الحفظ، وتنبيه للمالك والمعتمد بس.
	if _, err := s.ProposeManual("fx8_writer", "", FormulaInput{Module: "pm_projects", Name: "fx8 غلط", Expression: "خانة_ماكو", ResultType: formula.TNum}); err == nil {
		t.Error("المسودة اليدوية الغلط ما لازم تنحفظ")
	}
	d, err := s.ProposeManual("fx8_writer", "", FormulaInput{Module: "pm_projects", Name: "fx8 يدوي", Expression: "قيمة_العقد * 2", ResultType: formula.TMoney, Note: "للتجربة"})
	if err != nil || d.Status != "proposed" || d.ByName == nil || *d.ByName != "fx8 مدير كاتب" || !strings.HasPrefix(d.Request, manualPrefix) {
		t.Fatalf("المسودة اليدوية: %+v %v", d, err)
	}
	if ls, _ := s.List("pm_projects", false); func() bool {
		for _, f := range ls {
			if f.Name == "fx8 يدوي" {
				return true
			}
		}
		return false
	}() {
		t.Error("المسودة دخلت الشغل قبل الاعتماد")
	}
	notified := map[string]int{}
	rows := []struct {
		Emp string `db:"employeeId"`
	}{}
	db.Select(&rows, `SELECT "employeeId" FROM "Notification" WHERE type = 'FORMULA_DRAFT' AND "employeeId" LIKE 'fx8_%' AND message LIKE '%fx8 يدوي%'`)
	for _, r := range rows {
		notified[r.Emp]++
	}
	if notified["fx8_owner"] != 1 || notified["fx8_approver"] != 1 || notified["fx8_both"] != 1 || notified["fx8_writer"] != 0 || notified["fx8_admin"] != 0 {
		t.Errorf("تنبيه المسودة: %v", notified)
	}

	// ٤) المعتمد يعتمدها: تدخل الشغل يدوية، والنسخة تذكر منو كتبها.
	f, err := s.ApplyDraft("fx8_approver", d.ID, FormulaInput{})
	if err != nil || f.Name != "fx8 يدوي" {
		t.Fatalf("الاعتماد: %+v %v", f, err)
	}
	if vs, _ := s.Versions(f.ID); len(vs) != 1 || vs[0].Source != "manual" || vs[0].Note == nil || !strings.Contains(*vs[0].Note, "كتبها fx8 مدير كاتب: للتجربة") {
		t.Errorf("نسخة المسودة اليدوية: %+v", vs)
	}

	// ٥) تعديل معادلة موجودة بلا اعتماد = مسودة تعديل، والاسم المكرر ينرفض قبل ما ينتظر.
	if _, err := s.ProposeManual("fx8_writer", "", FormulaInput{Module: "pm_projects", Name: "fx8 يدوي", Expression: "1", ResultType: formula.TNum}); err != ErrFormulaDupName {
		t.Errorf("الاسم المكرر: %v", err)
	}
	ed, err := s.ProposeManual("fx8_writer", f.ID, FormulaInput{Name: "fx8 يدوي", Expression: "قيمة_العقد * 3", ResultType: formula.TMoney})
	if err != nil || ed.FormulaID == nil || *ed.FormulaID != f.ID || ed.Module != "pm_projects" {
		t.Fatalf("مسودة التعديل: %+v %v", ed, err)
	}
	if cur, _ := s.Get(f.ID); cur.Expression != "قيمة_العقد * 2" {
		t.Errorf("التعديل دخل قبل الاعتماد: %s", cur.Expression)
	}
	f2, err := s.ApplyDraft("fx8_both", ed.ID, FormulaInput{})
	if err != nil || f2.ID != f.ID || f2.Expression != "قيمة_العقد * 3" || f2.Version != 2 {
		t.Errorf("اعتماد التعديل: %+v %v", f2, err)
	}
}
