package service

import (
	"os"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/repository"
)

// TestAuthzShadow_Live (المرحلة ١أ — 12-10): النموذج الجديد (المنصب + المنحة المباشرة) يغطي
// كل صلاحية حالية، والمرآة تتبع شاشة الصلاحيات القديمة بلا حركات وهمية، والمنحة ما تنحذف.
func TestAuthzShadow_Live(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود بالبيئة — تخطي اختبار القاعدة الحية")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer db.Close()
	const a, b = "__az_a", "__az_b"
	cleanup := func() {
		for _, id := range []string{a, b} {
			db.Exec(`DELETE FROM "OrgAssignment" WHERE "employeeId" = $1`, id)
			db.Exec(`DELETE FROM "Employee" WHERE id = $1`, id)
		}
	}
	cleanup()
	defer cleanup()
	for _, id := range []string{a, b} {
		db.MustExec(`INSERT INTO "Employee"(id, name, status, role) VALUES ($1, 'تجربة الظل', 'ACTIVE', 'TECHNICIAN')`, id)
	}
	// الكتالوج أول — وإلا حزم الوحدات تنزرع ناقصة على قاعدة جديدة (نفس ترتيب main)
	perms := repository.NewPermissionRepository(db)
	if err := perms.EnsureSeeded(); err != nil {
		t.Fatal(err)
	}
	org := NewOrgService(db)
	if err := org.Seed(); err != nil {
		t.Fatal(err)
	}
	pid := func(name string) string {
		var id string
		if err := db.Get(&id, `SELECT id FROM "Permission" WHERE name = $1`, name); err != nil {
			t.Fatalf("permission %s: %v", name, err)
		}
		return id
	}
	live := func(emp, perm string) []string {
		ids := []string{}
		db.Select(&ids, `SELECT id FROM "AuthzGrant" WHERE "employeeId" = $1 AND permission = $2 AND "revokedAt" IS NULL`, emp, perm)
		return ids
	}
	svc := NewAuthzService(db, org)
	row := func(emp string) ShadowEmployee {
		rep, err := svc.Report()
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range rep.Employees {
			if e.ID == emp {
				return e
			}
		}
		t.Fatalf("الموظف %s مو بالتقرير", emp)
		return ShadowEmployee{}
	}

	// ١) الشاشة القديمة تنطي صلاحيتين ← مرآة لكل وحدة
	if err := perms.ReplaceForEmployee(a, []string{pid("complaints"), pid("inventory")}); err != nil {
		t.Fatal(err)
	}
	first := live(a, "complaints")
	if len(first) != 1 || len(live(a, "inventory")) != 1 {
		t.Fatalf("المرآة لازم تنطي منحة وحدة لكل صلاحية: %v", first)
	}

	// ٢) المنصب ينطي صلاحياته بلا منحة مباشرة (مصدرها المنصب)
	if _, err := org.Assign("", OrgAssignInput{EmployeeID: a, UnitID: "ops.staff", Position: "MEMBER"}); err != nil {
		t.Fatal(err)
	}
	if len(live(a, "staff_requests")) != 0 {
		t.Fatal("صلاحية المنصب ما لازم تصير منحة مباشرة")
	}
	r := row(a)
	if len(r.Missing) != 0 {
		t.Fatalf("ماكو صلاحية لازم تنفقد: %+v", r.Missing)
	}
	inList := func(xs []ShadowPerm, n string) bool {
		for _, x := range xs {
			if x.Name == n {
				return true
			}
		}
		return false
	}
	if !inList(r.FromPosition, "staff_requests") || !inList(r.FromGrant, "complaints") {
		t.Fatalf("المصادر غلط: منصب=%v منحة=%v", r.FromPosition, r.FromGrant)
	}

	// ٣) حفظ ثاني يشيل وحدة: الباقية نفس المنحة (بلا سحب وإرجاع)، والمشالة تنسحب
	keep := []string{pid("complaints")}
	for _, p := range r.FromPosition {
		keep = append(keep, pid(p.Name))
	}
	if err := perms.ReplaceForEmployee(a, keep); err != nil {
		t.Fatal(err)
	}
	if got := live(a, "complaints"); len(got) != 1 || got[0] != first[0] {
		t.Fatalf("الحفظ ما لازم يبدّل المنحة الباقية: %v ← %v", first, got)
	}
	if len(live(a, "inventory")) != 0 {
		t.Fatal("الصلاحية المشالة لازم تنسحب منحتها")
	}

	// ٤) المنحة ما تنحذف وما تتعدّل
	if _, err := db.Exec(`DELETE FROM "AuthzGrant" WHERE id = $1`, first[0]); err == nil {
		t.Fatal("حذف المنحة لازم ينرفض")
	}
	if _, err := db.Exec(`UPDATE "AuthzGrant" SET reason = 'x' WHERE id = $1`, first[0]); err == nil {
		t.Fatal("تعديل سبب المنحة لازم ينرفض")
	}

	// ٥) فجوة (مثلاً المرآة ما اشتغلت): التقرير يكشفها، وسدّ الفجوات يرجّعها
	db.MustExec(`UPDATE "AuthzGrant" SET "revokedAt" = now(), "revokeReason" = 'اختبار' WHERE id = $1`, first[0])
	if r := row(a); !inList(r.Missing, "complaints") {
		t.Fatalf("التقرير لازم يكشف الفجوة: %+v", r.Missing)
	}
	res, err := svc.Reconcile("")
	if err != nil {
		t.Fatal(err)
	}
	if res.Added < 1 || len(row(a).Missing) != 0 {
		t.Fatalf("سدّ الفجوات ما اشتغل: %+v", res)
	}
	if _, err := db.Exec(`UPDATE "AuthzGrant" SET "revokeReason" = 'y' WHERE id = $1`, first[0]); err == nil {
		t.Fatal("منحة مسحوبة ما تتعدّل")
	}

	// ٦) موظف بلا صلاحيات ولا منصب: صفر بكلشي
	if r := row(b); r.Current != 0 || len(r.Missing)+len(r.Extra)+len(r.FromGrant) != 0 {
		t.Fatalf("الموظف الفاضي: %+v", r)
	}

	// ٧) حذف الموظف نفسه يعبر (CASCADE) — ماكو حذف ثاني
	if _, err := db.Exec(`DELETE FROM "OrgAssignment" WHERE "employeeId" = $1`, b); err != nil {
		t.Fatal(err)
	}
	if err := perms.ReplaceForEmployee(b, []string{pid("complaints")}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM "Employee" WHERE id = $1`, b); err != nil {
		t.Fatalf("حذف الموظف (CASCADE) لازم يعبر: %v", err)
	}
}
