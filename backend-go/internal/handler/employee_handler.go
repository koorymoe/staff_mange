package handler

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"staffmange-api/internal/middleware"
	"staffmange-api/internal/model"
	"staffmange-api/internal/repository"
	"staffmange-api/internal/service"
)

// canSeeSalaries يحدد مين يشوف رواتب باقي الموظفين — الرواتب بيانات حساسة، مو كل
// موظف مسجل دخول يحتاج يشوفها لبقية الكادر.
func canSeeSalaries(role string) bool {
	switch role {
	// OWNER كان ناقص هنا — المالك ما كان يشوف رواتب كادره إطلاقاً
	case "OWNER", "ADMIN", "HR_COORDINATOR", "MONITOR", "FINANCE":
		return true
	default:
		return false
	}
}

type EmployeeHandler struct {
	service *service.EmployeeService
	notif   *repository.NotificationRepository
}

// SetNotifications (ع) 11-08: رقابة على تغيير بيانات الدخول.
func (h *EmployeeHandler) SetNotifications(n *repository.NotificationRepository) { h.notif = n }

func NewEmployeeHandler(s *service.EmployeeService) *EmployeeHandler {
	return &EmployeeHandler{service: s}
}

// GET /api/v1/employees
func (h *EmployeeHandler) List(w http.ResponseWriter, r *http.Request) {
	employees, err := h.service.List()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب قائمة الموظفين")
		return
	}
	// نبني نسخة مقيّدة حسب دور الطالب — الحقول الي ما تخصه تنشال من الـJSON
	// بالكامل، مو تنرجع null (شوف employee_view.go)
	WriteJSON(w, http.StatusOK, ViewEmployees(employees, middleware.EffectiveRole(r), middleware.EmployeeIDFromContext(r)))
}

// GET /api/v1/employees/archived — الأدمن/المالك فقط، يشوفون الموظفين المؤرشفين والمحذوفين
func (h *EmployeeHandler) ListArchived(w http.ResponseWriter, r *http.Request) {
	employees, err := h.service.ListArchived()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب الموظفين المؤرشفين")
		return
	}
	WriteJSON(w, http.StatusOK, employees)
}

// GET /api/v1/employees/{id}
func (h *EmployeeHandler) Get(w http.ResponseWriter, r *http.Request) {
	id := extractID(r.URL.Path, "/api/employees/")
	employee, err := h.service.Get(id)
	if errors.Is(err, sql.ErrNoRows) {
		WriteError(w, http.StatusNotFound, "الموظف غير موجود")
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب بيانات الموظف")
		return
	}
	WriteJSON(w, http.StatusOK, ViewEmployee(employee, middleware.EffectiveRole(r), middleware.EmployeeIDFromContext(r)))
}

// (إنشاء الموظف انتقل لـEmployeeAdminHandler.Create — المالك أو صلاحية employee_create.)

// PUT /api/v1/employees/{id}
// PUT /api/employees/{id}/identity — {name?, role?}
//
// صلاحية «تعديل اسم الموظف ودوره» (edit_employee_identity): (ع) يريد
// ينطيها لموظف بدون ما يصير مدير نظام. ⚠️ الي عنده الصلاحية بس (مو
// مدير) ما يلمس حسابات المدير/المالك، وما يمنح دور مدير أو مالك،
// وما يغيّر دوره هو — وإلا الصلاحية تصير طريق للترقية الذاتية.
func (h *EmployeeHandler) UpdateIdentity(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Name *string `json:"name"`
		Role *string `json:"role"`
	}
	if err := DecodeJSON(r, &body); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات الطلب غير صحيحة")
		return
	}
	if body.Name != nil {
		n := strings.TrimSpace(*body.Name)
		if n == "" {
			WriteError(w, http.StatusBadRequest, "الاسم ما يكون فارغ")
			return
		}
		body.Name = &n
	}
	role := middleware.RoleFromContext(r)
	if role != "ADMIN" && role != "OWNER" {
		target, err := h.service.Get(id)
		if err != nil || target == nil {
			WriteError(w, http.StatusNotFound, "الموظف غير موجود")
			return
		}
		if model.IsAdminRole(target.Role) {
			WriteError(w, http.StatusNotFound, "لا يعدّل حساب المدير والمالك إلا المدير")
			return
		}
		// (ع) 10-11: نفس نطاق الأدوار الي يحدده المالك للمفوَّض
		if !roleInAdminScope(r, target.Role) || (body.Role != nil && !roleInAdminScope(r, *body.Role)) {
			WriteError(w, http.StatusNotFound, "غير مسموح لك بتعديل هذا الدور — يحدد المالك الأدوار التي تعدّلها")
			return
		}
		if body.Role != nil {
			if model.IsAdminRole(*body.Role) {
				WriteError(w, http.StatusNotFound, "منح دور المدير أو المالك للمدير فقط")
				return
			}
			if id == middleware.EmployeeIDFromContext(r) {
				WriteError(w, http.StatusNotFound, "لا يمكنك تغيير دورك أنت")
				return
			}
		}
	}
	employee, err := h.service.Update(id, model.UpdateEmployeeRequest{Name: body.Name, Role: body.Role})
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeEmployeeFor(w, r, employee)
}

