package service

import (
	"fmt"
	"staffmange-api/internal/model"
	"staffmange-api/internal/repository"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

// ═══ 🔐 أدوات ماتركس حسب صلاحيات الموظف (دازاي 10-29) ═══
// «اريد اخلي بعض الموظفين يراسلون ماتركس… الصلاحيات تكون مقسمة بصورة صحيحة».
// صلاحية agent_matrix تفتح المحادثة، وكل أداة تنفتح بس إذا عنده صلاحية مجالها —
// الكود يضمن هذا مو البرومبت. المالك والمدير ياخذون الكل. أداة مو بالخريطة = ممنوعة.

var matrixToolAccess = map[string][]string{
	// للكل (ويا agent_matrix)
	"system_guide": nil, "lookup_code": nil, "booking_check": nil, "suggest_improvement": nil, "system_changelog": nil, "report_gap": nil, "my_performance": nil, "propose_lesson": nil, "my_stats": nil, "raise_manager_request": nil,
	// (ع 12-17) «متابعة المهام» — مهامه هو والي وجّهها هو بس
	"my_tasks": nil,
	// الهيكل الجديد ولائحة العمل (10-30) — للكل؛ unit_status (تفاصيل الإدارات) للمالك والمدير بس
	"org_structure": nil, "regulations": nil,
	// الحجوزات والميدان
	"late_bookings":    {"view_bookings", "coordinator", "crew_management", "monitoring", "mon_field", "mon_attendance"},
	"field_timing":     {"view_bookings", "coordinator", "crew_management", "monitoring", "mon_field"},
	"late_paperwork":   {"monitoring", "mon_reports", "auditing", "finance", "leader_invoices_view", "coordinator"},
	"attendance_today": {"monitoring", "mon_attendance", "staff_management", "coordinator"},
	// الزبائن والجودة
	"customer_profile": {"manage_customers", "quality_control", "complaints"},
	// المشاريع والمشتريات
	"project_delays":    {"project_management", "my_projects"},
	"procurement_watch": {"procurement", "inventory", "inventory_follow"},
	"fleet_logs_day":    {"vehicle_management", "vehicle_admin", "inventory", "inventory_follow", "procurement"},
	// الفلوس
	"money_month": {"finance", "finance_audit", "auditing"}, "invoices_status": {"finance", "finance_audit", "auditing", "leader_invoices_view"},
	"revenue_by_responsible": {"finance", "finance_audit", "auditing"}, "service_economics": {"finance", "finance_audit"},
	// الموظفين وتقييمهم
	"staff_scores": {"monitoring", "mon_staff", "staff_management", "kpi_management"}, "employee_profile": {"monitoring", "mon_staff", "staff_management"},
	"employee_dossier":   {"monitoring", "mon_staff", "staff_management"},
	"training_study":     {"monitoring", "mon_staff", "staff_management"},
	"daily_report_match": {"monitoring", "mon_staff", "staff_management"},
	"employee_signals":   {"monitoring", "mon_staff", "staff_management"}, "team_performance": {"monitoring", "mon_staff", "staff_management", "kpi_management"},
	// (ل) 11-10 نماذج عروض الأسعار — بصلاحيات العروض نفسها
	"quotation_template_save": {QuotationPermCreate, QuotationPermEditOwn, QuotationPermManageAll, "quotation_system"},
	"quotation_template_list": {QuotationPermCreate, QuotationPermEditOwn, QuotationPermManageAll, "quotation_system"},
	"quotation_from_template": {QuotationPermCreate, QuotationPermEditOwn, QuotationPermManageAll, "quotation_system"},
	// (ع/ل) 12-15 ماتركس يسوي عروض الأسعار — الأسعار والمسودة والكتالوج بصلاحية الإنشاء فما فوق،
	// والبروفايل والتعديل وعروضي بس لـ«عروضي» و«كل العروض» (الإنشاء فقط ما يشوف عروض سابقة).
	"price_lookup":      {QuotationPermCreate, QuotationPermEditOwn, QuotationPermManageAll, "quotation_system"},
	"catalog_products":  {QuotationPermCreate, QuotationPermEditOwn, QuotationPermManageAll, "quotation_system"},
	"quotation_draft":   {QuotationPermCreate, QuotationPermEditOwn, QuotationPermManageAll, "quotation_system"},
	"quotation_profile": {QuotationPermEditOwn, QuotationPermManageAll, "quotation_system"},
	"quotation_edit":    {QuotationPermEditOwn, QuotationPermManageAll, "quotation_system"},
	"my_quotations":     {QuotationPermEditOwn, QuotationPermManageAll, "quotation_system"},
	// (ع) 12-17 ماتركس يسوي إجراءات: حجز/تنسيق بصلاحية التنسيق، والمهام والتوجيه بصلاحية توجيه المهام
	// (ومحصورة بنطاق التوجيه بالخدمة). الفحص الحقيقي بالكود (actionTools) — هاي بس تخلّي الأداة تظهر.
	"booking_schedule":    {"coordinator", "crew_management"},
	"booking_assign_crew": {"coordinator", "crew_management"},
	"booking_coordinate":  {"coordinator", "crew_management"},
	"assignable_people":   {actionTaskPerm},
	"assign_task":         {actionTaskPerm},
	"send_directive":      {actionTaskPerm},
	// (دازاي 12-16) 🧮 المعادلات — مفتاحا مالك يمنحهن للشخص. الأدوات نفسها تنبني بس لمن يستحقها
	// (FormulaService.chatTools)، حتى مدير النظام ما ياخذ formula_propose بلا «كتابة المعادلات».
	"formula_modules": {model.PermFormulasWrite, model.PermFormulasApprove},
	"formula_fields":  {model.PermFormulasWrite, model.PermFormulasApprove},
	"formula_try":     {model.PermFormulasWrite, model.PermFormulasApprove},
	"formula_propose": {model.PermFormulasWrite},
	// (ع 12-17) 📐 ماتركس يرسم — وحدة التصميم والمعرض والمشاريع، أو صلاحية «ماتركس يرسم»
	"draw_electrical": drawingPerms, "draw_floor_plan": drawingPerms, "draw_network": drawingPerms, "concept_render": drawingPerms,
	// (ع 12-18) 🌐 يفتح الروابط الي يدزها الموظف — بصلاحية «ماتركس يزور الروابط» (والمالك والمدير دايماً)
	linkToolName: {model.PermMatrixWebLinks},
	// query_data / describe_data: مو بالخريطة = للمالك والمدير بس
}

// MatrixToolFilter يرجّع فلتر أدوات لموظف؛ nil للمالك والمدير (كلشي).
func MatrixToolFilter(role string, perms []string) func(string) bool {
	if model.IsAdminRole(role) {
		return nil
	}
	has := map[string]bool{}
	for _, p := range perms {
		has[p] = true
	}
	return func(name string) bool {
		need, ok := matrixToolAccess[name]
		if !ok {
			return false
		}
		if len(need) == 0 {
			return true
		}
		for _, p := range need {
			if has[p] {
				return true
			}
		}
		return false
	}
}

// MatrixSelfTools أدوات تخص المستخدم نفسه (my_stats).
func MatrixSelfTools(db *sqlx.DB, userID string) []agentTool {
	return []agentTool{{Name: "my_stats",
		Desc: "أرقامك إنت (الي يحاچيك): حضورك وتأخيرك وإنجازك آخر ١٤ يوم مقابل الي قبلها. لأي سؤال «شلون شغلي/أدائي/حضوري».",
		Run: func(map[string]any, *nameMask) (string, error) {
			rows, err := EmployeeMetrics(db, userID)
			if err != nil {
				return "", err
			}
			if len(rows) == 0 {
				return "ماكو أرقام إلك (أو حسابك مو موظف ميداني).", nil
			}
			m := rows[0]
			return fmt.Sprintf("%s\nإجازة %d يوم، وأطول دوام متواصل %d يوم.", metricsLine(m), m.Leave, m.Streak), nil
		}}}
}

// myTasksTool (ع 12-17) بطاقة «متابعة المهام»: ماتركس ما چان عنده عين على المهام نفسها —
// يسأله الموظف «شنو باقي علي؟» فيجاوب من الدوام بس. هسه: مهامه المفتوحة (الموجّهة إله)،
// والي هو وجّهها لغيره وبعدها مفتوحة. قراءة بس، ومحصورة بيه هو (الأسماء تنخفي بالحلقة).
func myTasksTool(db *sqlx.DB, userID string) agentTool {
	return agentTool{Name: "my_tasks",
		Desc: "مهامك إنت (الي يحاچيك): المهام الموجّهة إلك والمفتوحة (جديدة أو قيد التنفيذ) بموعدها وأولويتها وإذا متأخرة، والمهام الي إنت وجّهتها لغيرك وبعدها مفتوحة. لأي سؤال «شنو باقي علي / مهامي / شنو وجّهت».",
		Run: func(map[string]any, *nameMask) (string, error) {
			type row struct {
				Title    string     `db:"title"`
				Who      *string    `db:"who"`
				Status   string     `db:"status"`
				Priority *string    `db:"priority"`
				Due      *time.Time `db:"dueAt"`
			}
			mine, sent := []row{}, []row{}
			if err := db.Select(&mine, `SELECT title, NULL::text AS who, status, priority, "dueAt" FROM "ExtraTask"
				WHERE "assignedToId" = $1 AND status IN ('NEW','IN_PROGRESS') ORDER BY "dueAt" NULLS LAST, "createdAt" LIMIT 20`, userID); err != nil {
				return "", err
			}
			if err := db.Select(&sent, `SELECT t.title, e.name AS who, t.status, t.priority, t."dueAt" FROM "ExtraTask" t
				LEFT JOIN "Employee" e ON e.id = t."assignedToId"
				WHERE t."assignedById" = $1 AND t."assignedToId" IS DISTINCT FROM $1 AND t.status IN ('NEW','IN_PROGRESS')
				ORDER BY t."dueAt" NULLS LAST, t."createdAt" LIMIT 20`, userID); err != nil {
				return "", err
			}
			now := time.Now()
			line := func(r row) string {
				st := "جديدة"
				if r.Status == "IN_PROGRESS" {
					st = "قيد التنفيذ"
				}
				out := "- «" + r.Title + "»"
				if r.Who != nil && *r.Who != "" {
					out += " ← " + *r.Who
				}
				out += " — " + st
				if r.Priority != nil && *r.Priority != "" && *r.Priority != "NORMAL" {
					out += "، أولوية " + *r.Priority
				}
				if r.Due != nil {
					out += "، موعدها " + r.Due.In(baghdad).Format("2006-01-02")
					if d := int(now.Sub(*r.Due).Hours() / 24); now.After(*r.Due) {
						out += fmt.Sprintf(" (متأخرة %d يوم)", d)
					}
				}
				return out
			}
			var b strings.Builder
			fmt.Fprintf(&b, "مهامي المفتوحة: %d\n", len(mine))
			for _, r := range mine {
				b.WriteString(line(r) + "\n")
			}
			if len(sent) > 0 {
				fmt.Fprintf(&b, "مهام وجّهتها لغيري وبعدها مفتوحة: %d\n", len(sent))
				for _, r := range sent {
					b.WriteString(line(r) + "\n")
				}
			}
			return strings.TrimSpace(b.String()), nil
		}}
}

// raiseManagerRequestTool (ع) 11-04: ماتركس يرفع طلب للمدير باسم الي يحاچيه —
// كتابة وحيدة ومحصورة: طلب يسجّل باسمه هو، والمدير يقرر. ما يلمس أي بيانات ثانية.
func raiseManagerRequestTool(db *sqlx.DB, userID string) agentTool {
	return agentTool{Name: "raise_manager_request",
		Desc: "يرفع طلب أو مهمة للمدير باسم الموظف الي يحاچيك (يوصل للمدير والمالك كإشعار، ويبقى مسجّل لحد ما ينحسم). استعملها **بس** لما الموظف يطلب صراحة يرفع شي للمدير، وأكّد وياه العنوان والتفاصيل قبل. attach_inventory=true يرفق أرقام المخازن الحقيقية (طلبات معلّقة، نواقص جرد، سيارات، صيانة).",
		Props: map[string]any{
			"title":            map[string]any{"type": "string", "description": "عنوان قصير"},
			"details":          map[string]any{"type": "string", "description": "شنو المطلوب بالضبط"},
			"priority":         map[string]any{"type": "string", "enum": []string{"NORMAL", "HIGH", "URGENT"}},
			"attach_inventory": map[string]any{"type": "boolean"},
		},
		Req: []string{"title", "details"},
		Run: func(in map[string]any, _ *nameMask) (string, error) {
			s := func(k string) string { v, _ := in[k].(string); return v }
			ctx := ""
			if b, _ := in["attach_inventory"].(bool); b {
				ctx = repository.InventoryContext(db)
			}
			if _, err := repository.NewManagerRequestRepository(db, repository.NewNotificationRepository(db)).
				Create(userID, s("title"), s("details"), s("priority"), ctx, "MATRIX"); err != nil {
				return "", err
			}
			return "انرفع الطلب للمدير وانبعثله إشعار. الموظف يتابعه من «طلباتي للمدير» بشاشة المخازن، ويوصله إشعار لما ينحسم.", nil
		}}
}

// StaffTools أدوات خاصة بهالمستخدم: أرقامه هو، وللموظف قراءة بيانات مجاله.
func (a *MatrixAgent) StaffTools(db *sqlx.DB, userID string, top bool, perms []string) []agentTool {
	out := append(MatrixSelfTools(db, userID), myTasksTool(db, userID), raiseManagerRequestTool(db, userID), fleetLogsTool(db))
	out = append(out, quotationTemplateTools(db, userID, "")...)
	out = append(out, quotationBuildTools(db, userID, "")...)
	out = append(out, a.actionTools(userID, top, perms)...)
	if a.formulaTools != nil {
		out = append(out, a.formulaTools(userID, top)...)
	}
	if a.drawingTools != nil {
		out = append(out, a.drawingTools(userID, top, perms)...)
	}
	if !top {
		out = append(out, a.ScopedDataTools(MatrixDataScope(perms))...)
	}
	return out
}
