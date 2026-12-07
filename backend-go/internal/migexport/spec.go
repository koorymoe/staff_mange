package migexport

import (
	"fmt"
	"strings"
)

// ═══ الملفات واحد واحد — عقد v2:docs/MIGRATION-CSV.md القسم ٦ ═══
//
// كل ملف = أعمدة (مفتاح إنگليزي ثابت + نوع) + استعلام يرجّع نفس الأعمدة
// بنفس الترتيب. النوع يحدد شلون تنكتب القيمة (القسم ١): الأوقات بتوقيت
// بغداد +03:00، الفلوس دينار صحيح، التاريخ YYYY-MM-DD، المنطقي true/false.
// ⚠️ لا تغيّر مفتاح عمود: المستورد بالجديد يقرا بالاسم.

type kind int

const (
	kText kind = iota
	kInt
	kNum
	kMoney
	kBool
	kDate
	kTS
	kJSON
)

type column struct {
	Key  string
	Kind kind
}

type fileSpec struct {
	Num    int
	Entity string
	Title  string // اسم عربي للواجهة
	Salary bool   // 🔒 للمالك بس (٠.٣)
	Cols   []column
	SQL    string
}

func (f fileSpec) Name() string { return fmt.Sprintf("%02d_%s.csv", f.Num, f.Entity) }

func (f fileSpec) hasScope() bool {
	for _, c := range f.Cols {
		if c.Key == "scope" {
			return true
		}
	}
	return false
}

// cols يقرا «old_id name created_at:ts …».
func cols(s string) []column {
	var out []column
	for _, f := range strings.Fields(s) {
		key, k, _ := strings.Cut(f, ":")
		c := column{Key: key}
		switch k {
		case "", "text":
			c.Kind = kText
		case "int":
			c.Kind = kInt
		case "num":
			c.Kind = kNum
		case "money":
			c.Kind = kMoney
		case "bool":
			c.Kind = kBool
		case "date":
			c.Kind = kDate
		case "ts":
			c.Kind = kTS
		case "json":
			c.Kind = kJSON
		default:
			panic("migexport: نوع عمود مو معروف " + f)
		}
		out = append(out, c)
	}
	return out
}

// filesIndexCols ملف 00 (يبنيه المصدّر من الملفات نفسها، مو من استعلام وحده).
var filesIndexCols = cols(`old_id owner_table owner_old_id folder zip_path original_name content_type size_bytes:int sha256 taken_at:ts by_old_id source missing:bool`)

// fileRefsSQL كل الملفات اللي تأشر عليها صفوف الملفات 01–68 (القسم ٤).
// الأعمدة: old_id, owner_table, owner_old_id, folder, value, content_type, original_name, taken_at, by_old_id
// value = مفتاح بالتخزين، أو رابط /api/files/…، أو data URL/‏base64.
var fileRefsSQL = `
	SELECT 'Employee:' || id || ':photo', 'Employee', id, 'employees', "photoUrl", NULL, NULL, NULL::timestamptz, NULL
		FROM "Employee" WHERE NULLIF(btrim("photoUrl"), '') IS NOT NULL
	UNION ALL SELECT 'WorkPhoto:' || id, 'WorkPhoto', id, 'bookings', "fileKey", "contentType", NULL, "createdAt", "employeeId"
		FROM "WorkPhoto" WHERE NULLIF(btrim("fileKey"), '') IS NOT NULL
	UNION ALL SELECT 'SurveyPhoto:' || id, 'SurveyPhoto', id, 'surveys', "fileKey", "contentType", NULLIF("fileName", ''), "createdAt", "uploadedById"
		FROM "SurveyPhoto" WHERE NULLIF(btrim("fileKey"), '') IS NOT NULL AND "bookingId" IS NOT NULL
	UNION ALL SELECT 'CustomerBookingPhoto:' || id, 'CustomerBookingPhoto', id, 'customer_photos', key, NULL, NULL, "createdAt", NULL
		FROM "CustomerBookingPhoto" WHERE NULLIF(btrim(key), '') IS NOT NULL
	UNION ALL SELECT 'Project:' || id || ':signed', 'Project', id, 'projects', "signedContractPdfBase64", NULL, NULL, "updatedAt", NULL
		FROM "Project" WHERE NULLIF(btrim("signedContractPdfBase64"), '') IS NOT NULL
	UNION ALL SELECT 'Project:' || id || ':draft', 'Project', id, 'projects', "contractPdfBase64", NULL, NULL, "updatedAt", NULL
		FROM "Project" WHERE NULLIF(btrim("contractPdfBase64"), '') IS NOT NULL
	UNION ALL SELECT 'QuotationItem:' || i.id, 'QuotationItem', i.id, 'quotations', i."imageBase64", NULL, NULL, q."createdAt", NULL
		FROM "QuotationItem" i LEFT JOIN "Quotation" q ON q.id = i."quotationId" WHERE NULLIF(btrim(i."imageBase64"), '') IS NOT NULL
	UNION ALL SELECT 'Product:' || id, 'Product', id, 'products', "imageBase64", NULL, NULL, "createdAt", "createdById"
		FROM "Product" WHERE NULLIF(btrim("imageBase64"), '') IS NOT NULL
	UNION ALL SELECT 'RevolvingFundTxn:' || id, 'RevolvingFundTxn', id, 'petty', "receiptImage", NULL, NULL, "createdAt", "employeeId"
		FROM "RevolvingFundTxn" WHERE NULLIF(btrim("receiptImage"), '') IS NOT NULL
	UNION ALL SELECT 'VehicleLog:' || id, 'VehicleLog', id, 'fleet', "receiptPhotoBase64", NULL, NULL, "createdAt", COALESCE("filledByEmployeeId", "recordedById")
		FROM "VehicleLog" WHERE NULLIF(btrim("receiptPhotoBase64"), '') IS NOT NULL
	UNION ALL SELECT 'VehicleDocument:' || id, 'VehicleDocument', id, 'fleet', "fileUrl", NULL, NULL, "createdAt", NULL
		FROM "VehicleDocument" WHERE NULLIF(btrim("fileUrl"), '') IS NOT NULL
	UNION ALL SELECT 'VehicleIncidentAttachment:' || id, 'VehicleIncidentAttachment', id, 'fleet', url, NULL, NULL, "createdAt", NULL
		FROM "VehicleIncidentAttachment" WHERE NULLIF(btrim(url), '') IS NOT NULL
	UNION ALL SELECT 'GpsCustomer:' || id || ':id_front', 'GpsCustomer', id, 'gps', "idCardFrontUrl", NULL, NULL, "createdAt", NULL
		FROM "GpsCustomer" WHERE NULLIF(btrim("idCardFrontUrl"), '') IS NOT NULL
	UNION ALL SELECT 'GpsCustomer:' || id || ':id_back', 'GpsCustomer', id, 'gps', "idCardBackUrl", NULL, NULL, "createdAt", NULL
		FROM "GpsCustomer" WHERE NULLIF(btrim("idCardBackUrl"), '') IS NOT NULL
	UNION ALL SELECT 'GpsCustomer:' || id || ':res_front', 'GpsCustomer', id, 'gps', "residenceCardFrontUrl", NULL, NULL, "createdAt", NULL
		FROM "GpsCustomer" WHERE NULLIF(btrim("residenceCardFrontUrl"), '') IS NOT NULL
	UNION ALL SELECT 'GpsCustomer:' || id || ':res_back', 'GpsCustomer', id, 'gps', "residenceCardBackUrl", NULL, NULL, "createdAt", NULL
		FROM "GpsCustomer" WHERE NULLIF(btrim("residenceCardBackUrl"), '') IS NOT NULL
	UNION ALL SELECT 'GpsDeviceRequest:' || id || ':invoice', 'GpsDeviceRequest', id, 'gps', "invoicePhotoUrl", NULL, NULL, "createdAt", "employeeId"
		FROM "GpsDeviceRequest" WHERE NULLIF(btrim("invoicePhotoUrl"), '') IS NOT NULL
	UNION ALL SELECT 'ToolRequest:' || r.id || ':return', 'ToolRequest', r.id, 'tools', r."returnPhoto", NULL, NULL, r."returnRequestedAt", r."employeeId"
		FROM "ToolRequest" r WHERE NULLIF(btrim(r."returnPhoto"), '') IS NOT NULL AND EXISTS (SELECT 1 FROM "OnDemandTool" o WHERE o.id = r."toolId")`

