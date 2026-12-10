package legacy

import (
	"fmt"
	"strings"
)

// fileSpec ملف من ملفات العقد (القسم ٦ و٨). Live = nil ← للحين أرشيف بس (legacy_records) ويا تنبيه W_ARCHIVE_ONLY.
type fileSpec struct {
	Num       int
	Entity    string
	TitleAr   string
	Mode      string // M · U · I · B · A
	Salary    bool   // 🔒 للمالك بس (٠.٣)
	Scope     bool   // بيه عمود scope (live/history)
	AlwaysRun bool   // U: يمشي المعالج حتى لو البصمة نفسها (المطابقة تتغير بالجديد)
	Required  []string
	Known     []string // الأعمدة المعروفة (nil = ما ننبّه على الزايد)
	Live      func(r *run, c *x) (outcome, error)
	Title     func(c *x) string
	Before    func(r *run, t *table) error
	After     func(r *run) error

	warnedNotLive bool
}

func (s *fileSpec) File() string { return fmt.Sprintf("%02d_%s.csv", s.Num, s.Entity) }

func cols(s string) []string { return strings.Fields(s) }

// allSpecs نسخة جديدة لكل تشغيل (بيها حالة التنبيه).
func allSpecs() []*fileSpec {
	return []*fileSpec{
		{Num: 0, Entity: "files", TitleAr: "🗂️ فهرس الملفات", Mode: "U",
			Required: cols("owner_table owner_old_id folder zip_path original_name content_type size_bytes sha256 source missing"),
			Known:    cols("taken_at by_old_id"), Before: filesIndex, Live: fileRow},
		{Num: 1, Entity: "org_divisions", TitleAr: "🏛️ الإدارات", Mode: "M", AlwaysRun: true,
			Required: cols("name"), Known: cols("parent_old_id sort summary v2_unit_code"), Before: needOrg, Live: orgDivision},
		{Num: 2, Entity: "org_units", TitleAr: "🧩 الوحدات", Mode: "M", AlwaysRun: true,
			Required: cols("division_old_id name"), Known: cols("sort v2_unit_code"), Before: needOrg, Live: orgUnit},
		{Num: 3, Entity: "employees", TitleAr: "👷 الموظفين", Mode: "U",
			Required: cols("name username status"),
			Known:    cols("phone email suspended_reason suspended_at photo_file_old_id hire_date contract_end_date is_trainee training_from training_to shift shift_start shift_end flexible_hours monthly_leaves old_role old_secondary_roles old_job_title old_department old_division is_leader has_driving_license"),
			Live:     employee, After: employeesAfter},
		{Num: 4, Entity: "org_assignments", TitleAr: "🪪 مناصب الموظفين", Mode: "I", Scope: true,
			Required: cols("employee_old_id division_old_id position acting started_at"),
			Known:    cols("unit_old_id acting_until ended_at end_reason note created_by_old_id"), Before: needOrg, Live: assignment, After: noPositionAfter},
		{Num: 5, Entity: "employee_salaries", TitleAr: "💵 الرواتب", Mode: "I", Salary: true,
			Required: cols("employee_old_id"),
			Known:    cols("salary cost_salary base_salary cost_kind cost_shift hours_per_day days_per_month daily_target leave_days position_allowance"), Live: salary},
		{Num: 6, Entity: "payroll_config", TitleAr: "⚙️ إعدادات الرواتب", Mode: "U", Salary: true, Required: cols("margin_pct leader_pct tech_pct noleader_pct"),
			Known: cols("revenue_leader_pct revenue_tech_pct revenue_tech_each shift_targets"), Live: payrollConfig},
		{Num: 7, Entity: "payroll_fixed_costs", TitleAr: "🧾 التكاليف الثابتة", Mode: "I", Salary: true, Scope: true, Required: cols("month kind amount"), Known: cols("note"), Live: fixedCost},
		{Num: 8, Entity: "payroll_downtime", TitleAr: "⏸️ فترات التوقف", Mode: "I", Salary: true, Required: cols("start_date end_date reason"), Known: cols("created_by_old_id"), Live: downtime},
		{Num: 9, Entity: "skills", TitleAr: "🛠️ المهارات", Mode: "U", Required: cols("name"), Known: cols("service_old_id category description"), Live: skill},
		{Num: 10, Entity: "employee_skills", TitleAr: "🧑‍🔧 مهارات الموظفين", Mode: "U", Required: cols("employee_old_id skill_old_id can_perform"), Known: cols(""), Live: employeeSkill},
		{Num: 11, Entity: "remote_plans", TitleAr: "🏠 خطط العمل عن بعد", Mode: "I", Salary: true, Required: cols("employee_old_id target_hours hourly_rate"), Known: cols("set_at"), Live: remotePlan},
		{Num: 12, Entity: "services", TitleAr: "🧰 الخدمات", Mode: "M", AlwaysRun: true, Required: cols("name"),
			Known: cols("category division service_kind sla_hours min_photos requires_device_info v2_service_code"), Live: service},
		{Num: 13, Entity: "service_prices_old", TitleAr: "🏷️ أسعار القديم ← بنود الخدمات", Mode: "U", Required: cols("table label"),
			Known: cols("service_old_id unit mode price included_qty extra_per_unit details active"), Live: servicePriceOld},
		{Num: 14, Entity: "service_standard_times", TitleAr: "⏱️ الأوقات القياسية", Mode: "I", Required: cols("service_old_id minutes"), Known: cols("set_by_old_id set_at"), Live: standardTime},
		{Num: 15, Entity: "customers", TitleAr: "🧑‍💼 الزبائن", Mode: "U", Required: cols("customer_code name phone vip"),
			Known: cols("kind contact_name phone2 location location_url lat lng position vip_title vip_note false_claim_count"), Live: customer, Title: func(c *x) string { return "زبون " + c.v("name") }},
		{Num: 16, Entity: "gps_customers", TitleAr: "📡 زبائن الـGPS", Mode: "U", Required: cols("phone"),
			Known: cols("full_name father_name grandfather_name kind contact_name address governorate id_card_front_file_old_id id_card_back_file_old_id residence_front_file_old_id residence_back_file_old_id"), Live: gpsCustomer},
		{Num: 17, Entity: "suppliers", TitleAr: "🏭 الموردين", Mode: "U", Required: cols("kind name"),
			Known: cols("owner_name phone address location_url specialty trader_types is_material_supplier is_contractor is_competitor notes"), Live: supplier},
		{Num: 18, Entity: "supplier_contacts", TitleAr: "☎️ اتصالات الموردين", Mode: "I", Scope: true},
		{Num: 19, Entity: "stock_products", TitleAr: "📦 المواد", Mode: "U", Required: cols("name"),
			Known: cols("code model unit specs sell_price wholesale_price profit_per_unit image_file_old_id service_text source availability"), Live: stockProduct},
		{Num: 20, Entity: "stock_balances", TitleAr: "📊 رصيد المخزن", Mode: "B", Required: cols("product_old_id qty"), Known: cols("counted_at counted_by_old_id unit_cost"), Live: stockBalance},
		{Num: 21, Entity: "tool_items", TitleAr: "🔧 أنواع العُدد", Mode: "U", Required: cols("name"), Known: cols("also_old_ids in_template store_total store_available barcode"), Live: toolItem},
		{Num: 22, Entity: "tool_personal", TitleAr: "🪛 العدة الشخصية", Mode: "U", Required: cols("employee_old_id tool_old_id qty"), Known: cols("statuses barcodes"), Live: toolPersonal},
		{Num: 23, Entity: "tool_custody", TitleAr: "🤝 عهدة العُدد", Mode: "I", Scope: true, Required: cols("employee_old_id tool_old_id taken_at status_old"),
			Known: cols("return_requested_at return_photo_file_old_id reason description"), Live: toolCustody},
		{Num: 24, Entity: "vehicles", TitleAr: "🚗 السيارات", Mode: "U", Required: cols("name plate odometer active"),
			Known: cols("model year fuel color type chassis_number engine_number condition"), Live: vehicle},
		{Num: 25, Entity: "vehicle_documents", TitleAr: "📑 ورق السيارات", Mode: "U"},
		{Num: 26, Entity: "vehicle_logs", TitleAr: "⛽ الوقود والصيانة", Mode: "I", Scope: true},
		{Num: 27, Entity: "vehicle_parts", TitleAr: "⚙️ قطع السيارات", Mode: "I", Scope: true},
		{Num: 28, Entity: "vehicle_missions", TitleAr: "🛣️ المشاوير", Mode: "I", Scope: true},
		{Num: 29, Entity: "vehicle_incidents", TitleAr: "💥 الحوادث والأعطال", Mode: "I", Scope: true},
		{Num: 30, Entity: "vehicle_reservations", TitleAr: "🗓️ حجز السيارات", Mode: "I", Scope: true},
		{Num: 31, Entity: "vehicle_daily", TitleAr: "🧽 تقييم السيارة والغسل", Mode: "I", Scope: true},
		{Num: 32, Entity: "gps_sims", TitleAr: "📶 الشرائح", Mode: "I", Required: cols("sim_number operator status"),
			Known: cols("iccid customer_old_id assigned_at released_at burned_at notes"), Live: gpsSim},
		{Num: 33, Entity: "gps_devices", TitleAr: "🛰️ أجهزة الـGPS", Mode: "I", Scope: true,
			Required: cols("customer_old_id sold_by_old_id purchase_type subscription_type status subscription_status"),
			Known:    cols("handled_by_old_id gps_number sim_old_id subscription_start subscription_end notes invoice_file_old_id residence_card_number credentials_message delivered_at activation_date"), Live: gpsDevice},
		{Num: 34, Entity: "gps_prices", TitleAr: "💲 أسعار الاشتراك", Mode: "I", Scope: true, Required: cols("subscription_type price"), Known: cols(""), Live: gpsPrice},
		{Num: 35, Entity: "gps_renewals", TitleAr: "🔄 التجديدات", Mode: "I", Scope: true, Required: cols("device_old_id subscription_type status created_at"),
			Known: cols("requested_by_old_id price new_end_date"), Live: gpsRenewal},
		{Num: 36, Entity: "gps_followups", TitleAr: "📞 متابعة المنتهي", Mode: "I"},
		{Num: 37, Entity: "gps_maintenance", TitleAr: "🛠️ صيانة الـGPS", Mode: "I", Scope: true},
		{Num: 38, Entity: "quotations", TitleAr: "📝 عروض الأسعار", Mode: "I", Scope: true, Required: cols("quotation_number status grand_total net_total created_at"),
			Known: cols("customer_old_id customer_name customer_phone customer_address project_name discount_percent discount_value tax_percent tax_value terms notes duration valid_until created_by_old_id project_old_id layout cover annex profile"),
			Before: func(r *run, t *table) error {
				indexKids(r, "39_quotation_items.csv", "quotation_items", "quotation_old_id")
				return nil
			}, Live: quotation},
		{Num: 39, Entity: "quotation_items", TitleAr: "📋 بنود العروض", Mode: "I", Live: childArchive("quotations", "quotation_old_id")},
		{Num: 40, Entity: "bookings", TitleAr: "📅 الحجوزات", Mode: "I", Scope: true,
			Required: cols("code customer_old_id booking_type urgent status_old holder_hint service_old_ids created_at"),
			Known:    cols("maintenance_type work_type project_speed waiting_since waiting_kind waiting_note scheduled_at scheduled_end_at shift address address_description location_url map_location lat lng notes admin_notes crew_notes project_notes device_count vehicle_type quoted_price amount_collected advance_paid invoice_net_total invoice_status external_invoice_no accepted_at materials_ready_at departed_at arrived_at started_at completed_at work_stopped_at work_stop_reason cancelled_at cancel_reason archived_at archive_reason parent_booking_old_id partial_job_booking_old_id source_old partner_old_id customer_account_old_id internal_employee_name internal_department created_by_old_id updated_at"),
			Before:   bookingsIndex, Live: booking, After: bookingsAfter, Title: bookingTitle},
		{Num: 41, Entity: "booking_crew", TitleAr: "👷 كادر الحجوزات", Mode: "I", Required: cols("booking_old_id employee_old_id role created_at"),
			Known: cols("is_leader_flag assigned_by_old_id"), Live: bookingChild},
		{Num: 42, Entity: "booking_stages", TitleAr: "📍 مراحل الحجوزات", Mode: "I", Required: cols("booking_old_id stage pressed_at received_at"),
			Known: cols("employee_old_id offline lat lng accuracy_m distance_m verdict"), Live: bookingChild},
		{Num: 43, Entity: "booking_reports", TitleAr: "🧾 تقارير العمل", Mode: "I", Required: cols("booking_old_id employee_old_id work_status cleaned_site gave_info created_at"),
			Known: cols("events extra_requests stop_reason notes sheet"), Live: bookingChild},
		{Num: 44, Entity: "booking_photos", TitleAr: "📷 صور الحجوزات", Mode: "I", Required: cols("booking_old_id phase file_old_id created_at"),
			Known: cols("employee_old_id"), Live: bookingChild},
		{Num: 45, Entity: "booking_audits", TitleAr: "🧮 فواتير الليدر والتدقيق", Mode: "I", Live: bookingChild},
		{Num: 46, Entity: "credits", TitleAr: "💳 الآجل", Mode: "I", Scope: true, Required: cols("kind amount paid_total"),
			Known: cols("booking_old_id project_old_id customer_name phone title due_date note created_by_old_id"), Live: credit, Title: creditTitle},
		{Num: 47, Entity: "credit_payments", TitleAr: "💵 دفعات الآجل", Mode: "I", Required: cols("credit_old_id amount paid_at"),
			Known: cols("note by_old_id"), Live: creditPayment, After: creditPaymentsAfter},
		{Num: 48, Entity: "projects", TitleAr: "🏗️ المشاريع", Mode: "I", Scope: true, Required: cols("code name stage created_at"),
			Known: cols("customer_old_id booking_old_id responsible_old_id surveyor_old_id contract_value contract_set_at signed_contract_file_old_id draft_contract_file_old_id rep phone location location_url work_type ref_person staff time task priority delivery_date survey created_by_old_id updated_at"),
			Before: func(r *run, t *table) error {
				indexKids(r, "38_quotations.csv", "quotations_by_project", "project_old_id")
				return nil
			}, Live: project},
		{Num: 49, Entity: "project_payments", TitleAr: "💰 دفعات المشاريع", Mode: "I", Required: cols("project_old_id amount paid_at"),
			Known: cols("method receipt_no note created_by_old_id verified_by_old_id verified_at cancelled_at cancel_reason"), Live: projectPayment},
		{Num: 50, Entity: "project_events", TitleAr: "🕓 أحداث المشاريع", Mode: "I"},
		{Num: 51, Entity: "expenses", TitleAr: "🧾 المصاريف (أرشيف)", Mode: "A", After: pendingExpenses},
		{Num: 52, Entity: "petty_boxes", TitleAr: "👛 الصندوق الدوّار", Mode: "I", Required: cols("name balance active"), Known: cols("holder_old_id ceiling outstanding_with_employees"), Live: pettyBox},
		{Num: 53, Entity: "petty_moves", TitleAr: "↔️ حركات الدوّار (أرشيف)", Mode: "A"},
		{Num: 54, Entity: "vouchers", TitleAr: "🧾 سندات الصرف (أرشيف)", Mode: "A"},
		{Num: 55, Entity: "leave_balances", TitleAr: "🏖️ أرصدة الإجازات", Mode: "B", Required: cols("employee_old_id year monthly_leaves approved_days"), Known: cols("pending_days"), Live: leaveBalance},
		{Num: 56, Entity: "leave_requests", TitleAr: "📆 طلبات الإجازة", Mode: "I", Scope: true, Required: cols("employee_old_id kind start_date end_date status created_at"),
			Known: cols("reason route decided_by_old_id decided_at decision_note preliminary_by_old_id preliminary_at"), Live: leaveRequest},
		{Num: 57, Entity: "late_excuses", TitleAr: "⏰ تبرير التأخير", Mode: "I", Scope: true},
		{Num: 58, Entity: "attendance", TitleAr: "🕘 الحضور (آخر 3 أشهر)", Mode: "I"},
		{Num: 59, Entity: "remote_sessions", TitleAr: "🏠 ساعات العمل عن بعد", Mode: "I", Scope: true},
		{Num: 60, Entity: "complaints", TitleAr: "📣 الشكاوى", Mode: "I", Scope: true, Required: cols("customer_old_id type description status created_at"),
			Known: cols("booking_old_id assigned_to_old_id related_employee_old_id related_employee_name resolution notes contacted_at contacted_by_old_id customer_rating no_answer_count next_call_at created_by_old_id resolved_at"), Live: complaint},
		{Num: 61, Entity: "complaint_events", TitleAr: "🗒️ سجل الشكاوى", Mode: "I", Required: cols("complaint_old_id kind created_at"), Known: cols("detail by_old_id by_name"), Live: complaintEvent},
		{Num: 62, Entity: "quality_followups", TitleAr: "☎️ متابعات الجودة", Mode: "I", Scope: true},
		{Num: 63, Entity: "maintenance_contracts", TitleAr: "🔁 عقود الصيانة", Mode: "I", Scope: true},
		{Num: 64, Entity: "eval_ratings", TitleAr: "⭐ تقييمات الشهر", Mode: "I", Scope: true},
		{Num: 65, Entity: "eval_tasks", TitleAr: "✅ المهام الإضافية", Mode: "I", Scope: true},
		{Num: 66, Entity: "eval_reports", TitleAr: "📝 التقارير اليومية", Mode: "I", Scope: true},
		{Num: 67, Entity: "it_assets", TitleAr: "💻 أجهزة تقنية المعلومات", Mode: "U"},
		{Num: 68, Entity: "repair_tickets", TitleAr: "🔩 صيانة أجهزة الزبائن", Mode: "I", Scope: true},
	}
}

// SpecList للواجهة: الملفات بأسمائها العربية وهل نقلها للحي جاهز.
type SpecInfo struct {
	File    string `json:"file"`
	TitleAr string `json:"titleAr"`
	Mode    string `json:"mode"`
	Salary  bool   `json:"salary"`
	Live    bool   `json:"live"`
}

func SpecList() []SpecInfo {
	var out []SpecInfo
	for _, s := range allSpecs() {
		out = append(out, SpecInfo{File: s.File(), TitleAr: s.TitleAr, Mode: s.Mode, Salary: s.Salary, Live: s.Live != nil || s.Mode == "A"})
	}
	return out
}
