package service

import (
	"testing"

	"staffmange-api/internal/repository"
)

// (دازاي 10-29) الموظف ياخذ أدوات ماتركس بحدود صلاحياته بس.
func TestMatrixToolFilter(t *testing.T) {
	if MatrixToolFilter("OWNER", nil) != nil || MatrixToolFilter("ADMIN", nil) != nil {
		t.Fatal("المالك والمدير ياخذون كل الأدوات")
	}
	fin := MatrixToolFilter("ACCOUNTANT", []string{"agent_matrix", "finance"})
	for name, want := range map[string]bool{
		"money_month": true, "revenue_by_responsible": true, "system_guide": true, "my_stats": true,
		"staff_scores": false, "employee_signals": false, "query_data": false, "describe_data": false, "unknown_tool": false,
	} {
		if got := fin(name); got != want {
			t.Errorf("%s: got %v want %v", name, got, want)
		}
	}
	plain := MatrixToolFilter("TECHNICIAN", []string{"agent_matrix"})
	if plain("money_month") || plain("late_bookings") || !plain("booking_check") {
		t.Error("الموظف بلا صلاحيات مجال ياخذ العامة بس")
	}

	// (ع/ل 12-15) عروض الأسعار: «عمل عرض بس» يسوي مسودة ويدوّر سعر، بس ما يشوف/يعدّل عروض سابقة.
	creator := MatrixToolFilter("SALES", []string{"agent_matrix", "quotation_create"})
	for name, want := range map[string]bool{
		"price_lookup": true, "catalog_products": true, "quotation_draft": true,
		"quotation_profile": false, "quotation_edit": false, "my_quotations": false,
	} {
		if got := creator(name); got != want {
			t.Errorf("create-only %s: got %v want %v", name, got, want)
		}
	}
	// «كل العروض» ياخذ التعديل والبروفايل وعروضي هم.
	mgr := MatrixToolFilter("ENGINEER", []string{"agent_matrix", "quotation_manage_all"})
	for _, name := range []string{"price_lookup", "catalog_products", "quotation_draft", "quotation_profile", "quotation_edit", "my_quotations"} {
		if !mgr(name) {
			t.Errorf("manage-all لازم ياخذ %s", name)
		}
	}
	// بلا صلاحية عروض = ولا أداة عروض.
	none := MatrixToolFilter("TECHNICIAN", []string{"agent_matrix"})
	for _, name := range []string{"price_lookup", "quotation_draft", "quotation_edit", "my_quotations"} {
		if none(name) {
			t.Errorf("بلا صلاحية عروض ما ياخذ %s", name)
		}
	}

	// (ع 12-17) إجراءات ماتركس: المنسّق ياخذ أدوات الحجوزات مو توجيه المهام.
	coord := MatrixToolFilter("COORDINATOR", []string{"agent_matrix", "coordinator"})
	for name, want := range map[string]bool{
		"booking_schedule": true, "booking_assign_crew": true, "booking_coordinate": true,
		"assign_task": false, "send_directive": false, "assignable_people": false,
	} {
		if got := coord(name); got != want {
			t.Errorf("coordinator %s: got %v want %v", name, got, want)
		}
	}
	// موجّه المهام ياخذ أدوات التوجيه مو الحجوزات.
	assigner := MatrixToolFilter("HR_COORDINATOR", []string{"agent_matrix", "extra_tasks_assign"})
	for name, want := range map[string]bool{
		"assign_task": true, "send_directive": true, "assignable_people": true,
		"booking_schedule": false, "booking_assign_crew": false, "booking_coordinate": false,
	} {
		if got := assigner(name); got != want {
			t.Errorf("assigner %s: got %v want %v", name, got, want)
		}
	}
	// بلا صلاحية = ولا أداة إجراء.
	for _, name := range []string{"booking_schedule", "booking_assign_crew", "booking_coordinate", "assign_task", "send_directive", "assignable_people"} {
		if none(name) {
			t.Errorf("بلا صلاحية ما ياخذ إجراء %s", name)
		}
	}
}

// (ع 12-17) actionTools تبني الأدوات حسب صلاحية الموظف هالرسالة — نفس فلتر الظهور، دفاع بطبقتين.
func TestActionToolsGating(t *testing.T) {
	a := &MatrixAgent{actions: ActionDeps{Orders: &MatrixOrderService{}, Tasks: &repository.ExtraTaskRepository{}}}
	names := func(top bool, perms []string) map[string]bool {
		set := map[string]bool{}
		for _, tool := range a.actionTools("emp1", top, perms) {
			set[tool.Name] = true
		}
		return set
	}
	booking := []string{"booking_schedule", "booking_assign_crew", "booking_coordinate"}
	people := []string{"assignable_people", "assign_task", "send_directive"}
	has := func(set map[string]bool, keys []string) bool {
		for _, k := range keys {
			if !set[k] {
				return false
			}
		}
		return true
	}
	any := func(set map[string]bool, keys []string) bool {
		for _, k := range keys {
			if set[k] {
				return true
			}
		}
		return false
	}

	// منسّق: الحجوزات بس.
	if c := names(false, []string{"coordinator"}); !has(c, booking) || any(c, people) {
		t.Errorf("coordinator: لازم الحجوزات بس، حصل %v", c)
	}
	// crew_management هم يفتح الحجوزات.
	if c := names(false, []string{"crew_management"}); !has(c, booking) {
		t.Errorf("crew_management: لازم يفتح الحجوزات، حصل %v", c)
	}
	// موجّه مهام: التوجيه بس.
	if p := names(false, []string{"extra_tasks_assign"}); !has(p, people) || any(p, booking) {
		t.Errorf("assigner: لازم التوجيه بس، حصل %v", p)
	}
	// الاثنين سوه.
	if b := names(false, []string{"coordinator", "extra_tasks_assign"}); !has(b, booking) || !has(b, people) {
		t.Errorf("كلاهما: لازم الكل، حصل %v", b)
	}
	// بلا صلاحية: ولا أداة.
	if n := names(false, []string{"agent_matrix"}); any(n, booking) || any(n, people) {
		t.Errorf("بلا صلاحية: ولا أداة إجراء، حصل %v", n)
	}
	// المالك/المدير (top): الكل.
	if top := names(true, nil); !has(top, booking) || !has(top, people) {
		t.Errorf("top: لازم الكل، حصل %v", top)
	}
}
