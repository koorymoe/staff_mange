package service

import (
	"testing"

	"staffmange-api/internal/model"
)

// (ع 12-17) «ميصير انطي صلاحية ماتركس لفني عادي ويجي يساله عن رواتب الموظفين»:
// صلاحية ماتركس تفتح المحادثة بس — الأدوات والبيانات تتبع صلاحيات الموظف نفسه.
func TestMatrixStaffAccessByPermission(t *testing.T) {
	// فني عادي: ماتركس بس، بلا أي صلاحية مجال
	tech := MatrixToolFilter("TECHNICIAN", []string{"agent_matrix"})
	if tech == nil {
		t.Fatal("الفني لازم ينحصر بفلتر")
	}
	for _, tool := range []string{"staff_scores", "employee_profile", "employee_dossier", "money_month", "revenue_by_responsible",
		"team_performance", "attendance_today", "query_data", "describe_data", "quotation_draft", "assign_task"} {
		if tech(tool) {
			t.Errorf("الفني العادي وصل لأداة %s", tool)
		}
	}
	for _, tool := range []string{"my_stats", "my_tasks", "system_guide"} {
		if !tech(tool) {
			t.Errorf("الفني لازم يوصل لأداته الشخصية %s", tool)
		}
	}
	if MatrixDataScope([]string{"agent_matrix"}) != nil {
		t.Fatal("الفني العادي بلا مجال بيانات")
	}

	// المصمم: صلاحيات منصب المصمم الافتراضية + ماتركس
	designer := append([]string{"agent_matrix"}, model.RoleDefaultPermissions["DESIGNER"]...)
	scope := MatrixDataScope(designer)
	if scope == nil {
		t.Fatal("المصمم لازم إله مجال بيانات التصميم")
	}
	for q, ok := range map[string]bool{
		`SELECT status, count(*) FROM "DesignSection" GROUP BY 1`:                                true,
		`SELECT s.title, d.status FROM "DesignSet" s JOIN "DesignSection" d ON d."setId" = s.id`: true,
		`SELECT name, "howTo" FROM "DesignTool" WHERE active`:                                    true,
		`SELECT * FROM "DesignFormSubmission"`:                                                   false, // أجوبة الزبون
		`SELECT * FROM "Booking"`:                                                                false,
		`SELECT * FROM "Quotation"`:                                                              false,
		`SELECT salary FROM "Employee"`:                                                          false,
		`SELECT * FROM "CostEmployee"`:                                                           false,
		// الربط بفاصلة يمسكه الفحص الثاني (خطة Postgres بدور الموظف) — مو هذا الفحص النصي
		`SELECT "totalCommission" FROM "EmployeeCommission"`: false,
	} {
		if err := AllowedQuery(q, scope); (err == nil) != ok {
			t.Errorf("المصمم: %s: err=%v want ok=%v", q, err, ok)
		}
	}
	dt := MatrixToolFilter("DESIGNER", designer)
	for _, tool := range []string{"staff_scores", "money_month", "employee_profile", "quotation_draft"} {
		if dt(tool) {
			t.Errorf("المصمم وصل لأداة %s", tool)
		}
	}

	// ابو عروض الأسعار: أدوات العروض تنفتح، والرواتب والتقييم لا
	qt := MatrixToolFilter("SALES", []string{"agent_matrix", "quotation_create"})
	for tool, ok := range map[string]bool{"quotation_draft": true, "price_lookup": true, "catalog_products": true,
		"staff_scores": false, "money_month": false, "employee_profile": false, "query_data": false} {
		if qt(tool) != ok {
			t.Errorf("عروض الأسعار: %s = %v want %v", tool, qt(tool), ok)
		}
	}

	// المدير ياخذ الكل
	if MatrixToolFilter("ADMIN", nil) != nil {
		t.Fatal("المدير بلا فلتر")
	}
}