// PUT /api/employees/{id}/profile — حقول الملف بس لصاحب صلاحية «تعديل
// ملف الموظف». 🔴 چانت الشاشة تعرض الحقول وتحفظها على مسار المدير،
// فكل حفظ ينرفض وينحسب مخالفة — وخمس مخالفات تقفل حساب الموظف.
// ⚠️ قائمة بيضاء: الاسم والدور وبيانات الدخول والحالة والصورة ما تمر.
func (h *EmployeeHandler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	var req model.UpdateEmployeeRequest
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات الطلب غير صحيحة")
		return
	}
	req.Name, req.Role, req.Status, req.Username, req.Password, req.PhotoURL, req.SecondaryRoles = nil, nil, nil, nil, nil, nil, nil
	id := r.PathValue("id")
	if why := selfPerkEdit(r, id, &req); why != "" {
		WriteError(w, http.StatusNotFound, why)
		return
	}
	if role := middleware.RoleFromContext(r); role != "ADMIN" && role != "OWNER" {
		if target, err := h.service.Get(id); err != nil || target == nil {
			WriteError(w, http.StatusNotFound, "الموظف غير موجود")
			return
		} else if model.IsAdminRole(target.Role) {
			WriteError(w, http.StatusNotFound, "لا يعدّل ملف المدير والمالك إلا المدير")
			return
		}
	}
	employee, err := h.service.Update(id, req)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeEmployeeFor(w, r, employee)
}

func (h *EmployeeHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := extractID(r.URL.Path, "/api/employees/")

	var req model.UpdateEmployeeRequest
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات الطلب غير صحيحة")
		return
	}

	// بيانات الدخول = فتح حساب بشكل ثاني.
	//
	// المالك طلب إن فتح الحسابات إله وحده، ومنع POST /api/employees
	// لحاله ما يسدّ الباب: مدير النظام يكدر يحط اسم مستخدم وباسورد على
	// **أي** حساب موجود ويدخل بيه — يعني يستولي على حساب المالك نفسه.
	// لهذا نفس القيد على تغيير اسم المستخدم أو الباسورد من هذا المسار.
	//
	// بقية الحقول (الراتب، الدور، المهارات...) تبقى لمدير النظام مثل
	// ما كانت — القيد على بيانات الدخول بس.
	// (ع) 11-08: «مدير النظام تقريباً نفس شغل المالك… خليها لكل موظف عدا المالك» —
	// يغيّر يوزر وباسورد أي موظف، حتى مدير نظام ثاني (قرار المالك نصاً). بس **مو**
	// حساب المالك: هذا الي يمنع الاستيلاء على النظام.
	if req.Username != nil || req.Password != nil {
		role, _ := r.Context().Value(middleware.ContextRole).(string)
		allowed := role == "OWNER"
		if role == "ADMIN" {
			if target, err := h.service.Get(id); err == nil && target != nil && target.Role != "OWNER" {
				allowed = true
			}
		}
		if !allowed {
			WriteError(w, http.StatusNotFound, "تغيير بيانات دخول المالك للمالك وحده")
			return
		}
	}

	// ⚠️ نفس نمط بيانات الدخول أعلاه بالضبط: صاحب النظام قرر إن صورة
	// الموظف يحطّها المالك بس — لا ADMIN. والواجهة تخفي زر الرفع عن
	// ADMIN أصلاً، بس المنع الحقيقي هنا لأن إخفاء الزر لحاله ما يمنع
	// نداءً مباشراً بيد أي حساب ADMIN.
	if req.PhotoURL != nil {
		if role, _ := r.Context().Value(middleware.ContextRole).(string); role != "OWNER" {
			WriteError(w, http.StatusNotFound, "تغيير صورة الموظف للمالك وحده")
			return
		}
	}

	employee, err := h.service.Update(id, req)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	// (ع) 11-08: رقابة — مدير النظام صار يغيّر بيانات الدخول، فالموظف نفسه والمالك
	// يدرون فوراً (الموظف يكتشف لو أحد غيّرها بلا علمه).
	if (req.Username != nil || req.Password != nil) && h.notif != nil {
		if actor, _ := r.Context().Value(middleware.ContextRole).(string); actor != "OWNER" {
			by := "مدير النظام"
			if who, err := h.service.Get(middleware.EmployeeIDFromContext(r)); err == nil && who != nil {
				by = who.Name
			}
			what := "كلمة المرور"
			if req.Username != nil && req.Password != nil {
				what = "اسم المستخدم وكلمة المرور"
			} else if req.Username != nil {
				what = "اسم المستخدم"
			}
			_ = h.notif.Create(id, "CREDENTIALS_CHANGED", "🔑 "+what+" الخاصة بك تغيّرت من "+by+". إذا لم تطلبها أنت، فبلّغ المالك فوراً.")
			_ = h.notif.CreateForRole("OWNER", "CREDENTIALS_CHANGED", "🔑 "+by+" غيّر "+what+" للموظف "+employee.Name+".")
		}
	}
	WriteJSON(w, http.StatusOK, employee)
}

