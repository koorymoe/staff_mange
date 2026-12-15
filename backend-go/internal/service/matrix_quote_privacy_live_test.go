package service

import (
	"context"
	"os"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/database"
)

// (ع/ل 12-15) «ميصير يجيبله معلومات الموظفين او رواتبهم»: الموظف الي يحاچي ماتركس بحدود
// مجاله ما يوصل لأي راتب ولا عمولة — لا بالكلمة الحساسة، ولا بـSELECT *، ولا بالربط بفاصلة.
// الضمان بالقاعدة نفسها (دور ai_matrix_staff) فوك الفحص النصّي.
func TestMatrixStaffPrivacy_Live(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer db.Close()
	database.EnsureAIReaders(db)
	if !database.AIReadersReady {
		t.Skip("مستخدم القاعدة ما يكدر ينشئ أدوار")
	}
	cleanup := func() { db.Exec(`DELETE FROM "Employee" WHERE id = 'qp-e'`) }
	cleanup()
	defer cleanup()
	db.MustExec(`INSERT INTO "Employee"(id, name, status, salary) VALUES ('qp-e', 'موظف راتب', 'ACTIVE', 750000)`)

	ctx := context.Background()
	a := NewMatrixAgent(db, nil, "")
	a.registerDataTools()

	// ── الطبقة الأولى: الدور بالقاعدة ──
	// الراتب: ماتركس (المالك/المدير) يقراه، ودور الموظف لا.
	if _, err := a.execReadQuery(ctx, database.AIRoleMatrix, `SELECT salary FROM "Employee" WHERE id = 'qp-e'`); err != nil {
		t.Fatalf("ai_matrix لازم يقرا الراتب (المالك): %v", err)
	}
	if _, err := a.execReadQuery(ctx, database.AIRoleMatrixStaff, `SELECT salary FROM "Employee" WHERE id = 'qp-e'`); err == nil {
		t.Fatal("🔴 دور الموظف قرا الراتب — الثغرة مفتوحة")
	}
	// SELECT * على الموظفين: دور الموظف يرفضه (عمود ممنوع)، ما يسرّب الراتب.
	if _, err := a.execReadQuery(ctx, database.AIRoleMatrixStaff, `SELECT * FROM "Employee" WHERE id = 'qp-e'`); err == nil {
		t.Fatal("🔴 دور الموظف قرا * من الموظفين (يشمل الراتب)")
	}
	// جدول العمولات: ماتركس يقراه، دور الموظف لا (الجدول ممنوع كلياً).
	if _, err := a.execReadQuery(ctx, database.AIRoleMatrix, `SELECT "totalCommission" FROM "EmployeeCommission" LIMIT 1`); err != nil {
		t.Fatalf("ai_matrix لازم يوصل جدول العمولات: %v", err)
	}
	if _, err := a.execReadQuery(ctx, database.AIRoleMatrixStaff, `SELECT "totalCommission" FROM "EmployeeCommission" LIMIT 1`); err == nil {
		t.Fatal("🔴 دور الموظف قرا جدول العمولات")
	}

	// ── الطبقة الثانية: أدوات الموظف المحصورة (موظف جودة) ──
	scope := MatrixDataScope([]string{"agent_matrix", "quality_control", "complaints"})
	if scope == nil {
		t.Fatal("موظف الجودة لازم إله مجال")
	}
	scoped := a.ScopedDataTools(scope)
	var qtool agentTool
	for _, tl := range scoped {
		if tl.Name == "query_data" {
			qtool = tl
		}
	}
	if qtool.Run == nil {
		t.Fatal("ماكو query_data محصور")
	}
	run := func(sql string) error {
		_, err := qtool.Run(map[string]any{"sql": sql}, nil)
		return err
	}

	// الراتب والعمولة — مرفوضة بكل حيلة.
	for _, sql := range []string{
		`SELECT salary FROM "Employee"`,                                    // كلمة حساسة
		`SELECT * FROM "Employee"`,                                         // * يسرّب الراتب → الدور يرفض
		`SELECT "totalCommission" FROM "EmployeeCommission"`,               // كلمة + جدول ممنوع
		`SELECT e.id FROM "Complaint" c, "EmployeeCommission" e`,           // ربط بفاصلة — الكلمة بالاسم
		`SELECT c.id, li."netTotal" FROM "Complaint" c, "LeaderInvoice" li`, // ربط بفاصلة لجدول خارج المجال — تلقطه خطة Postgres
	} {
		if err := run(sql); err == nil {
			t.Errorf("🔴 موظف الجودة وصل لممنوع عبر: %s", sql)
		}
	}
	// بس شغله يشتغل: الشكاوى ضمن مجاله.
	if err := run(`SELECT c.id FROM "Complaint" c LIMIT 1`); err != nil {
		t.Errorf("موظف الجودة لازم يقرا الشكاوى: %v", err)
	}
}
