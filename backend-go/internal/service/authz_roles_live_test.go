package service

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/repository"
)

// TestAuthzRolesGrants_Live (المرحلة ١ج — 12-10): الدور على منصب ينطي صلاحياته لأصحاب المنصب
// ويشيلها لما ينشال، والمنحة المباشرة تشتغل فوراً وتنسحب بسبب أو بانتهاء مدتها، وكلشي ما ينحذف.
func TestAuthzRolesGrants_Live(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود بالبيئة — تخطي اختبار القاعدة الحية")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer db.Close()
	const e1, e2 = "__azr_1", "__azr_2"
	cleanup := func() {
		// أدوار تجربة من تشغيل فاشل سابق تبقى مربوطة بالوحدة — نوقفها حتى ما تلوّث البداية
		db.Exec(`UPDATE "AuthzRole" SET "retiredAt" = now() WHERE name LIKE 'دور تجربة %' AND "retiredAt" IS NULL`)
		for _, id := range []string{e1, e2} {
			db.Exec(`DELETE FROM "OrgAssignment" WHERE "employeeId" = $1`, id)
			db.Exec(`DELETE FROM "Employee" WHERE id = $1`, id)
		}
	}
	cleanup()
	defer cleanup()
	for _, id := range []string{e1, e2} {
		db.MustExec(`INSERT INTO "Employee"(id, name, status, role) VALUES ($1, 'تجربة الأدوار', 'ACTIVE', 'TECHNICIAN')`, id)
	}
	// الكتالوج أول — وإلا حزم الوحدات تنزرع ناقصة على قاعدة جديدة (نفس ترتيب main)
	if err := repository.NewPermissionRepository(db).EnsureSeeded(); err != nil {
		t.Fatal(err)
	}
	org := NewOrgService(db)
	if err := org.Seed(); err != nil {
		t.Fatal(err)
	}
	has := func(emp, perm string) bool {
		var n int
		db.Get(&n, `SELECT count(*) FROM "EmployeePermission" ep JOIN "Permission" p ON p.id = ep."permissionId"
			WHERE ep."employeeId" = $1 AND p.name = $2`, emp, perm)
		return n > 0
	}
	svc := NewAuthzService(db, org)
	if _, err := org.Assign("", OrgAssignInput{EmployeeID: e1, UnitID: "ops.staff", Position: "MEMBER"}); err != nil {
		t.Fatal(err)
	}
	if has(e1, "coordinator") || has(e1, "crew_management") {
		t.Fatal("بداية الاختبار: الموظف ما لازم يملك صلاحيات الدور")
	}

	// ١) صلاحية مالك ما تنحط بدور
	name := "دور تجربة " + time.Now().Format("150405.000000")
	if _, err := svc.SaveRole("", "", name, "", []string{"finance_audit"}); !errors.Is(err, ErrAuthzInvalid) {
		t.Fatalf("صلاحية المالك بالدور لازم تنرفض: %v", err)
	}
	role, err := svc.SaveRole("", "", name, "للاختبار", []string{"coordinator", "crew_management"})
	if err != nil {
		t.Fatal(err)
	}

	// ٢) الربط بأعضاء الوحدة ← صلاحيات الدور تنطبق (من المنصب)، والي برّا الوحدة ما ياخذ
	link, err := svc.Attach("", AttachInput{RoleID: role, UnitID: "ops.staff", Position: "MEMBER"})
	if err != nil {
		t.Fatal(err)
	}
	if !has(e1, "coordinator") || !has(e1, "crew_management") || has(e2, "coordinator") {
		t.Fatal("الدور على المنصب لازم ينطي أصحابه بس")
	}
	if _, err := svc.Attach("", AttachInput{RoleID: role, UnitID: "ops.staff", Position: "MEMBER"}); !errors.Is(err, ErrAuthzInvalid) {
		t.Fatal("الربط المكرر لازم ينرفض")
	}
	roles, err := svc.Roles()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range roles {
		if r.ID == role {
			found = len(r.Positions) == 1 && len(r.Permissions) == 2
		}
	}
	if !found {
		t.Fatal("الدور لازم يطلع بالقائمة ويا صلاحيتيه ومنصبه")
	}

	// ٣) شيل صلاحية من الدور ← تنشال من صاحب المنصب، والثانية تبقى
	if _, err := svc.SaveRole("", role, name, "للاختبار", []string{"coordinator"}); err != nil {
		t.Fatal(err)
	}
	if has(e1, "crew_management") || !has(e1, "coordinator") {
		t.Fatal("تعديل الدور لازم ينعكس على صاحب المنصب")
	}

	// ٤) فك الدور عن المنصب ← تنشال
	if err := svc.Detach("", link, "x"); !errors.Is(err, ErrAuthzInvalid) {
		t.Fatal("فك الربط يحتاج سبب")
	}
	if err := svc.Detach("", link, "انتهت الحاجة"); err != nil {
		t.Fatal(err)
	}
	if has(e1, "coordinator") {
		t.Fatal("فك الدور لازم يشيل صلاحيته")
	}
	if _, err := db.Exec(`DELETE FROM "AuthzPositionRole" WHERE id = $1`, link); err == nil {
		t.Fatal("الربط ما ينحذف")
	}

	// ٥) منحة مباشرة: تشتغل فوراً، ما تتكرر، وتنسحب بسبب ← تنشال
	if _, err := svc.Grant("", GrantInput{EmployeeID: e2, Permission: "inventory", Reason: "x"}); !errors.Is(err, ErrAuthzInvalid) {
		t.Fatal("المنحة تحتاج سبب")
	}
	g, err := svc.Grant("", GrantInput{EmployeeID: e2, Permission: "inventory", Reason: "جرد نهاية السنة"})
	if err != nil {
		t.Fatal(err)
	}
	if !has(e2, "inventory") {
		t.Fatal("المنحة لازم تشتغل فوراً")
	}
	if _, err := svc.Grant("", GrantInput{EmployeeID: e2, Permission: "inventory", Reason: "مرة ثانية"}); !errors.Is(err, ErrAuthzInvalid) {
		t.Fatal("منحتين سارية لنفس الصلاحية لازم تنرفض")
	}
	if err := svc.RevokeGrant("", g, "خلص الجرد"); err != nil {
		t.Fatal(err)
	}
	if has(e2, "inventory") {
		t.Fatal("سحب المنحة لازم يشيل الصلاحية")
	}

	// ٦) منحة مؤقتة: لما تخلص مدتها تنسحب لحالها
	until := time.Now().Add(time.Hour)
	g2, err := svc.Grant("", GrantInput{EmployeeID: e2, Permission: "complaints", Reason: "تغطية إجازة", ValidUntil: &until})
	if err != nil {
		t.Fatal(err)
	}
	db.MustExec(`UPDATE "AuthzGrant" SET "validUntil" = now() - interval '1 second' WHERE id = $1`, g2)
	if n, err := svc.ExpireDue(); err != nil || n < 1 {
		t.Fatalf("انتهاء المدة: %d %v", n, err)
	}
	if has(e2, "complaints") {
		t.Fatal("المنحة المنتهية لازم تنشال")
	}

	// ٧) المنحة المسحوبة ما تشيل صلاحية يغطيها المنصب
	if _, err := svc.Attach("", AttachInput{RoleID: role, UnitID: "ops.staff"}); err != nil {
		t.Fatal(err)
	}
	g3, err := svc.Grant("", GrantInput{EmployeeID: e1, Permission: "coordinator", Reason: "مؤقتاً"})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.RevokeGrant("", g3, "ما عادت لازمة"); err != nil {
		t.Fatal(err)
	}
	if !has(e1, "coordinator") {
		t.Fatal("المنصب يغطيها — ما لازم تنشال")
	}
	if rep, err := svc.Report(); err != nil {
		t.Fatal(err)
	} else {
		for _, r := range rep.Employees {
			if (r.ID == e1 || r.ID == e2) && len(r.Missing) > 0 {
				t.Fatalf("ماكو صلاحية لازم تنفقد: %s %+v", r.ID, r.Missing)
			}
		}
	}

	// ٧ب) (١ج+) منحة يغطيها المنصب ← اعتماد المنصب مصدراً: المنحة تنسحب والوصول يبقى
	g4, err := svc.Grant("", GrantInput{EmployeeID: e1, Permission: "coordinator", Reason: "منحة قديمة مكررة"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AdoptCovered("", "x"); !errors.Is(err, ErrAuthzInvalid) {
		t.Fatalf("الاعتماد بلا سبب لازم ينرفض: %v", err)
	}
	if n, err := svc.AdoptCovered("", "تنظيف المنح المكررة"); err != nil || n < 1 {
		t.Fatalf("الاعتماد: %d %v", n, err)
	}
	var revoked bool
	db.Get(&revoked, `SELECT "revokedAt" IS NOT NULL FROM "AuthzGrant" WHERE id = $1`, g4)
	var tagged int
	db.Get(&tagged, `SELECT count(*) FROM "OrgPermissionGrant" WHERE "employeeId" = $1 AND permission = 'coordinator'`, e1)
	if !revoked || tagged != 1 || !has(e1, "coordinator") {
		t.Fatalf("بعد الاعتماد: مسحوبة=%v علامة المنصب=%d عنده=%v", revoked, tagged, has(e1, "coordinator"))
	}

	// ٨) إيقاف الدور ← صلاحياته تنشال، والدور ما ينحذف
	if err := svc.RetireRole("", role); err != nil {
		t.Fatal(err)
	}
	if has(e1, "coordinator") {
		t.Fatal("إيقاف الدور لازم يشيل صلاحياته (حتى الي اعتُمد المنصب مصدرها)")
	}
	if _, err := db.Exec(`DELETE FROM "AuthzRole" WHERE id = $1`, role); err == nil {
		t.Fatal("الدور ما ينحذف")
	}
}
