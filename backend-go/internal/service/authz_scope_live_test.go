package service

import (
	"os"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"staffmange-api/internal/repository"
)

// TestAuthzScope_Live (المرحلة ١د — 12-10): نطاق الصلاحية على طريقة v2 بوضع الظل.
// عضو الوحدة ينحصر بوحدته، ومدير الإدارة ياخذ الإدارة ووحداتها، والمنحة العامة = الكل،
// والصلاحية القديمة بلا مصدر تبقى بالكل (ما ينقص وصول أحد).
func TestAuthzScope_Live(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود بالبيئة — تخطي اختبار القاعدة الحية")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer db.Close()
	const e1, e2 = "__azs_1", "__azs_2"
	cleanup := func() {
		for _, id := range []string{e1, e2} {
			db.Exec(`DELETE FROM "OrgAssignment" WHERE "employeeId" = $1`, id)
			db.Exec(`DELETE FROM "Employee" WHERE id = $1`, id)
		}
	}
	cleanup()
	defer cleanup()
	for _, id := range []string{e1, e2} {
		db.MustExec(`INSERT INTO "Employee"(id, name, status, role) VALUES ($1, 'تجربة النطاق', 'ACTIVE', 'TECHNICIAN')`, id)
	}
	if err := repository.NewPermissionRepository(db).EnsureSeeded(); err != nil {
		t.Fatal(err)
	}
	org := NewOrgService(db)
	if err := org.Seed(); err != nil {
		t.Fatal(err)
	}
	svc := NewAuthzService(db, org)
	if _, err := org.Assign("", OrgAssignInput{EmployeeID: e1, UnitID: "ops.bookings", Position: "MEMBER"}); err != nil {
		t.Fatal(err)
	}
	sc, err := svc.ScopeFor(e1, "view_bookings")
	if err != nil {
		t.Fatal(err)
	}
	if sc.All || len(sc.Units) != 1 || sc.Units[0] != "ops.bookings" {
		t.Fatalf("عضو وحدة الحجوزات لازم ينحصر بوحدته: %+v", sc)
	}
	// صلاحية ما عنده أصلاً = فاضي
	if sc, _ := svc.ScopeFor(e1, "finance_audit"); sc.All || len(sc.Units) != 0 {
		t.Fatalf("صلاحية ما يملكها لازم نطاقها فاضي: %+v", sc)
	}
	// منحة عامة مباشرة = الكل
	db.MustExec(`INSERT INTO "AuthzGrant"("employeeId", permission, source, reason) VALUES ($1, 'view_bookings', 'MANUAL', 'اختبار النطاق')`, e1)
	if sc, _ := svc.ScopeFor(e1, "view_bookings"); !sc.All {
		t.Fatalf("المنحة العامة لازم تعطي الكل: %+v", sc)
	}
	// مدير الإدارة: الإدارة وكل وحداتها
	if _, err := org.Assign("", OrgAssignInput{EmployeeID: e2, DivisionID: "ops", Position: "DEPUTY"}); err != nil {
		t.Fatal(err)
	}
	sc2, err := svc.ScopeFor(e2, "view_bookings")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"ops": true, "ops.bookings": true, "ops.fleet": true}
	got := map[string]bool{}
	for _, u := range sc2.Units {
		got[u] = true
	}
	for u := range want {
		if !got[u] {
			t.Fatalf("نائب الإدارة لازم يغطي %s: %+v", u, sc2)
		}
	}
	// صلاحية قديمة بلا مصدر بالنموذج الجديد = الكل (مثل اليوم)
	db.MustExec(`UPDATE "AuthzGrant" SET "revokedAt" = now(), "revokeReason" = 'اختبار' WHERE "employeeId" = $1 AND "revokedAt" IS NULL`, e1)
	db.MustExec(`INSERT INTO "EmployeePermission"(id, "employeeId", "permissionId")
		SELECT gen_random_uuid()::text, $1, id FROM "Permission" WHERE name = 'finance_audit' ON CONFLICT DO NOTHING`, e1)
	// المرآة تسوي منحة للصلاحية الجديدة — نسحبها حتى تبقى الصلاحية بلا مصدر (حالة «قديمة»)
	db.MustExec(`UPDATE "AuthzGrant" SET "revokedAt" = now(), "revokeReason" = 'اختبار' WHERE "employeeId" = $1 AND "revokedAt" IS NULL`, e1)
	if sc, _ := svc.ScopeFor(e1, "finance_audit"); !sc.All {
		t.Fatalf("الصلاحية القديمة لازم تبقى بالكل: %+v", sc)
	}
	rep, err := svc.ScopeReport()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range rep.Rows {
		if r.EmployeeID == e1 && r.Permission == "view_bookings" {
			found = len(r.Units) == 1 && r.Source == "position"
		}
		if r.EmployeeID == e1 && r.Permission == "finance_audit" {
			t.Fatal("الصلاحية القديمة ما تنعدّ منحصرة")
		}
	}
	if !found || rep.Narrowed == 0 || rep.Legacy == 0 {
		t.Fatalf("التقرير لازم يبيّن انحصار الحجوزات والصلاحية القديمة: found=%v %+v", found, rep.Narrowed)
	}
}
