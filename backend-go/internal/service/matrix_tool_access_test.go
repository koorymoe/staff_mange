package service

import "testing"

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
}
