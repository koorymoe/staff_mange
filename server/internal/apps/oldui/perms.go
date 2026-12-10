package oldui

// oldPerms ترجمة صلاحيات النظام القديم (أسماء model.DefaultPermissions) لأفعال v2:
// الصلاحية القديمة تنعطى للواجهة إذا عنده **أي** فعل من أفعالها بـv2 (بأي نطاق).
// الواجهة القديمة تخفي الشاشة اللي ما إلها صلاحية (navTree.isNavVisible)، والسيرفر هو الحَكَم بكل الأحوال:
// صلاحية مترجمة غلط تبين شاشة طلباتها 404 — ما تفتح شي.
// ⚠️ الصلاحية اللي فاضية هنا ما تنعطى إلا للمالك (شاشات بلا مقابل بـv2 لحد هسه).
var oldPerms = map[string][]string{
	"staff_management":        {"accounts.list", "employment.manage"},
	"edit_employee_profile":   {"employment.manage"},
	"edit_employee_identity":  {"accounts.edit_contact"},
	"employee_edit_all":       {"employment.manage"},
	"employee_suspend":        {"accounts.set_active"},
	"employee_create":         {"accounts.create_staff"},
	"work_schedule_manage":    {"attendance.manage_schedules"},
	"remote_hours_manage":     {"remotehours.manage"},
	"remote_hours_self":       {"remotehours.track"},
	"booking_reopen":          {"bookings.reopen"},
	"duplicate_review":        {"customers.manage"},
	"kpi_management":          {"evaluation.team", "evaluation.view"},
	"kpi_criteria_management": {"evaluation.weights", "evaluation.standard_times"},
	"inventory":               {"tools.store"},
	"inventory_follow":        {"tools.store", "stock.view"},
	"tool_requests_approve":   {"tools.store"},
	"tool_requests":           {"tools.store"},
	"booking_internal":        {"bookings.manage"},
	"invoice_gps":             {"gps.manage"},
	"invoice_dashcam":         {"bookings.manage"},
	"invoice_manual":          {"costcalc.use"},
	"invoice_internal":        {"costcalc.use"},
	"execution_cost":          {"costcalc.use"},
	"owner:secretary":         {"agents.kamal_chat"}, // «ايريس» (كمال) للمالك والمدير — قرار دازاي 12-10
	"departments_manage":      {"org.manage_structure"},
	"leave_approve_morning":   {"leaves.manage"},
	"leave_approve_evening":   {"leaves.manage"},
	"complaints":              {"quality.handle"},
	"sales_booking":           {"bookings.manage"},
	"manage_customers":        {"customers.manage"},
	"view_bookings":           {"bookings.view"},
	"coordinator":             {"bookings.coordinate"},
	"crew_management":         {"bookings.coordinate", "projects.crew"},
	"mission_tracking":        {"bookings.technicians"},
	"manage_services":         {"services.manage"},
	"service_prices":          {"services.manage_prices"},
	"content_technician":      {"training.manage", "services.manage"},
	"gps_system":              {"gps.manage", "gps.followup"},
	"gps_install_costs":       {"gps.install_costs"},
	"project_management":      {"projects.all"},
	"project_create_only":     {"projects.own"},
	"quotation_create":        {"quotations.create"},
	"quotation_edit_own":      {"quotations.own"},
	"quotation_manage_all":    {"quotations.all"},
	"finance":                 {"finance.vouchers", "finance.revenue"},
	"finance_audit":           {"finance.audit"},
	"booking_partial_link":    {"finance.audit"},
	"audit_issues":            {"finance.audit"},
	"leader_invoices_view":    {"finance.audit"},
	"expenses_manage":         {"finance.approve"},
	"revolving_fund":          {"finance.petty"},
	"company_costs":           {"payroll.totals"},
	"whatsapp_chats":          {"whatsapp.chats"},
	"procurement":             {"purchasing.handle"},
	"suppliers_management":    {"purchasing.suppliers_company"},
	"tech_suppliers":          {"purchasing.suppliers_tech"},
	"vehicle_management":      {"fleet.manage", "fleet.monitor"},
	"vehicle_admin":           {"fleet.manage"},
	"solar_system":            {"solar.settings", "solar.verify"},
	"solar_prices":            {"solar.settings"},
	"solar_inquiry":           {"solar.inquiry"},
	"solar_inquiry_tech":      {"solar.tech"},
	"quality_control":         {"quality.handle", "quality.view"},
	"privacy_policy_manage":   {"regulations.manage"},
	"plan_sheet_fields":       {"design.manage"},
	"design_forms":            {"design.work"},
	"design_gallery":          {"design.review", "design.work"},
	"directors_ranking":       {"evaluation.view"},
	"oversight_view":          {"audit.view"},
	"media":                   {"media.manage"},
	"it_assets":               {"itassets.manage"},
	"it_stats":                {"itassets.manage"},
	"action_plan":             {"devplans.review"},
	"monitoring":              {"evaluation.monitor", "finance.monitor", "fleet.monitor", "purchasing.monitor", "projects.monitor", "workflow.monitor"},
	"auditing":                {"finance.audit", "quality.view"},
	"mon_inbox":               {"workflow.monitor"},
	"mon_reports":             {"projects.monitor", "quality.view"},
	"mon_justifications":      {"evaluation.monitor"},
	"mon_attendance":          {"attendance.view"},
	"mon_staff":               {"evaluation.monitor"},
	"mon_field":               {"fleet.monitor", "projects.monitor", "purchasing.monitor"},
	"agent_matrix":            {"agents.view"},
	"agent_quality":           {"agents.view"},
	"agent_booking":           {"agents.view"},
	// بلا مقابل بـv2 هسه (للمالك بس): وحدات القديم كاملة، وبوت التلغرام، وماتركس، وورق الحجوزات القديمة
	"unit_technicians": nil, "unit_service": nil, "unit_design": nil, "unit_pr": nil, "unit_quality": nil,
	"unit_monitoring": nil, "unit_procurement": nil, "unit_finance": nil, "unit_hr": nil, "unit_projects": nil, "unit_it": nil,
	"bot_reports": nil, "mon_matrix": nil, "paperwork_carryover": nil, "leader_basket": nil,
	// «سجلاته هو» بـv2 كل موظف يگدر — بالقديم چانت بالدور، فتبقى بالدور (selfByRole)
	"expenses": nil, "procurement_personal": nil, "procurement_customer": nil,
}