var specs = []fileSpec{
	{Num: 1, Entity: "org_divisions", Title: "🏢 الإدارات", Cols: cols(`old_id name parent_old_id sort:int summary v2_unit_code`),
		SQL: `SELECT id, name, "parentId", sort, ` + nz(`summary`) + `,
			CASE WHEN id IN ('admin', 'ops', 'bizdev', 'eng', 'quality', 'supply', 'contracts', 'it') THEN id END
			FROM "OrgDivision" ORDER BY sort, id`},

	{Num: 2, Entity: "org_units", Title: "🧩 الوحدات", Cols: cols(`old_id division_old_id name sort:int v2_unit_code`),
		SQL: `SELECT id, "divisionId", name, sort,
			CASE WHEN replace(id, '.', '_') IN ('admin_monitoring', 'admin_accounts', 'admin_oversight', 'ops_audit', 'ops_fleet', 'ops_staff',
				'ops_bookings', 'bizdev_tech', 'bizdev_training', 'eng_projects', 'eng_design', 'quality_followup', 'supply_procurement',
				'contracts_media', 'it_main') THEN replace(id, '.', '_') END
			FROM "OrgUnit" ORDER BY "divisionId", sort, id`},

	{Num: 3, Entity: "employees", Title: "👷 الموظفين",
		Cols: cols(`old_id name username phone email status suspended_reason suspended_at:ts photo_file_old_id hire_date:date contract_end_date:date
			is_trainee:bool training_from training_to shift shift_start shift_end flexible_hours:bool monthly_leaves:int created_at:ts
			old_role old_secondary_roles old_job_title old_department old_division is_leader:bool has_driving_license:bool`),
		// ⚠️ ماكو password ولا commandPassword (٠.٢). ARCHIVED بالقديم = INACTIVE بالعقد.
		SQL: `SELECT e.id, e.name, e.username, ` + nz(`e.phone`) + `, ` + nz(`e.email`) + `,
			CASE WHEN e.status::text = 'ACTIVE' THEN 'ACTIVE' ELSE 'INACTIVE' END,
			` + nz(`e."suspendedReason"`) + `, e."suspendedAt", ` + fileRef(`e."photoUrl"`, `'Employee:' || e.id || ':photo'`) + `,
			e."hireDate", e."contractEndDate", e."isTrainee", ` + nz(`e."trainingFrom"`) + `, ` + nz(`e."trainingTo"`) + `,
			e.shift::text, ` + nz(`e."shiftStart"`) + `, ` + nz(`e."shiftEnd"`) + `, e."flexibleHours", e."monthlyLeaves", e."createdAt",
			e.role::text, NULLIF(array_to_string(e."secondaryRoles", ' | '), ''), ` + nz(`e."jobTitle"`) + `, ` + nz(`e.department`) + `, ` + nz(`e.division`) + `,
			e."isLeader", e."hasDrivingLicense"
			FROM "Employee" e ORDER BY e."createdAt", e.id`},

	{Num: 4, Entity: "org_assignments", Title: "🪑 مناصب الموظفين",
		Cols: cols(`old_id scope employee_old_id division_old_id unit_old_id position acting:bool acting_until:ts started_at:ts ended_at:ts end_reason note created_by_old_id`),
		SQL: `SELECT a.id, ` + scope(`(a."endedAt" IS NULL OR a."endedAt" > {AS_OF})`) + `, a."employeeId", a."divisionId", a."unitId", a.position,
			a.acting, a."actingUntil", a."startedAt", a."endedAt", ` + nz(`a."endReason"`) + `, ` + nz(`a.note`) + `, a."createdById"
			FROM "OrgAssignment" a ORDER BY a."startedAt", a.id`},

	{Num: 5, Entity: "employee_salaries", Title: "💰 الرواتب", Salary: true,
		Cols: cols(`old_id employee_old_id salary:money cost_salary:money base_salary:money cost_kind cost_shift hours_per_day:num days_per_month:num daily_target:money leave_days:num position_allowance:money`),
		SQL: `SELECT e.id, e.id, e.salary, ce.salary, ce."baseSalary", ce.kind, ce.shift, ce."hoursPerDay", ce."daysPerMonth", ce."dailyTarget", ce."leaveDays",
			(SELECT sum(a."allowanceIQD") FROM "OrgAssignment" a WHERE a."employeeId" = e.id AND (a."endedAt" IS NULL OR a."endedAt" > {AS_OF}))
			FROM "Employee" e LEFT JOIN "CostEmployee" ce ON ce."employeeId" = e.id ORDER BY e."createdAt", e.id`},

	{Num: 6, Entity: "payroll_config", Title: "⚙️ إعدادات الرواتب", Salary: true,
		Cols: cols(`old_id margin_pct:num leader_pct:num tech_pct:num noleader_pct:num revenue_leader_pct:num revenue_tech_pct:num revenue_tech_each:bool shift_targets:json`),
		SQL: `SELECT 'config', cc."marginPct", ms."statsLeaderPct", ms."statsTechPct", ms."statsNoLeaderTechPct",
			ms."revenueLeaderPct", ms."revenueTechPct", ms."revenueTechEach", cc."shiftTargets"
			FROM (SELECT 1) one LEFT JOIN "CostConfig" cc ON cc.id = 1 LEFT JOIN "MoneySplitConfig" ms ON ms.id = 1
			WHERE cc.id IS NOT NULL OR ms.id IS NOT NULL`}, // (ل) 12-07: ماكو إعدادات = ماكو صف (مو صف فاضي ينرفض E_REQUIRED)

	{Num: 7, Entity: "payroll_fixed_costs", Title: "🧾 التكاليف الثابتة", Salary: true,
		Cols: cols(`old_id scope month kind amount:money note`),
		SQL: `SELECT id, ` + scope(`month = (SELECT max(month) FROM "CostExpense")`) + `, month, kind, amount, ` + nz(`note`) + `
			FROM "CostExpense" ORDER BY month, "createdAt", id`},

	{Num: 8, Entity: "payroll_downtime", Title: "⏸️ فترات التوقف", Salary: true,
		Cols: cols(`old_id start_date:date end_date:date reason created_by_old_id`),
		SQL:  `SELECT id, "startDate", "endDate", reason, "createdById" FROM "DowntimePeriod" ORDER BY "startDate", id`},

	{Num: 9, Entity: "skills", Title: "🛠️ المهارات", Cols: cols(`old_id name service_old_id category description`),
		SQL: `SELECT id, name, "serviceId", ` + nz(`category`) + `, ` + nz(`description`) + ` FROM "Skill" ORDER BY "createdAt", id`},

	{Num: 10, Entity: "employee_skills", Title: "🧑‍🔧 مهارات الموظفين", Cols: cols(`old_id employee_old_id skill_old_id can_perform:bool created_at:ts`),
		SQL: `SELECT id, "employeeId", "skillId", "canPerform", "createdAt" FROM "EmployeeSkill" ORDER BY "createdAt", id`},

	{Num: 11, Entity: "remote_plans", Title: "🏠 خطط العمل عن بعد", Salary: true,
		Cols: cols(`old_id employee_old_id target_hours:int hourly_rate:money set_at:ts`),
		SQL:  `SELECT "employeeId", "employeeId", "targetHours", "hourlyRateIQD", "setAt" FROM "RemoteHoursPlan" ORDER BY "employeeId"`},

	{Num: 12, Entity: "services", Title: "🧰 الخدمات",
		Cols: cols(`old_id name category division service_kind sla_hours:int min_photos:int requires_device_info:bool v2_service_code`),
		SQL: `SELECT id, name, ` + nz(`category`) + `, division, ` + nz(`"serviceKind"`) + `, "slaHours", "minPhotos", "requiresDeviceInfo", NULL
			FROM "Service" ORDER BY division, name, id`},

	{Num: 13, Entity: "service_prices_old", Title: "🏷️ أسعار القديم (أرشيف)",
		Cols: cols(`old_id table service_old_id label unit mode price:money included_qty:num extra_per_unit:money details:json active:bool`),
		SQL: `SELECT 'ServiceInvoiceOption:' || id, 'ServiceInvoiceOption', "serviceId", label, unit, NULL, "unitPrice", NULL, NULL,
				jsonb_build_object('sortOrder', "sortOrder"), NULL::boolean FROM "ServiceInvoiceOption"
			UNION ALL SELECT 'NetworkPriceItem:' || id, 'NetworkPriceItem', NULL, label, unit, "pricingMode", "basePrice", "includedQty", "extraPerUnit",
				jsonb_build_object('brackets', brackets, 'note', note, 'sortOrder', "sortOrder"), active FROM "NetworkPriceItem"
			UNION ALL SELECT 'DecorRate:' || id, 'DecorRate', "serviceId", name, unit, NULL, price, NULL, NULL, NULL, active FROM "DecorRate"
			UNION ALL SELECT 'SystemPriceCatalog:' || id, 'SystemPriceCatalog', NULL, "itemName", NULL, category, value, NULL, NULL,
				jsonb_build_object('systemName', "systemName", 'category', category), NULL FROM "SystemPriceCatalog"
			UNION ALL SELECT 'StandardPrice:' || key, 'StandardPrice', NULL, product, NULL, NULL, price, NULL, NULL,
				jsonb_build_object('source', source), NULL FROM "StandardPrice"
			UNION ALL SELECT 'ServiceInvoiceRule:' || "serviceId", 'ServiceInvoiceRule', "serviceId", 'حد أدنى للعمل', NULL, NULL, "minWork", NULL, NULL,
				jsonb_build_object('minTiers', "minTiers"), NULL FROM "ServiceInvoiceRule"`},

	{Num: 14, Entity: "service_standard_times", Title: "⏱️ الأوقات القياسية",
		Cols: cols(`old_id service_old_id minutes:int set_by_old_id set_at:ts`),
		SQL:  `SELECT "serviceId", "serviceId", minutes, "setById", "setAt" FROM "ServiceStandardTime" ORDER BY "serviceId"`},

	{Num: 15, Entity: "customers", Title: "🙋 الزبائن",
		Cols: cols(`old_id customer_code:int kind name contact_name phone phone2 location location_url lat:num lng:num position vip:bool vip_title vip_note false_claim_count:int created_at:ts`),
		// (ل) 12-07 بروفة النقل: kind=org مقترح إذا الاسم بيه كلمة جهة (orgWords). contact_name يبقى فاضي
		// (القديم ما بيه مسؤول — ما نخترع): المستورد يكتب «المسؤول» ويا تنبيه W_ORG_NO_CONTACT (العقد ملف 15).
		SQL: `SELECT c.id, c."customerCode", CASE WHEN ` + orgName(`c.name`) + ` THEN 'org' END, c.name, NULL, c.phone, NULL, ` + nz(`c.location`) + `, ` + nz(`c."locationUrl"`) + `,
			COALESCE(c.lat, c."mapLatitude"), COALESCE(c.lng, c."mapLongitude"), ` + nz(`c.position`) + `,
			v.id IS NOT NULL, ` + nz(`v."customerPosition"`) + `, NULLIF(concat_ws(' — ', ` + nz(`v."requestSummary"`) + `, ` + nz(`v.note`) + `), ''),
			c."falseClaimCount", c."createdAt"
			FROM "Customer" c
			LEFT JOIN LATERAL (SELECT * FROM "VipCustomer" vv WHERE vv."customerId" = c.id ORDER BY vv."createdAt" DESC, vv.id DESC LIMIT 1) v ON true
			ORDER BY c."customerCode", c.id`},

	{Num: 16, Entity: "gps_customers", Title: "📡 زبائن الـGPS",
		Cols: cols(`old_id full_name father_name grandfather_name phone address governorate id_card_front_file_old_id id_card_back_file_old_id residence_front_file_old_id residence_back_file_old_id created_at:ts`),
		SQL: `SELECT id, "fullName", ` + nz(`"fatherName"`) + `, ` + nz(`"grandfatherName"`) + `, phone, ` + nz(`address`) + `, ` + nz(`governorate`) + `,
			` + fileRef(`"idCardFrontUrl"`, `'GpsCustomer:' || id || ':id_front'`) + `, ` + fileRef(`"idCardBackUrl"`, `'GpsCustomer:' || id || ':id_back'`) + `,
			` + fileRef(`"residenceCardFrontUrl"`, `'GpsCustomer:' || id || ':res_front'`) + `, ` + fileRef(`"residenceCardBackUrl"`, `'GpsCustomer:' || id || ':res_back'`) + `,
			"createdAt" FROM "GpsCustomer" ORDER BY "createdAt", id`},

	{Num: 17, Entity: "suppliers", Title: "🏭 الموردين",
		Cols: cols(`old_id kind name owner_name phone address location_url specialty trader_types is_material_supplier:bool is_contractor:bool is_competitor:bool notes created_at:ts`),
		SQL: `SELECT 'Supplier:' || id, 'company', "companyName", ` + nz(`"ownerName"`) + `, ` + nz(`phone`) + `, ` + nz(`address`) + `, ` + nz(`"locationUrl"`) + `,
				NULL, NULLIF(array_to_string("traderTypes", ' | '), ''), "isMaterialSupplier", "isContractor", "isCompetitor", ` + nz(`notes`) + `, "createdAt"
				FROM "Supplier"
			UNION ALL SELECT 'TechSupplier:' || id, 'technician', "companyName", ` + nz(`"ownerName"`) + `, ` + nz(`phone`) + `, ` + nz(`address`) + `, ` + nz(`"locationUrl"`) + `,
				` + nz(`specialty`) + `, NULL, NULL, NULL, NULL, ` + nz(`notes`) + `, "createdAt"
				FROM "TechSupplier"`},

	{Num: 18, Entity: "supplier_contacts", Title: "📞 تواصل الموردين",
		Cols: cols(`old_id scope supplier_old_id kind note by_old_id at:ts value:int`),
		SQL: `SELECT id, 'live', CASE "supplierKind" WHEN 'TECH' THEN 'TechSupplier:' ELSE 'Supplier:' END || "supplierId", kind, ` + nz(`note`) + `, "byId", at, NULL::int
				FROM "SupplierContact"
			UNION ALL SELECT 'SupplierRating:' || id, 'history', 'Supplier:' || "supplierId", 'RATING', ` + nz(`note`) + `, "ratedById", "createdAt", value
				FROM "SupplierRating"`},

	{Num: 19, Entity: "stock_products", Title: "📦 المواد والمنتجات",
		Cols: cols(`old_id code name model unit specs sell_price:money wholesale_price:money profit_per_unit:money image_file_old_id service_text source availability`),
		SQL: `SELECT 'Material:' || id, ` + nz(`code`) + `, name, NULL, NULL, NULL, "sellPrice", "wholesalePrice", "profitPerUnit", NULL, NULL, NULL, NULL
				FROM "Material"
			UNION ALL SELECT 'Product:' || id, NULL, name, ` + nz(`"modelName"`) + `, ` + nz(`unit`) + `, ` + nz(`specs`) + `, "defaultPrice", "wholesalePrice", NULL,
				` + fileRef(`"imageBase64"`, `'Product:' || id`) + `, ` + nz(`"serviceText"`) + `, ` + nz(`source`) + `, availability
				FROM "Product"`},

	{Num: 20, Entity: "stock_balances", Title: "🔢 رصيد المخزن",
		Cols: cols(`old_id product_old_id qty:num counted_at:ts counted_by_old_id unit_cost:money`),
		SQL: `SELECT 'Material:' || id, 'Material:' || id, "stockQty", "stockCountedAt", "stockCountedById", "wholesalePrice"
			FROM "Material" WHERE "stockQty" IS NOT NULL ORDER BY name, id`},

	{Num: 21, Entity: "tool_items", Title: "🔧 أنواع العُدد",
		Cols: cols(`old_id also_old_ids name in_template:bool store_total:int store_available:int barcode`),
		SQL: `WITH ` + toolGroupsCTE + `
			SELECT g.primary_oid,
				NULLIF((SELECT string_agg(a.oid, ' | ' ORDER BY a.pr, a.ca, a.oid) FROM tall a WHERE a.k = g.k AND a.oid <> g.primary_oid), ''),
				g.name,
				EXISTS (SELECT 1 FROM tall a WHERE a.k = g.k AND a.pr = 2),
				(SELECT sum(o."totalQuantity") FROM tall a JOIN "OnDemandTool" o ON o.id = a.rid WHERE a.k = g.k AND a.pr = 1),
				(SELECT sum(o."availableQuantity") FROM tall a JOIN "OnDemandTool" o ON o.id = a.rid WHERE a.k = g.k AND a.pr = 1),
				(SELECT string_agg(o.barcode, ' | ' ORDER BY o.barcode) FROM tall a JOIN "OnDemandTool" o ON o.id = a.rid WHERE a.k = g.k AND a.pr = 1)
			FROM tgroup g ORDER BY g.name`},

	{Num: 22, Entity: "tool_personal", Title: "🎒 العدة الشخصية",
		Cols: cols(`old_id employee_old_id tool_old_id qty:int statuses barcodes`),
		SQL: `WITH ` + toolGroupsCTE + `, pt AS (
				SELECT p.*, lower(regexp_replace(btrim(p.name), '\s+', ' ', 'g')) AS k FROM "PersonalTool" p
			)
			SELECT pt."employeeId" || ':' || pt.k, pt."employeeId", g.primary_oid, count(*),
				string_agg(DISTINCT pt.status::text, ' | '), string_agg(pt.barcode, ' | ' ORDER BY pt.barcode)
			FROM pt LEFT JOIN tgroup g ON g.k = pt.k
			WHERE pt.k <> ''
			GROUP BY pt."employeeId", pt.k, g.primary_oid ORDER BY pt."employeeId", pt.k`},

	{Num: 23, Entity: "tool_custody", Title: "🤝 عهدة العُدد",
		Cols: cols(`old_id scope employee_old_id tool_old_id taken_at:ts status_old return_requested_at:ts return_photo_file_old_id reason description`),
		SQL: `WITH ` + toolGroupsCTE + `
			SELECT r.id, ` + scope(`(r.status::text = 'APPROVED' AND r."takenAt" IS NOT NULL AND r."returnedAt" IS NULL)`) + `,
				r."employeeId", COALESCE(g.primary_oid, 'OnDemandTool:' || r."toolId"), r."takenAt", r.status::text, r."returnRequestedAt",
				` + fileRef(`r."returnPhoto"`, `'ToolRequest:' || r.id || ':return'`) + `, ` + nz(`r.reason`) + `, ` + nz(`r.description`) + `
			FROM "ToolRequest" r JOIN "OnDemandTool" o ON o.id = r."toolId"
			LEFT JOIN tgroup g ON g.k = lower(regexp_replace(btrim(o.name), '\s+', ' ', 'g'))
			ORDER BY r."requestedAt", r.id`},

	{Num: 24, Entity: "vehicles", Title: "🚗 السيارات",
		Cols: cols(`old_id name plate model year:int fuel odometer:int active:bool color type chassis_number engine_number condition`),
		SQL: `SELECT id, name, "plateNumber", ` + nz(`model`) + `, year, ` + nz(`"fuelType"`) + `, "currentOdometer", "isActive",
			` + nz(`color`) + `, ` + nz(`type`) + `, ` + nz(`"chassisNumber"`) + `, ` + nz(`"engineNumber"`) + `, ` + nz(`condition`) + `
			FROM "Vehicle" ORDER BY "createdAt", id`},

	{Num: 25, Entity: "vehicle_documents", Title: "📄 أوراق السيارات",
		Cols: cols(`old_id vehicle_old_id document_type document_number issue_date:date expiry_date:date file_old_id notes`),
		SQL: `SELECT id, "vehicleId", "documentType", ` + nz(`"documentNumber"`) + `, ` + bd(`"issueDate"`) + `, ` + bd(`"expiryDate"`) + `,
			` + fileRef(`"fileUrl"`, `'VehicleDocument:' || id`) + `, ` + nz(`notes`) + `
			FROM "VehicleDocument" ORDER BY "createdAt", id`},

	{Num: 26, Entity: "vehicle_logs", Title: "⛽ سجل السيارات",
		Cols: cols(`old_id scope vehicle_old_id type performed_at:ts cost:money odometer:int next_due_odometer:int next_due_at:ts liters:num station receipt_no receipt_file_old_id notes recorded_by_old_id`),
		SQL: `SELECT l.id, ` + scope(`(l."performedAt" >= {AS_OF} - interval '12 months' AND v."isActive")`) + `, l."vehicleId", l.type, l."performedAt", l.cost,
			l.odometer, l."nextDueOdometer", l."nextDueAt", l.liters, ` + nz(`l."stationName"`) + `, ` + nz(`l."receiptNumber"`) + `,
			` + fileRef(`l."receiptPhotoBase64"`, `'VehicleLog:' || l.id`) + `, ` + nz(`l.notes`) + `, COALESCE(l."filledByEmployeeId", l."recordedById")
			FROM "VehicleLog" l LEFT JOIN "Vehicle" v ON v.id = l."vehicleId" ORDER BY l."performedAt", l.id`},

	{Num: 27, Entity: "vehicle_parts", Title: "⚙️ قطع السيارات",
		Cols: cols(`old_id scope vehicle_old_id part_type installed_at:ts installed_odometer:int life_km:int life_months:int cost:money notes replaced_at:ts`),
		SQL: `SELECT id, ` + scope(`"replacedAt" IS NULL`) + `, "vehicleId", "partType", "installedAt", "installedOdometer", "expectedLifespanKm",
			"expectedLifespanMonths", cost, ` + nz(`notes`) + `, "replacedAt" FROM "VehiclePart" ORDER BY "installedAt", id`},

	{Num: 28, Entity: "vehicle_missions", Title: "🛣️ المشاوير",
		Cols: cols(`old_id scope vehicle_old_id driver_old_id purpose destination started_at:ts ended_at:ts start_odometer:int end_odometer:int status notes`),
		SQL: `SELECT id, ` + scope(`(status = 'IN_PROGRESS' OR (status = 'COMPLETED' AND "endedAt" >= {AS_OF} - interval '3 months'))`) + `,
			"vehicleId", "driverId", purpose, destination, "startedAt", "endedAt", "startOdometer", "endOdometer", status, ` + nz(`notes`) + `
			FROM "VehicleMission" ORDER BY "startedAt", id`},

	{Num: 29, Entity: "vehicle_incidents", Title: "💥 حوادث السيارات",
		Cols: cols(`old_id scope vehicle_old_id type description location driver_old_id people_present police_report_number cost:money repair_cost:money reported_by_old_id created_at:ts attachment_file_old_ids`),
		SQL: `SELECT i.id, ` + scope(`i.status = 'OPEN'`) + `, i."vehicleId", i.type, i.description, ` + nz(`i.location`) + `, COALESCE(i."driverId", i."responsibleEmployeeId"),
			` + nz(`i."peoplePresent"`) + `, ` + nz(`i."policeReportNumber"`) + `, i.cost, i."repairCost", i."reportedById", i."createdAt",
			(SELECT string_agg('VehicleIncidentAttachment:' || a.id, ' | ' ORDER BY a."createdAt", a.id) FROM "VehicleIncidentAttachment" a
				WHERE a."incidentId" = i.id AND NULLIF(btrim(a.url), '') IS NOT NULL)
			FROM "VehicleIncident" i ORDER BY i."createdAt", i.id`},

	{Num: 30, Entity: "vehicle_reservations", Title: "📅 حجز السيارات",
		Cols: cols(`old_id scope vehicle_old_id requested_by_old_id purpose start_at:ts end_at:ts status approved_by_old_id decided_at:ts rejection_reason`),
		SQL: `SELECT id, ` + scope(`(status IN ('PENDING', 'APPROVED') AND "endAt" >= {AS_OF})`) + `, "vehicleId", "requestedById", purpose, "startAt", "endAt",
			status, "approvedById", "decidedAt", ` + nz(`"rejectionReason"`) + ` FROM "VehicleBooking" ORDER BY "startAt", id`},

	{Num: 31, Entity: "vehicle_daily", Title: "🧽 تقييم السيارات والغسل",
		Cols: cols(`old_id scope vehicle_old_id day:date exterior_clean:int exterior_condition:int tires:int glass:int lights:int technical:int interior_clean:int seats:int interior_dirt:int smell:int wash:int fault_description by_old_id is_wash:bool`),
		SQL: `SELECT 'VehicleDailyRating:' || id, ` + scope(`("ratedDate" >= {EVAL_MONTH} AND "ratedDate" < {EVAL_NEXT})`) + `, "vehicleId", "ratedDate",
				"exteriorClean", "exteriorCondition", "tireCondition", "glassClean", "lightsCondition", "technicalFaults", "interiorClean", "seatsCondition",
				"interiorDirt", smell, wash, ` + nz(`"faultDescription"`) + `, "recordedById", false FROM "VehicleDailyRating"
			UNION ALL SELECT 'VehicleWashLog:' || id, ` + scope(`("washDate" >= {EVAL_MONTH} AND "washDate" < {EVAL_NEXT})`) + `, "vehicleId", "washDate",
				NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, "employeeId", true FROM "VehicleWashLog"`},

	{Num: 32, Entity: "gps_sims", Title: "📶 الشرائح",
		Cols: cols(`old_id sim_number iccid operator status customer_old_id assigned_at:ts released_at:ts burned_at:ts notes created_at:ts`),
		SQL: `SELECT id, "simNumber", ` + nz(`iccid`) + `, operator::text, status::text, "customerId", "assignedAt", "releasedAt", "burnedAt", ` + nz(`notes`) + `, "createdAt"
			FROM "SimCard" ORDER BY "createdAt", id`},

	{Num: 33, Entity: "gps_devices", Title: "🛰️ أجهزة الـGPS",
		Cols: cols(`old_id scope customer_old_id sold_by_old_id handled_by_old_id purchase_type subscription_type status gps_number sim_old_id
			subscription_start:ts subscription_end:ts subscription_status notes invoice_file_old_id residence_card_number credentials_message delivered_at:ts activation_date:ts created_at:ts`),
		// status: الأعلام تغلب الحالة (المستورد: DELIVERED←delivered، ACTIVATED←activated، CHECKED←checked، PENDING/APPROVED←new).
		// CustomerGpsInfo (الجدول البسيط القديم) ← history بنفس الملف.
		// (ل) 12-07 مراجعة الأمان: credentials_message = يوزر وباسورد منصة التتبع مال الزبون نص صريح —
		// كلمات السر ما تنتقل (العقد ٠.٢)، فالعمود يبقى بالعنوان (العقد ثابت) وقيمته فاضية دايماً.
		SQL: `SELECT id, ` + scope(`status::text <> 'REJECTED'`) + `, "customerId", "employeeId", COALESCE("adminId", "assignedTechnicianId"),
				"purchaseType"::text, "subscriptionType"::text,
				CASE WHEN status::text = 'REJECTED' THEN 'REJECTED' WHEN "isDelivered" THEN 'DELIVERED' WHEN "isActivated" THEN 'ACTIVATED'
					WHEN "isChecked" THEN 'CHECKED' ELSE status::text END,
				` + nz(`"gpsNumber"`) + `, "simCardId", "subscriptionStart", "subscriptionEnd", "subscriptionStatus"::text, ` + nz(`notes`) + `,
				` + fileRef(`"invoicePhotoUrl"`, `'GpsDeviceRequest:' || id || ':invoice'`) + `, ` + nz(`"residenceCardNumber"`) + `, NULL,
				"deliveredAt", "activationDate", "createdAt"
				FROM "GpsDeviceRequest"
			UNION ALL SELECT 'CustomerGpsInfo:' || id, 'history', "customerId", NULL, NULL, NULL, NULL, NULL, ` + nz(`"gpsNumber"`) + `, NULL,
				NULL, "subscriptionEnd", NULL, ` + nz(`"deviceId"`) + `, NULL, NULL, NULL, NULL, NULL, "createdAt"
				FROM "CustomerGpsInfo"`},

	{Num: 34, Entity: "gps_prices", Title: "💵 أسعار اشتراك الـGPS",
		Cols: cols(`old_id scope subscription_type price:money created_at:ts`),
		SQL: `SELECT p.id, ` + scope(`p.id = (SELECT x.id FROM "GpsSubscriptionPrice" x WHERE x."subscriptionType" = p."subscriptionType" ORDER BY x."createdAt" DESC, x.id DESC LIMIT 1)`) + `,
			p."subscriptionType"::text, p.price, p."createdAt" FROM "GpsSubscriptionPrice" p ORDER BY p."subscriptionType", p."createdAt", p.id`},

	{Num: 35, Entity: "gps_renewals", Title: "🔄 تجديد الـGPS",
		Cols: cols(`old_id scope device_old_id requested_by_old_id subscription_type price:money new_end_date:ts status created_at:ts`),
		SQL: `SELECT id, ` + scope(`status::text = 'PENDING'`) + `, "deviceRequestId", "employeeId", "subscriptionType"::text, price, "newEndDate", status::text, "createdAt"
			FROM "GpsRenewalRequest" ORDER BY "createdAt", id`},

	{Num: 36, Entity: "gps_followups", Title: "☎️ متابعة تجديد الـGPS",
		Cols: cols(`old_id device_old_id outcome notes called_by_old_id called_at:ts sub_end:date`),
		SQL: `SELECT f.id, f."deviceRequestId", f.outcome, ` + nz(`f.notes`) + `, f."calledById", f."calledAt", ` + bd(`d."subscriptionEnd"`) + `
			FROM "GpsRenewalFollowUp" f LEFT JOIN "GpsDeviceRequest" d ON d.id = f."deviceRequestId" ORDER BY f."calledAt", f.id`},

	{Num: 37, Entity: "gps_maintenance", Title: "🔩 صيانة الـGPS",
		Cols: cols(`old_id scope customer_old_id device_old_id problem_description status admin_notes requested_by_old_id handled_by_old_id created_at:ts resolved_at:ts`),
		SQL: `SELECT m.id, ` + scope(`m.status::text IN ('PENDING', 'IN_PROGRESS')`) + `, m."customerId",
			(SELECT CASE WHEN count(*) = 1 THEN min(d.id) END FROM "GpsDeviceRequest" d WHERE d."customerId" = m."customerId" AND d.status::text <> 'REJECTED'),
			m."problemDescription", m.status::text, ` + nz(`m."adminNotes"`) + `, m."employeeId", m."adminId", m."createdAt", m."resolvedAt"
			FROM "GpsMaintenanceRequest" m ORDER BY m."createdAt", m.id`},

	{Num: 38, Entity: "quotations", Title: "📝 عروض الأسعار",
		Cols: cols(`old_id scope quotation_number customer_old_id customer_name customer_phone customer_address project_name status grand_total:money
			discount_percent:num discount_value:money tax_percent:num tax_value:money net_total:money terms:json notes duration valid_until:date
			created_by_old_id created_at:ts project_old_id layout cover:json annex:json profile:json`),
		SQL: `SELECT q.id, ` + scope(quotationLive("q")) + `, q."quotationNumber", ` + customerByPhone(`q."customerPhone"`) + `,
			q."customerName", ` + nz(`q."customerPhone"`) + `, ` + nz(`q."customerAddress"`) + `, ` + nz(`q."projectName"`) + `, q.status::text, q."grandTotal",
			q."discountPercent", q."discountValue", q."taxPercent", q."taxValue", q."netTotal", q.terms, ` + nz(`q.notes`) + `, ` + nz(`q.duration`) + `, q."validUntil",
			q."createdByEmployeeId", q."createdAt", q."projectId", q.layout, q.cover, q.annex, q.profile
			FROM "Quotation" q ORDER BY q."createdAt", q.id`},

	{Num: 39, Entity: "quotation_items", Title: "📋 بنود العروض",
		Cols: cols(`old_id scope quotation_old_id sort:int product_name model_name specs category unit quantity:num unit_price:money total_price:money image_file_old_id`),
		SQL: `SELECT i.id, ` + scope(quotationLive("q")) + `, i."quotationId", i."sortIndex", i."productName", ` + nz(`i."modelName"`) + `, ` + nz(`i.specs`) + `,
			` + nz(`i.category`) + `, ` + nz(`i.unit`) + `, i.quantity, i."unitPrice", i."totalPrice", ` + fileRef(`i."imageBase64"`, `'QuotationItem:' || i.id`) + `
			FROM "QuotationItem" i JOIN "Quotation" q ON q.id = i."quotationId" ORDER BY i."quotationId", i."sortIndex", i.id`},

	{Num: 40, Entity: "bookings", Title: "📅 الحجوزات",
		Cols: cols(`old_id scope code customer_old_id booking_type maintenance_type work_type project_speed urgent:bool status_old
			waiting_since:ts waiting_kind waiting_note scheduled_at:ts scheduled_end_at:ts shift address address_description location_url map_location
			lat:num lng:num notes admin_notes crew_notes project_notes device_count:int vehicle_type service_old_ids
			quoted_price:money amount_collected:money advance_paid:money invoice_net_total:money invoice_status external_invoice_no holder_hint
			accepted_at:ts materials_ready_at:ts departed_at:ts arrived_at:ts started_at:ts completed_at:ts work_stopped_at:ts work_stop_reason
			cancelled_at:ts cancel_reason archived_at:ts archive_reason parent_booking_old_id partial_job_booking_old_id
			source_old partner_old_id customer_account_old_id internal_employee_name internal_department created_by_old_id created_at:ts updated_at:ts`),
		SQL: `SELECT b.id, ` + scope(bookingLive("b")) + `, b.code, b."customerId", b."bookingType"::text, b."maintenanceType"::text, b."workType"::text,
			b."projectSpeed"::text, (b.priority::text = 'URGENT' OR b.urgency::text = 'ASAP'), b.status::text,
			b."waitingSince", ` + nz(`b."waitingKind"`) + `, ` + nz(`b."waitingNote"`) + `, b."scheduledAt", b."scheduledEndAt", b.shift::text,
			` + nz(`b.address`) + `, ` + nz(`b."addressDescription"`) + `, ` + nz(`b."locationUrl"`) + `, ` + nz(`b."mapLocation"`) + `,
			b."mapLatitude", b."mapLongitude", ` + nz(`b.notes`) + `, ` + nz(`b."adminNotes"`) + `, ` + nz(`b."crewNotes"`) + `, ` + nz(`b."projectNotes"`) + `,
			b."deviceCount", ` + nz(`b."vehicleType"`) + `,
			(SELECT string_agg(DISTINCT s, ' | ') FROM (SELECT bsv."serviceId" AS s FROM "BookingService" bsv WHERE bsv."bookingId" = b.id
				UNION SELECT b."serviceId" WHERE b."serviceId" IS NOT NULL) ss),
			b."quotedPrice", b."amountCollected", b."advancePaid", li."netTotal", li.status, ` + nz(`li."externalInvoiceNumber"`) + `,
			CASE WHEN b."transferToProjects" THEN 'projects' WHEN b."handoverToId" IS NOT NULL AND b."techDecision" IS NULL THEN 'technicians' ELSE 'bookings' END,
			b."acceptedAt", b."materialsReadyAt", b."departedAt", b."arrivedAt", b."startedAt", b."completedAt", b."workStoppedAt", ` + nz(`b."workStopReason"`) + `,
			b."cancelledAt", ` + nz(`b."cancelReason"`) + `, b."archivedAt", ` + nz(`b."archiveReason"`) + `, b."parentBookingId", b."partialJobBookingId",
			` + nz(`b.source`) + `, b."partnerId", b."customerAccountId", ` + nz(`b."internalEmployeeName"`) + `, ` + nz(`b."internalDepartment"`) + `,
			b."createdById", b."createdAt", b."updatedAt"
			FROM "Booking" b
			LEFT JOIN LATERAL (SELECT l."netTotal", l.status, l."externalInvoiceNumber" FROM "LeaderInvoice" l WHERE l."bookingId" = b.id
				ORDER BY (l.status = 'APPROVED') DESC, l."createdAt" DESC, l.id DESC LIMIT 1) li ON true
			ORDER BY b."createdAt", b.id`},

	{Num: 41, Entity: "booking_crew", Title: "👥 كادر الحجوزات",
		Cols: cols(`old_id scope booking_old_id employee_old_id role is_leader_flag:bool assigned_by_old_id created_at:ts`),
		SQL: `SELECT a.id, ` + bookingScopeOf(`a."bookingId"`) + `, a."bookingId", a."employeeId", a.role::text, e."isLeader", a."assignedById", a."createdAt"
				FROM "BookingAssignment" a LEFT JOIN "Employee" e ON e.id = a."employeeId"
			UNION ALL SELECT 'BookingVisitCrew:' || c.id, 'history', v."bookingId", c."employeeId", c.role, c."isLeader", NULL, v."createdAt"
				FROM "BookingVisitCrew" c JOIN "BookingVisit" v ON v.id = c."visitId"`},

	{Num: 42, Entity: "booking_stages", Title: "🚩 مراحل الحجوزات",
		Cols: cols(`old_id scope booking_old_id stage employee_old_id pressed_at:ts received_at:ts offline:bool lat:num lng:num accuracy_m:num distance_m:num verdict`),
		SQL: `SELECT p.id, ` + bookingScopeOf(`p."bookingId"`) + `, p."bookingId", p.stage, p."employeeId", p."pressedAt", p."receivedAt", p.offline,
			p.lat, p.lng, p.accuracy, p."distanceM", p.verdict FROM "BookingStageProof" p ORDER BY p."bookingId", p."pressedAt", p.id`},

	{Num: 43, Entity: "booking_reports", Title: "🗒️ تقارير العمل",
		Cols: cols(`old_id scope booking_old_id employee_old_id work_status events extra_requests cleaned_site:bool gave_info:bool stop_reason notes sheet:json created_at:ts`),
		// آخر تقرير للحجز الحي = live؛ الباقي (والتقدم والكشف) = history.
		SQL: `SELECT w.id, CASE WHEN ` + bookingScopeOf(`w."bookingId"`) + ` = 'live' AND w.id = (SELECT x.id FROM "WorkReport" x WHERE x."bookingId" = w."bookingId"
				ORDER BY x."createdAt" DESC, x.id DESC LIMIT 1) THEN 'live' ELSE 'history' END,
				w."bookingId", w."employeeId", w."workStatus"::text, ` + nz(`w.events`) + `, ` + nz(`w."extraRequests"`) + `, w."cleanedSite", w."gaveInfo",
				` + nz(`w."stopReason"`) + `, ` + nz(`w.notes`) + `, w.sheet, w."createdAt"
				FROM "WorkReport" w
			UNION ALL SELECT 'BookingProgressReport:' || r.id, 'history', r."bookingId", r."reportedById", NULL, ` + nz(`r.blockers`) + `, NULL, NULL, NULL, NULL,
				` + nz(`r."workDone"`) + `, jsonb_build_object('dayNumber', r."dayNumber", 'workDone', r."workDone", 'remainingWork', r."remainingWork",
					'percentDone', r."percentDone", 'materialsUsed', r."materialsUsed", 'crewSnapshot', r."crewSnapshot", 'sheet', r.sheet), r."createdAt"
				FROM "BookingProgressReport" r
			UNION ALL SELECT 'BookingSurveyReport:' || s.id, 'history', s."bookingId", s."employeeId", NULL, NULL, NULL, NULL, NULL, NULL,
				` + nz(`s."customerWants"`) + `, jsonb_build_object('customerWants', s."customerWants", 'siteAreaSqm', s."siteAreaSqm",
					'siteDetails', s."siteDetails", 'otherNotes', s."otherNotes"), s."createdAt"
				FROM "BookingSurveyReport" s`},

	{Num: 44, Entity: "booking_photos", Title: "📷 صور الحجوزات",
		Cols: cols(`old_id scope booking_old_id phase file_old_id employee_old_id created_at:ts`),
		SQL: `SELECT 'WorkPhoto:' || w.id, ` + bookingScopeOf(`w."bookingId"`) + `, w."bookingId", upper(w.phase), 'WorkPhoto:' || w.id, w."employeeId", w."createdAt"
				FROM "WorkPhoto" w WHERE NULLIF(btrim(w."fileKey"), '') IS NOT NULL
			UNION ALL SELECT 'SurveyPhoto:' || s.id, ` + bookingScopeOf(`s."bookingId"`) + `, s."bookingId", 'SURVEY', 'SurveyPhoto:' || s.id, s."uploadedById", s."createdAt"
				FROM "SurveyPhoto" s WHERE s."bookingId" IS NOT NULL AND NULLIF(btrim(s."fileKey"), '') IS NOT NULL
			UNION ALL SELECT 'CustomerBookingPhoto:' || c.id, ` + bookingScopeOf(`c."bookingId"`) + `, c."bookingId", 'CUSTOMER', 'CustomerBookingPhoto:' || c.id, NULL, c."createdAt"
				FROM "CustomerBookingPhoto" c WHERE NULLIF(btrim(c.key), '') IS NOT NULL`},

	{Num: 45, Entity: "booking_audits", Title: "🧮 فواتير الليدر والتدقيق",
		Cols: cols(`old_id scope booking_old_id leader_old_id accounting_code status execution_cost:money materials_total:money discount_value:money net_total:money
			is_free:bool free_reason_note audit_verdict audit_note audited_amount:money audited_by_old_id audited_at:ts approved_by_old_id approved_at:ts external_invoice_no details:json`),
		SQL: `SELECT l.id, CASE WHEN l."bookingId" IS NULL THEN 'history' ELSE ` + bookingScopeOf(`l."bookingId"`) + ` END, l."bookingId", l."employeeId",
			l."accountingCode", l.status, l."executionCost", l."materialsTotal", l."discountValue", l."netTotal", l."isFree", ` + nz(`l."freeReasonNote"`) + `,
			` + nz(`l."auditVerdict"`) + `, ` + nz(`l."auditNote"`) + `, l."auditedAmount", l."auditedById", l."auditedAt", l."approvedByEmployeeId", l."approvedAt",
			` + nz(`l."externalInvoiceNumber"`) + `,
			jsonb_build_object('systems', l.systems, 'items', l.items, 'totalDeviceCount', l."totalDeviceCount", 'pricingMode', l."pricingMode",
				'manualWork', l."manualWork", 'manualPriceNote', l."manualPriceNote", 'customerName', l."customerName", 'customerPhone', l."customerPhone",
				'revokedAt', l."revokedAt", 'revokeReason', l."revokeReason", 'returnedAt', l."returnedAt", 'returnReason', l."returnReason",
				'monitorVerdict', l."monitorVerdict", 'monitorNote', l."monitorNote",
				'materials', (SELECT jsonb_agg(jsonb_build_object('materialId', m."materialId", 'name', m.name, 'quantity', m.quantity, 'unitPrice', m."unitPrice",
					'profitPerUnit', m."profitPerUnit", 'lineTotal', m."lineTotal") ORDER BY m."createdAt", m.id) FROM "LeaderInvoiceMaterialItem" m WHERE m."leaderInvoiceId" = l.id),
				'adjustments', (SELECT jsonb_agg(jsonb_build_object('oldNetTotal', a."oldNetTotal", 'newNetTotal', a."newNetTotal", 'oldExecutionCost', a."oldExecutionCost",
					'newExecutionCost', a."newExecutionCost", 'oldMaterialsTotal', a."oldMaterialsTotal", 'newMaterialsTotal', a."newMaterialsTotal",
					'oldDiscountValue', a."oldDiscountValue", 'newDiscountValue', a."newDiscountValue", 'reason', a.reason, 'byId', a."adjustedById", 'at', a."createdAt")
					ORDER BY a."createdAt", a.id) FROM "LeaderInvoiceAdjustment" a WHERE a."invoiceId" = l.id))
			FROM "LeaderInvoice" l ORDER BY l."createdAt", l.id`},

	{Num: 46, Entity: "credits", Title: "⏳ الآجل",
		Cols: cols(`old_id scope kind booking_old_id project_old_id customer_name phone title amount:money paid_total:money due_date:date note created_by_old_id created_at:ts`),
		SQL: `SELECT c.id, ` + scope(creditLive("c")) + `, c.kind, c."bookingId", c."projectId", ` + nz(`c."customerName"`) + `, ` + nz(`c.phone`) + `, c.title, c.amount,
			COALESCE((SELECT sum(p.amount) FROM "CreditPayment" p WHERE p."creditId" = c.id), 0), c."dueDate", ` + nz(`c.note`) + `, c."createdById", c."createdAt"
			FROM "CreditSale" c ORDER BY c."createdAt", c.id`},

	{Num: 47, Entity: "credit_payments", Title: "💳 دفعات الآجل",
		Cols: cols(`old_id scope credit_old_id amount:money paid_at:date note by_old_id created_at:ts`),
		SQL: `SELECT p.id, COALESCE((SELECT ` + scope(creditLive("c")) + ` FROM "CreditSale" c WHERE c.id = p."creditId"), 'history'), p."creditId", p.amount,
			p."paidAt", ` + nz(`p.note`) + `, p."byId", p."createdAt" FROM "CreditPayment" p ORDER BY p."createdAt", p.id`},

	{Num: 48, Entity: "projects", Title: "🏗️ المشاريع",
		Cols: cols(`old_id scope code name customer_old_id booking_old_id stage responsible_old_id surveyor_old_id contract_value:money contract_set_at:ts
			signed_contract_file_old_id draft_contract_file_old_id rep phone location location_url work_type ref_person staff time task priority delivery_date
			survey:json created_by_old_id created_at:ts updated_at:ts`),
		SQL: `SELECT p.id, ` + scope(projectLive("p")) + `, p.code, p.name,
			COALESCE((SELECT bk."customerId" FROM "Booking" bk WHERE bk.id = p."bookingId"), ` + customerByPhone(`p.phone`) + `),
			p."bookingId", p.stage, COALESCE(p."delegatedToEmployeeId", p."responsibleEmployeeId", p."createdByEmployeeId"), p."surveyorEmployeeId",
			COALESCE(cv.amount, CASE WHEN p.price ~ '^\s*[0-9][0-9,]*\s*$' THEN replace(btrim(p.price), ',', '')::numeric END), cv."setAt",
			` + fileRef(`p."signedContractPdfBase64"`, `'Project:' || p.id || ':signed'`) + `, ` + fileRef(`p."contractPdfBase64"`, `'Project:' || p.id || ':draft'`) + `,
			` + nz(`p.rep`) + `, ` + nz(`p.phone`) + `, ` + nz(`p.location`) + `, ` + nz(`p."locationUrl"`) + `, ` + nz(`p."workType"`) + `, ` + nz(`p."refPerson"`) + `,
			` + nz(`p.staff`) + `, ` + nz(`p.time`) + `, ` + nz(`p.task`) + `, ` + nz(`p.priority`) + `, ` + nz(`p."deliveryDate"`) + `, p.survey,
			p."createdByEmployeeId", p."createdAt", p."updatedAt"
			FROM "Project" p LEFT JOIN "ProjectContractValue" cv ON cv."projectId" = p.id ORDER BY p."createdAt", p.id`},

	{Num: 49, Entity: "project_payments", Title: "💵 دفعات المشاريع",
		Cols: cols(`old_id scope project_old_id amount:money paid_at:date method receipt_no note created_by_old_id verified_by_old_id verified_at:ts cancelled_at:ts cancel_reason`),
		SQL: `SELECT y.id, COALESCE((SELECT ` + scope(projectLive("p")) + ` FROM "Project" p WHERE p.id = y."projectId"), 'history'), y."projectId", y.amount, y."paidAt",
			y.method, ` + nz(`y."receiptNo"`) + `, ` + nz(`y.note`) + `, y."createdById", y."verifiedById", y."verifiedAt", y."cancelledAt", ` + nz(`y."cancelReason"`) + `
			FROM "ProjectPayment" y ORDER BY y."createdAt", y.id`},

	{Num: 50, Entity: "project_events", Title: "🧭 أحداث المشاريع",
		Cols: cols(`old_id scope project_old_id kind from_stage to_stage reason employee_old_id created_at:ts`),
		SQL: `SELECT 'ProjectStageLog:' || s.id, COALESCE((SELECT ` + scope(projectLive("p")) + ` FROM "Project" p WHERE p.id = s."projectId"), 'history'),
				s."projectId", 'STAGE', s."fromStage", s."toStage", NULL, NULL, s."createdAt" FROM "ProjectStageLog" s
			UNION ALL SELECT 'ProjectDelayReason:' || d.id, COALESCE((SELECT ` + scope(projectLive("p")) + ` FROM "Project" p WHERE p.id = d."projectId"), 'history'),
				d."projectId", 'DELAY', d.stage, NULL, d.reason, d."employeeId", d."createdAt" FROM "ProjectDelayReason" d`},

	{Num: 51, Entity: "expenses", Title: "🧾 المصاريف (أرشيف)",
		Cols: cols(`old_id employee_old_id amount:money description status booking_old_id created_at:ts details:json`),
		SQL: `SELECT x.id, x."employeeId", x.amount, ` + nz(`x.description`) + `, x.status::text, x."bookingId", x."createdAt",
			(SELECT jsonb_agg(jsonb_build_object('techSupplierId', p."techSupplierId", 'productName', p."productName", 'quantity', p.quantity, 'unitPrice', p."unitPrice")
				ORDER BY p."createdAt") FROM "ExpensePurchase" p WHERE p."expenseId" = x.id)
			FROM "Expense" x ORDER BY x."createdAt", x.id`},

	{Num: 52, Entity: "petty_boxes", Title: "🪙 الصندوق الدوّار",
		Cols: cols(`old_id name balance:money active:bool holder_old_id ceiling:money outstanding_with_employees:json`),
		// ceiling يبقى فاضي: القديم ما بيه سقف (المالك يكتبه — ما نخمّنه).
		SQL: `SELECT f.id, f.name, f.balance, f."isActive",
			(SELECT t."createdById" FROM "RevolvingFundTxn" t WHERE t."fundId" = f.id AND t.kind = 'TOPUP' ORDER BY t."createdAt" DESC, t.id DESC LIMIT 1),
			NULL::numeric,
			(SELECT jsonb_object_agg(o."employeeId", o.amount) FROM (
				SELECT t."employeeId", COALESCE(sum(CASE WHEN t.kind = 'DISBURSE' THEN t.amount ELSE 0 END), 0)
					- COALESCE(sum(CASE WHEN t.kind = 'SETTLEMENT' AND t.status = 'APPROVED' THEN t."spentAmount" + t."returnedAmount" ELSE 0 END), 0) AS amount
				FROM "RevolvingFundTxn" t WHERE t."fundId" = f.id AND t."employeeId" IS NOT NULL GROUP BY t."employeeId") o WHERE o.amount > 0)
			FROM "RevolvingFund" f ORDER BY f."createdAt", f.id`},

	{Num: 53, Entity: "petty_moves", Title: "🪙 حركات الدوّار (أرشيف)",
		Cols: cols(`old_id fund_old_id kind amount:money spent:money returned:money status receipt_file_old_id booking_old_id employee_old_id notes created_at:ts`),
		SQL: `SELECT id, "fundId", kind, amount, "spentAmount", "returnedAmount", status, ` + fileRef(`"receiptImage"`, `'RevolvingFundTxn:' || id`) + `,
			"bookingId", "employeeId", ` + nz(`notes`) + `, "createdAt" FROM "RevolvingFundTxn" ORDER BY "createdAt", id`},

	{Num: 54, Entity: "vouchers", Title: "🧾 سندات الصرف (أرشيف)",
		Cols: cols(`old_id number:int target_kind project_old_id booking_old_id external_name purpose amount:money paid_at:ts recipient_kind recipient_old_id note created_by_old_id created_at:ts cancelled_at:ts cancel_reason`),
		SQL: `SELECT id, number, "targetKind", "projectId", "bookingId", ` + nz(`"externalName"`) + `, purpose, amount, "paidAt", "recipientKind", "recipientEmployeeId",
			` + nz(`note`) + `, "createdById", "createdAt", "cancelledAt", ` + nz(`"cancelReason"`) + ` FROM "PaymentVoucher" ORDER BY number, id`},

	{Num: 55, Entity: "leave_balances", Title: "🏖️ أرصدة الإجازات",
		Cols: cols(`old_id employee_old_id year:int monthly_leaves:int approved_days:num pending_days:num`),
		SQL: `SELECT e.id || ':' || {YEAR}, e.id, {YEAR}, e."monthlyLeaves",
			COALESCE((SELECT sum(GREATEST(0, LEAST(l."endDate", {YEAR_END}) - GREATEST(l."startDate", {YEAR_START}) + 1)) FROM "LeaveRequest" l
				WHERE l."employeeId" = e.id AND l.status = 'APPROVED'), 0),
			COALESCE((SELECT sum(GREATEST(0, LEAST(l."endDate", {YEAR_END}) - GREATEST(l."startDate", {YEAR_START}) + 1)) FROM "LeaveRequest" l
				WHERE l."employeeId" = e.id AND l.status IN ('PENDING', 'PRELIMINARY')), 0)
			FROM "Employee" e ORDER BY e."createdAt", e.id`},

	{Num: 56, Entity: "leave_requests", Title: "🏖️ طلبات الإجازة",
		Cols: cols(`old_id scope employee_old_id kind start_date:date end_date:date reason route status decided_by_old_id decided_at:ts decision_note preliminary_by_old_id preliminary_at:ts created_at:ts`),
		SQL: `SELECT id, ` + scope(`(status IN ('PENDING', 'PRELIMINARY') OR (status = 'APPROVED' AND "endDate" >= {ATT_FROM}))`) + `, "employeeId", kind, "startDate", "endDate",
			` + nz(`reason`) + `, route, status, "decidedById", "decidedAt", ` + nz(`"decisionNote"`) + `, "preliminaryById", "preliminaryAt", "createdAt"
			FROM "LeaveRequest" ORDER BY "createdAt", id`},

	{Num: 57, Entity: "late_excuses", Title: "⏰ تبرير التأخير",
		Cols: cols(`old_id scope employee_old_id date:date minutes:int reason status decided_by_old_id decided_at:ts decision_note created_at:ts`),
		SQL: `SELECT id, ` + scope(`(date >= {EVAL_MONTH} AND date < {EVAL_NEXT})`) + `, "employeeId", date, minutes, reason, status, "decidedById", "decidedAt",
			` + nz(`"decisionNote"`) + `, "createdAt" FROM "LateExcuse" ORDER BY date, id`},

	{Num: 58, Entity: "attendance", Title: "🕘 الحضور (آخر ٣ أشهر)",
		Cols: cols(`old_id employee_old_id day:date check_in:ts check_out:ts approved_out:bool auto_reason`),
		// الأقدم من attendance_from ما يطلع (يبقى بقاعدة القديم للقراءة).
		SQL: `SELECT a.id, a."employeeId", ` + bd(`a."checkIn"`) + `, a."checkIn", a."checkOut", a."approvedOut",
			(SELECT string_agg(x.reason, ' | ' ORDER BY x."createdAt") FROM "AttendanceAuto" x WHERE x."attendanceId" = a.id)
			FROM "Attendance" a WHERE ` + bd(`a."checkIn"`) + ` >= {ATT_FROM} ORDER BY a."checkIn", a.id`},

	{Num: 59, Entity: "remote_sessions", Title: "🏠 ساعات العمل عن بعد",
		Cols: cols(`old_id scope employee_old_id work_date:date seconds:int source note created_at:ts closed_at:ts`),
		SQL: `SELECT id, ` + scope(`("workDate" >= {EVAL_MONTH} AND "workDate" < {EVAL_NEXT})`) + `, "employeeId", "workDate", seconds, source, ` + nz(`note`) + `,
			"createdAt", "closedAt" FROM "RemoteWorkEntry" ORDER BY "workDate", id`},

	{Num: 60, Entity: "complaints", Title: "📣 الشكاوي",
		Cols: cols(`old_id scope customer_old_id booking_old_id type description status assigned_to_old_id related_employee_old_id related_employee_name resolution notes
			contacted_at:ts contacted_by_old_id customer_rating:int no_answer_count:int next_call_at:ts created_by_old_id created_at:ts resolved_at:ts`),
		// (ل) 12-07 بروفة النقل: resolved_at — المحلولة بلا تدقيق (live) كانت تنزل «بالمتابعة» بالجديد لأن وقت الحل ما يطلع
		SQL: `SELECT id, ` + scope(`(status::text IN ('NEW', 'IN_PROGRESS') OR (status::text = 'RESOLVED' AND "auditVerdict" IS NULL))`) + `, "customerId", "bookingId", type,
			description, status::text, "assignedToEmployeeId", "relatedEmployeeId", ` + nz(`"relatedEmployeeName"`) + `, ` + nz(`resolution`) + `, ` + nz(`notes`) + `,
			"contactedAt", "contactedById", "customerRating", "noAnswerCount", "nextCallAt", "createdByEmployeeId", "createdAt", "resolvedAt"
			FROM "Complaint" ORDER BY "createdAt", id`},

	{Num: 61, Entity: "complaint_events", Title: "📣 أحداث الشكاوي",
		Cols: cols(`old_id scope complaint_old_id kind detail by_old_id by_name created_at:ts`),
		SQL: `SELECT e.id, COALESCE((SELECT ` + scope(`(c.status::text IN ('NEW', 'IN_PROGRESS') OR (c.status::text = 'RESOLVED' AND c."auditVerdict" IS NULL))`) + `
				FROM "Complaint" c WHERE c.id = e."complaintId"), 'history'),
			e."complaintId", e.kind, ` + nz(`e.detail`) + `, e."byEmployeeId", ` + nz(`e."byName"`) + `, e."createdAt"
			FROM "ComplaintEvent" e ORDER BY e."createdAt", e.id`},

	{Num: 62, Entity: "quality_followups", Title: "📞 متابعات الجودة",
		Cols: cols(`old_id scope booking_old_id customer_old_id status contact_notes contacted_by_old_id contacted_at:ts customer_rating:int crew_rating:int created_at:ts`),
		SQL: `SELECT q.id, CASE WHEN q.status = 'PENDING' AND EXISTS (SELECT 1 FROM "Booking" b WHERE b.id = q."bookingId" AND b.status::text = 'COMPLETED' AND ` + bookingLive("b") + `)
				THEN 'live' ELSE 'history' END,
			q."bookingId", q."customerId", q.status, ` + nz(`q."contactNotes"`) + `, q."contactedByEmployeeId", q."contactedAt", q."customerRating", q."crewRating", q."createdAt"
			FROM "QualityFollowUp" q ORDER BY q."createdAt", q.id`},

	{Num: 63, Entity: "maintenance_contracts", Title: "🔁 عقود الصيانة",
		Cols: cols(`old_id scope customer_old_id service_old_id interval_months:int next_visit_date:date address notes last_booking_old_id last_generated_at:ts last_error created_by_old_id created_at:ts`),
		SQL: `SELECT id, ` + scope(`active`) + `, "customerId", "serviceId", "intervalMonths", "nextVisitDate", ` + nz(`address`) + `, ` + nz(`notes`) + `,
			"lastBookingId", "lastGeneratedAt", ` + nz(`"lastError"`) + `, "createdById", "createdAt" FROM "MaintenanceContract" ORDER BY "createdAt", id`},

	{Num: 64, Entity: "eval_ratings", Title: "⭐ تقييمات الشهر",
		Cols: cols(`old_id scope subject_old_id rater_old_id booking_old_id stage score:int note review_status created_at:ts`),
		SQL: `SELECT 'CrewRating:' || id, ` + scope(bd(`"createdAt"`)+` >= {EVAL_MONTH} AND `+bd(`"createdAt"`)+` < {EVAL_NEXT}`) + `, "technicianId", "leaderId", "bookingId",
				'leader', score, ` + nz(`note`) + `, ` + nz(`"reviewStatus"`) + `, "createdAt" FROM "CrewRating"
			UNION ALL SELECT 'StaffRating:' || id, ` + scope(bd(`"createdAt"`)+` >= {EVAL_MONTH} AND `+bd(`"createdAt"`)+` < {EVAL_NEXT}`) + `, "rateeId", "raterId", NULLIF("bookingId", ''),
				stage, score, ` + nz(`note`) + `, NULL, "createdAt" FROM "StaffRating"`},

	{Num: 65, Entity: "eval_tasks", Title: "✅ المهام الإضافية",
		Cols: cols(`old_id scope title description assigned_to_old_id assigned_by_old_id due_at:ts status done_at:ts done_note cancel_reason priority estimated_minutes:int estimated_cost:money created_at:ts`),
		SQL: `SELECT id, ` + scope(`(status IN ('NEW', 'IN_PROGRESS') OR (`+bd(`"doneAt"`)+` >= {EVAL_MONTH} AND `+bd(`"doneAt"`)+` < {EVAL_NEXT}))`) + `, title, ` + nz(`description`) + `,
			"assignedToId", "assignedById", "dueAt", status, "doneAt", ` + nz(`"doneNote"`) + `, ` + nz(`"cancelReason"`) + `, priority, "estimatedMinutes", "estimatedCost", "createdAt"
			FROM "ExtraTask" ORDER BY "createdAt", id`},

	{Num: 66, Entity: "eval_reports", Title: "🗓️ التقارير اليومية",
		Cols: cols(`old_id scope employee_old_id day:date body late:bool created_at:ts`),
		SQL:  `SELECT id, ` + scope(`(day >= {EVAL_MONTH} AND day < {EVAL_NEXT})`) + `, "employeeId", day, body, late, "createdAt" FROM "DailyWorkReport" ORDER BY day, id`},

	{Num: 67, Entity: "it_assets", Title: "🖥️ أصول IT",
		Cols: cols(`old_id name kind status brand model serial_number ip_address location assigned_employee_old_id purchase_date:date warranty_until:date notes created_by_old_id created_at:ts asset_old_id cost:money`),
		// سجل الأصل (ItAssetLog) بنفس الملف: asset_old_id = الأصل، kind = نوع الحركة، notes = الملاحظة.
		SQL: `SELECT id, name, kind, status, ` + nz(`brand`) + `, ` + nz(`model`) + `, ` + nz(`"serialNumber"`) + `, ` + nz(`"ipAddress"`) + `, ` + nz(`location`) + `,
				"assignedEmployeeId", "purchaseDate", "warrantyUntil", ` + nz(`notes`) + `, "createdById", "createdAt", NULL, NULL::float8 FROM "ItAsset"
			UNION ALL SELECT 'ItAssetLog:' || id, NULL, kind, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, note, "employeeId", "createdAt", "assetId", cost
				FROM "ItAssetLog"`},

	{Num: 68, Entity: "repair_tickets", Title: "🔧 صيانة الأجهزة",
		Cols: cols(`old_id scope customer_old_id device_type_name problem device_serial appointment_date:ts received_at:ts delivered_at:ts invoice_number employee_old_id created_at:ts`),
		SQL: `SELECT id, ` + scope(`"deliveredAt" IS NULL`) + `, "customerId", "deviceTypeName", problem, ` + nz(`"deviceSerial"`) + `, "appointmentDate", "receivedAt",
			"deliveredAt", ` + nz(`"invoiceNumber"`) + `, "employeeId", "createdAt" FROM "DeviceMaintenanceTicket" ORDER BY "createdAt", id`},
}

// SpecByName ملف بالاسم (مع أو بلا .csv).
func specByName(name string) (fileSpec, bool) {
	name = strings.TrimSuffix(name, ".csv")
	for _, s := range specs {
		if strings.TrimSuffix(s.Name(), ".csv") == name {
			return s, true
		}
	}
	return fileSpec{}, false
}