func extractID(path, prefix string) string {
	return strings.TrimSuffix(strings.TrimPrefix(path, prefix), "/")
}

// GET /api/v1/employees/supervisors
func (h *EmployeeHandler) Supervisors(w http.ResponseWriter, r *http.Request) {
	employees, err := h.service.Supervisors()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب المشرفين")
		return
	}
	// (11-10) چان يرجّع الموظفين خام — راتب وتلفون ويوزر كل المشرفين لأي موظف مسجّل.
	WriteJSON(w, http.StatusOK, ViewEmployees(employees, middleware.EffectiveRole(r), middleware.EmployeeIDFromContext(r)))
}

// GET /api/v1/employees/match?serviceId=
func (h *EmployeeHandler) Match(w http.ResponseWriter, r *http.Request) {
	employees, err := h.service.Match(r.URL.Query().Get("serviceId"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	// (فحص 11-06) چان يرجّع الموظفين خام — الراتب والتلفون لأي موظف. نفس فلتر /employees.
	WriteJSON(w, http.StatusOK, ViewEmployees(employees, middleware.EffectiveRole(r), middleware.EmployeeIDFromContext(r)))
}

// PUT /api/v1/employees/{id}/skills
func (h *EmployeeHandler) SetSkills(w http.ResponseWriter, r *http.Request) {
	var req model.SetEmployeeSkillsRequest
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات الطلب غير صحيحة")
		return
	}
	employee, err := h.service.SetSkills(r.PathValue("id"), req)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeEmployeeFor(w, r, employee)
}

// LinkHistoricalRecords يربط سجلات تاريخية (حجوزات/شكاوى مستوردة بالاسم) بحساب موظف
// حالي بنفس الاسم — للموظفين القدامى الي رجعوا للشركة وصار عندهم حساب من جديد.
func (h *EmployeeHandler) LinkHistoricalRecords(w http.ResponseWriter, r *http.Request) {
	bookingsLinked, complaintsLinked, err := h.service.LinkHistoricalRecords(r.PathValue("id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, map[string]int{
		"bookingsLinked":   bookingsLinked,
		"complaintsLinked": complaintsLinked,
	})
}

// writeEmployeeFor (11-10): رد التعديل للأدمن كامل مثل قبل (شاشة الموظفين تحتاجه)،
// ولغيره (صلاحية تعديل مفوّضة) بنفس فلتر ViewEmployee — چان المفوَّض يشوف راتب
// وتلفون ويوزر الزميل بمجرد ما يعدّل اسمه أو مهاراته.
func writeEmployeeFor(w http.ResponseWriter, r *http.Request, e *model.Employee) {
	role := middleware.EffectiveRole(r)
	if model.IsAdminRole(role) {
		WriteJSON(w, http.StatusOK, e)
		return
	}
	WriteJSON(w, http.StatusOK, ViewEmployee(e, role, middleware.EmployeeIDFromContext(r)))
}

// selfPerkEdit (11-10): غير الأدمن ما يعدّل بنفسه على راتبه أو ليدريته أو مستواه أو إجازاته أو نهاية عقده.
// چان صاحب «تعديل ملف الموظف» (HR والمراقب افتراضياً) أو «تعديل كل البيانات» يرفع راتبه لحاله،
// أو يأشّر نفسه ليدر فتنفتح إله مسارات الليدر. نفس قاعدة «ما يرقّي نفسه» الي بالكود.
func selfPerkEdit(r *http.Request, id string, req *model.UpdateEmployeeRequest) string {
	if model.IsAdminRole(middleware.RoleFromContext(r)) || id != middleware.EmployeeIDFromContext(r) {
		return ""
	}
	if req.Salary != nil || req.IsLeader != nil || req.JobLevel != nil || req.MonthlyLeaves != nil || req.ContractEndDate != nil {
		return "راتبك وقيادتك ومستواك وإجازاتك وعقدك يعدّلها غيرك — لا أنت"
	}
	return ""
}