// selfByRole صلاحيات القديم اللي هي «سجلاته هو» بـv2 (كل موظف يگدر عليها بالسيرفر)، بس القائمة القديمة
// چانت تطلعها حسب الدور — حتى ما تطلع للموظف شاشة ما چان يشوفها (طلب دازاي 12-10: «محد يحس بالتغيير»).
var selfByRole = map[string][]string{
	"TECHNICIAN":      {"expenses", "procurement_customer"},
	"TECHNICAL":       {"expenses", "procurement_customer"},
	"PROJECT_MANAGER": {"expenses", "procurement_customer", "procurement_personal"},
	"ENGINEER":        {"expenses", "procurement_customer", "procurement_personal"},
}

// translate يرجّع أسماء صلاحيات القديم من أفعال v2 الحية.
func translate(have map[string]bool, role string, owner bool) []string {
	out := []string{}
	for name, acts := range oldPerms {
		ok := owner
		for _, a := range acts {
			if have[a] {
				ok = true
				break
			}
		}
		if ok {
			out = append(out, name)
		}
	}
	if !owner {
		out = append(out, selfByRole[role]...)
	}
	return out
}

// PermActions نسخة من ترجمة الصلاحيات (لاختبار القواعد من cmd/api اللي يشوف كل الأفعال).
func PermActions() map[string][]string {
	out := map[string][]string{}
	for k, v := range oldPerms {
		out[k] = append([]string(nil), v...)
	}
	return out
}

// unitMenus باب قائمة الوحدة بالقديم (model/org.go): عضو الوحدة يشوف قائمة وحدته. بـv2 = منصب ساري بالوحدة نفسها
// (رموز وحدات v2 نفس معرّفات القديم بـ«_» بدل «.»). الباب يفتح القائمة بس — كل شاشة بيها تبقى بصلاحيتها.
var unitMenus = map[string][]string{
	"admin_monitoring": {"unit_monitoring"}, "admin_accounts": {"unit_finance", "unit_accounts"}, "admin_oversight": {"unit_monitoring"},
	"ops_fleet": {"unit_fleet"}, "ops_staff": {"unit_hr"}, "bizdev_tech": {"unit_technicians", "unit_service"}, "bizdev_training": {"unit_training"},
	"eng_projects": {"unit_projects"}, "eng_design": {"unit_design"}, "quality_followup": {"unit_quality"},
	"supply_procurement": {"unit_procurement"}, "contracts_media": {"unit_pr"}, "it_main": {"unit_it"},
}

func unitDoors(units []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, u := range units {
		for _, p := range unitMenus[u] {
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	return out
}
