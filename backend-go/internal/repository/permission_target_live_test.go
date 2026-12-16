package repository

import (
	"os"
	"sort"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"staffmange-api/internal/model"
)

// TestPermissionTarget_Live (ع 12-16) «اريد احدد الموظفين الي ينطيهم مهام»:
// بلا نطاق = الشركة كلها، والنطاق بالوحدة والإدارة والدور ديناميكي، والاسم بالاسم،
// والقائمة تنحصر بالنطاق + الي وجّهها هو.
func TestPermissionTarget_Live(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL غير موجود بالبيئة — تخطي اختبار القاعدة الحية")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatalf("connect error: %v", err)
	}
	defer db.Close()

	const (
		perm = "extra_tasks_assign"
		div  = "pt_test_div"
		unit = "pt_test_div.unit"
		boss = "pt_boss"
		inU  = "pt_in_unit"
		inD  = "pt_in_div"
		tech = "pt_tech"
		out  = "pt_outside"
		gone = "pt_gone"
	)
	emps := []string{boss, inU, inD, tech, out, gone}
	cleanup := func() {
		db.Exec(`DELETE FROM "ExtraTask" WHERE "assignedToId" = ANY($1) OR "assignedById" = ANY($1)`, pq.Array(emps))
		db.Exec(`DELETE FROM "PermissionAuditLog" WHERE "employeeId" = ANY($1)`, pq.Array(emps))
		db.Exec(`DELETE FROM "PermissionTarget" WHERE "employeeId" = ANY($1)`, pq.Array(emps))
		db.Exec(`DELETE FROM "OrgAssignment" WHERE "employeeId" = ANY($1)`, pq.Array(emps))
		db.Exec(`DELETE FROM "OrgUnit" WHERE id = $1`, unit)
		db.Exec(`DELETE FROM "OrgDivision" WHERE id = $1`, div)
		db.Exec(`DELETE FROM "Employee" WHERE id = ANY($1)`, pq.Array(emps))
	}
	cleanup()
	defer cleanup()

	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("%v\n%s", err, q)
		}
	}
	for _, e := range []struct{ id, role, status string }{
		{boss, "SALES", "ACTIVE"}, {inU, "SALES", "ACTIVE"}, {inD, "FINANCE", "ACTIVE"},
		{tech, "TECHNICIAN", "ACTIVE"}, {out, "SALES", "ACTIVE"}, {gone, "SALES", "ARCHIVED"},
	} {
		mustExec(`INSERT INTO "Employee" (id, name, username, password, role, status) VALUES ($1, $1, $1, 'x', $2::"EmployeeRole", $3::"EmployeeStatus")`, e.id, e.role, e.status)
	}
	mustExec(`INSERT INTO "OrgDivision" (id, name, sort) VALUES ($1, 'إدارة الاختبار', 999)`, div)
	mustExec(`INSERT INTO "OrgUnit" (id, "divisionId", name, sort) VALUES ($1, $2, 'وحدة الاختبار', 1)`, unit, div)
	mustExec(`INSERT INTO "OrgAssignment" ("employeeId", "divisionId", "unitId", position) VALUES ($1, $2, $3, 'MEMBER')`, inU, div, unit)
	mustExec(`INSERT INTO "OrgAssignment" ("employeeId", "divisionId", position) VALUES ($1, $2, 'MEMBER')`, inD, div)

	r := NewPermissionTargetRepository(db)
	allowed := func() []string {
		t.Helper()
		all, ids, err := r.AllowedEmployeeIDs(boss, perm)
		if err != nil {
			t.Fatal(err)
		}
		if all {
			return []string{"ALL"}
		}
		out := []string{}
		for _, id := range ids {
			for _, e := range emps {
				if id == e {
					out = append(out, id)
				}
			}
		}
		sort.Strings(out)
		return out
	}
	eq := func(got []string, want ...string) {
		t.Helper()
		sort.Strings(want)
		if len(got) != len(want) {
			t.Fatalf("got %v want %v", got, want)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("got %v want %v", got, want)
			}
		}
	}

	// ١) بلا نطاق = الشركة كلها (سلوك ما قبل الميزة)
	eq(allowed(), "ALL")
	if ok, _ := r.Allows(boss, perm, out); !ok {
		t.Fatal("بلا نطاق لازم يكدر يوجّه لأي أحد")
	}

	// ٢) الوحدة بس
	if err := r.Replace(boss, perm, []PermissionTarget{{Kind: "UNIT", TargetID: unit}}, "", "اختبار"); err != nil {
		t.Fatal(err)
	}
	eq(allowed(), inU)
	if ok, _ := r.Allows(boss, perm, inD); ok {
		t.Fatal("موظف الإدارة مو بالوحدة — لازم يترفض")
	}

	// ٣) الإدارة (تشمل وحداتها) + دور + اسم — والمؤرشف ما يطلع بالقائمة
	if err := r.Replace(boss, perm, []PermissionTarget{
		{Kind: "division", TargetID: div}, {Kind: "ROLE", TargetID: "TECHNICIAN"},
		{Kind: "EMPLOYEE", TargetID: out}, {Kind: "EMPLOYEE", TargetID: out},
	}, "", ""); err != nil {
		t.Fatal(err)
	}
	eq(allowed(), inU, inD, tech, out)
	list, err := r.List(boss, perm)
	if err != nil || len(list) != 3 {
		t.Fatalf("المكرر لازم ينشال: %v %v", list, err)
	}
	if list[0].Kind != "DIVISION" || list[0].Label != "إدارة الاختبار" {
		t.Fatalf("الترتيب والاسم: %+v", list)
	}

	// ٤) الديناميكية: يطلع من الوحدة = يطلع من النطاق بلا تعديل
	mustExec(`UPDATE "OrgAssignment" SET "endedAt" = now() WHERE "employeeId" = $1`, inD)
	eq(allowed(), inU, tech, out)

	// ٥) بنود غلط ترتفض والنطاق القديم يبقى
	for _, bad := range [][]PermissionTarget{
		{{Kind: "UNIT", TargetID: "no_such_unit"}},
		{{Kind: "ROLE", TargetID: "NOPE"}},
		{{Kind: "EMPLOYEE", TargetID: gone}},
		{{Kind: "TEAM", TargetID: "x"}},
	} {
		if err := r.Replace(boss, perm, bad, "", ""); err == nil {
			t.Fatalf("لازم يترفض: %+v", bad)
		}
	}
	eq(allowed(), inU, tech, out)

	// ٦) حصر قائمة المهام: نطاقه + الي وجّهها هو
	tasks := NewExtraTaskRepository(db)
	due := time.Now().Add(48 * time.Hour).Format(time.RFC3339)
	mk := func(to, by string) {
		t.Helper()
		if _, err := tasks.Create(model.CreateExtraTaskRequest{Title: "pt " + to, AssignedToID: to, DueAt: &due}, by); err != nil {
			t.Fatal(err)
		}
	}
	mk(inU, boss) // بنطاقه
	mk(inD, boss) // وجّهها هو، والموظف طلع من نطاقه بعدين
	mk(tech, out) // بنطاقه، بس غيره وجّهها
	mk(out, inU)  // بنطاقه
	mk(inD, out)  // برّا نطاقه وغيره وجّهها — ما تطلع
	_, ids, _ := r.AllowedEmployeeIDs(boss, perm)
	rows, err := tasks.ListAll("", "", &ExtraTaskLimit{AssigneeIDs: ids, AssignedByID: boss})
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, x := range rows {
		if x.AssignedToID == inD && (x.AssignedByID == nil || *x.AssignedByID != boss) {
			t.Fatal("مهمة برّا النطاق طلعت بالقائمة")
		}
		for _, e := range emps {
			if x.AssignedToID == e {
				seen++
			}
		}
	}
	if seen != 4 {
		t.Fatalf("لازم ٤ مهام، طلع %d", seen)
	}
	if rows, _ := tasks.ListAll("", "", nil); len(rows) < 5 {
		t.Fatal("بلا حصر لازم تطلع كلها")
	}

	// ٧) تفريغ النطاق = يرجع للشركة كلها، وكل تغيير بالسجل
	if err := r.Replace(boss, perm, nil, "", ""); err != nil {
		t.Fatal(err)
	}
	eq(allowed(), "ALL")
	var n int
	_ = db.Get(&n, `SELECT count(*) FROM "PermissionAuditLog" WHERE "employeeId" = $1 AND action = 'SCOPE'`, boss)
	if n != 3 {
		t.Fatalf("لازم ٣ سجلات تغيير نطاق (الناجحة بس)، طلع %d", n)
	}
}
