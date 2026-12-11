package service

import (
	"errors"
	"fmt"
	"log"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"staffmange-api/internal/errlog"
	"staffmange-api/internal/model"
	"staffmange-api/internal/repository"
)

type EmployeeService struct {
	repo          *repository.EmployeeRepository
	inventoryRepo *repository.InventoryRepository
}

func NewEmployeeService(repo *repository.EmployeeRepository) *EmployeeService {
	return &EmployeeService{repo: repo}
}

// SetInventoryRepository يربط مستودع المخزون بعد الإنشاء (تجنباً لتغيير كل نقاط
// استدعاء NewEmployeeService الحالية) — يُستخدم فقط لتطبيق العدة القياسية
// (PersonalToolTemplateItem) تلقائياً على أي موظف جديد وقت الإنشاء.
func (s *EmployeeService) SetInventoryRepository(inventoryRepo *repository.InventoryRepository) {
	s.inventoryRepo = inventoryRepo
}

func (s *EmployeeService) List() ([]model.Employee, error) {
	return s.repo.List()
}

func (s *EmployeeService) ListArchived() ([]model.Employee, error) {
	return s.repo.ListArchived()
}

func (s *EmployeeService) Get(id string) (*model.Employee, error) {
	return s.repo.FindByID(id)
}

// ValidSalary (ع) 11-08: الراتب الشهري بالدينار كامل — 500 يعني 500,000 انكتب بالآلاف.
// ماكو راتب شهري أقل من ١٠,٠٠٠ دينار، فنرفضه برسالة واضحة بدل ما يخرب المطابقة والحسابات.
func ValidSalary(v *float64) error {
	if v != nil && *v > 0 && *v < 10000 {
		return fmt.Errorf("اكتب الراتب بالدينار كاملاً — مثلاً %s لا %s",
			strconv.FormatFloat(*v*1000, 'f', 0, 64), strconv.FormatFloat(*v, 'f', -1, 64))
	}
	return nil
}

func (s *EmployeeService) Create(req model.CreateEmployeeRequest) (*model.Employee, error) {
	if err := ValidSalary(req.Salary); err != nil {
		return nil, err
	}
	if req.Name == "" {
		return nil, errors.New("الاسم مطلوب")
	}

	role := "TECHNICIAN"
	if req.Role != nil && *req.Role != "" {
		role = *req.Role
	}
	if role == "OWNER" {
		return nil, errors.New("دور المالك محجوز لحساب واحد بس، ما ينمنح من الواجهة")
	}
	shift := "MORNING"
	if req.Shift != nil && *req.Shift != "" {
		shift = *req.Shift
	}

	// division: "ENGINEERING" (افتراضي، الكادر الحالي) أو "DECOR" (الكادر الجديد) —
	// أول سؤال بفورم إضافة موظف بالواجهة. أي قيمة ثانية غير الاثنتين مرفوضة صراحة
	// حتى ما ينزرع صف بقيمة غلط بالغلط.
	division := model.DivisionEngineering
	if req.Division != nil && *req.Division != "" {
		division = *req.Division
	}
	if division != model.DivisionEngineering && division != model.DivisionDecor {
		return nil, errors.New("الشعبة يجب أن تكون شعبة هندسية أو ديكور")
	}
	// موظفو شعبة الديكور يُمنحون دائماً دور TECHNICIAN العادي (نفس دور الفنيين
	// الحاليين) بغض النظر عن أي دور آخر يُرسل بالطلب — هذا يعيد استخدام 100%
	// من منطق الصلاحيات/التوجيه الحالي بدل بناء نموذج صلاحيات موازٍ، وصلاحيات
	// TECHNICIAN الافتراضية أصلاً محدودة جداً (RoleDefaultPermissions["TECHNICIAN"]
	// = "expenses" بس)، فيتحقق شرط "صفر صلاحيات تقريباً" مباشرة بدون كود إضافي.
	if division == model.DivisionDecor {
		role = "TECHNICIAN"
	}

	// (دازاي 10-26) اليوزر ما يتكرر — حتى «Ali» و«ali » ينحسبون نفس اليوزر.
	if req.Username != nil {
		u := strings.TrimSpace(*req.Username)
		req.Username = &u
		if u != "" {
			if owner := s.repo.UsernameOwner(u, ""); owner != "" {
				return nil, fmt.Errorf("اسم المستخدم «%s» مستعمل لـ%s — اختار يوزر ثاني", u, owner)
			}
		}
	}

	employee := &model.Employee{
		ID:          uuid.NewString(),
		Name:        req.Name,
		Certificate: req.Certificate,
		Position:    req.Position,
		Phone:       req.Phone,
		Username:    req.Username,
		JobTitle:    req.JobTitle,
		Salary:      req.Salary,
		Shift:       &shift,
		ShiftStart:  req.ShiftStart,
		ShiftEnd:    req.ShiftEnd,
		Role:        role,
		Division:    division,
		// 🔴 التعقيم **بالخادم**: يشيل المجهول والمكرَّر والدور الأساسي
		// نفسه، و**يمنع OWNER وADMIN** — قيد الواجهة وحده يُتخطّى بطلب
		// مباشر على المسار.
		SecondaryRoles: model.SanitizeSecondaryRoles(role, req.SecondaryRoles),
		Skills:         []model.EmployeeSkillDetail{},
	}

	if req.Password != nil && *req.Password != "" {
		hashed, err := HashPassword(*req.Password)
		if err != nil {
			return nil, err
		}
		employee.Password = &hashed
	}

	if err := s.repo.Create(employee); err != nil {
		return nil, err
	}
	// (دازاي 12-11) بنود «أنا» الافتراضية لدوره — بلاها قائمته تطلع فاضية
	if err := s.repo.GrantMeMenuDefaults(employee.ID, employee.Role); err != nil {
		log.Printf("تحذير: تعذر منح بنود «أنا» للموظف الجديد %s: %v", employee.ID, err)
	}
	// موظف جديد ياخذ العدة القياسية (PersonalToolTemplateItem) كاملة تلقائياً —
	// بدون أي خطوة يدوية من الإداري بعدها. فشل هالخطوة ما يوقف إنشاء الموظف
	// نفسه (تسجيل الموظف أهم)، بس نسجّل الخطأ بالسجلات.
	if s.inventoryRepo != nil {
		if err := s.inventoryRepo.ApplyPersonalToolTemplateToEmployee(employee.ID); err != nil {
			log.Printf("تحذير: تعذر تطبيق العدة القياسية على الموظف الجديد %s: %v", employee.ID, err)
		}
	}
	return employee, nil
}

// Update يعدّل موظفاً — بقفل صف (`UpdateWithLock`) حتى تعديلان بنفس
// اللحظة ما يبطل أحدهما الثاني بصمت (شوف تعليق `UpdateWithLock`
// بـ`employee_repository.go`).
func (s *EmployeeService) Update(id string, req model.UpdateEmployeeRequest) (*model.Employee, error) {
	if err := ValidSalary(req.Salary); err != nil {
		return nil, err
	}
	var rolesBefore, rolesAfter []string
	_, err := s.repo.UpdateWithLock(id, func(employee *model.Employee) error {
		rolesBefore = employee.EffectiveRoles()
		defer func() { rolesAfter = employee.EffectiveRoles() }()
		if req.Name != nil {
			employee.Name = *req.Name
		}
		if req.Certificate != nil {
			employee.Certificate = req.Certificate
		}
		if req.Position != nil {
			employee.Position = req.Position
		}
		if req.Phone != nil {
			employee.Phone = req.Phone
		}
		if req.Email != nil {
			e := strings.TrimSpace(*req.Email)
			if e == "" {
				employee.Email = nil
			} else if a, err := mail.ParseAddress(e); err != nil || a.Address != e || len(e) > 120 {
				return errors.New("البريد الإلكتروني غير صحيح")
			} else {
				employee.Email = &e
			}
		}
		// 🔴🔴 **حساب المالك محمي من مدير النظام.**
		//
		// الكود چان يمنع **منح** دور المالك (تحت) وما يمنع **تنزيله**
		// ولا إيقافه — والمسار محروس بـ`requireAdmin` وبس. يعني أي
		// مدير نظام يقدر يوقف حساب المالك أو ينزّل دوره لفني،
		// و**المالك يفقد نظامه بضغطة** بلا ما يقدر يرجّعه: فتح
		// الحسابات نفسه محجوز للمالك.
		//
		// ⚠️ والمنع **على الهدف مو على الطالب**: المالك يقدر يعدّل
		// حسابه هو (اسمه، هاتفه، صورته) — الممنوع تغيير **دوره**
		// و**حالته**، ومن أي أحد، حتى لو انسوّى بالغلط.
		// ⚠️ والقاعدة هنا بالخدمة مو بالمعالج: كل مسارات التعديل
		// تمرّ من هنا، وحارس بمعالج واحد ينفلت منه الثاني.
		isOwnerTarget := employee.Role == "OWNER"
		if isOwnerTarget && req.Status != nil && *req.Status != employee.Status {
			return errors.New("لا يمكن إيقاف حساب المالك — فهو الذي يفتح الحسابات كلها")
		}
		if isOwnerTarget && req.Role != nil && *req.Role != "OWNER" {
			return errors.New("دور المالك ما ينزّل من الواجهة")
		}
		if req.Status != nil {
			employee.Status = *req.Status
			// استرجاع حساب موقوف (SUSPENDED) يصفّر عداد محاولات الاختراق —
			// نعطيه بداية جديدة بعد ما الأدمن راجع الموضوع ووافق يرجّعه
			if *req.Status == "ACTIVE" {
				employee.AuthzViolations = 0
			}
		}
		if req.Role != nil {
			if *req.Role == "OWNER" && employee.Role != "OWNER" {
				return errors.New("دور المالك محجوز لحساب واحد بس، ما ينمنح من الواجهة")
			}
			if *req.Role == "ENGINEER" && employee.Role != "ENGINEER" {
				if err := requireEngineeringSkills(employee); err != nil {
					return err
				}
			}
			employee.Role = *req.Role
			// ⚠️ تبديل الدور الأساسي **يعيد تعقيم** الثانوية: لو صار
			// دوره الأساسي هو نفسه أحد ثانوياته، تبقى مكرَّرة بلا معنى.
			employee.SecondaryRoles = model.SanitizeSecondaryRoles(employee.Role, employee.SecondaryRoles)
		}
		if req.SecondaryRoles != nil {
			employee.SecondaryRoles = model.SanitizeSecondaryRoles(employee.Role, *req.SecondaryRoles)
		}
		if req.OnDuty != nil {
			employee.OnDuty = *req.OnDuty
		}
		if req.Username != nil {
			u := strings.TrimSpace(*req.Username)
			if u != "" {
				if owner := s.repo.UsernameOwner(u, employee.ID); owner != "" {
					return fmt.Errorf("اسم المستخدم «%s» مستعمل لـ%s — اختار يوزر ثاني", u, owner)
				}
			}
			employee.Username = &u
		}
		if req.HasDrivingLicense != nil {
			employee.HasDrivingLicense = *req.HasDrivingLicense
		}
		if req.HasSafetyCertificate != nil {
			employee.HasSafetyCertificate = *req.HasSafetyCertificate
		}
		if req.IsLeader != nil {
			employee.IsLeader = *req.IsLeader
		}
		if req.TrainingFrom != nil || req.TrainingTo != nil {
			from, to, err := normTrainingWindow(req.TrainingFrom, req.TrainingTo, employee.TrainingFrom, employee.TrainingTo)
			if err != nil {
				return err
			}
			employee.TrainingFrom, employee.TrainingTo = from, to
		}
		if req.IsTrainee != nil {
			employee.IsTrainee = *req.IsTrainee
		}
		// ⚠️ نص فاضي = **شيل الصورة** (يرجع للحرف الأول)، وغياب الحقل
		// كلياً = لا تلمسها. بلا هذا الفرق ما تكدر تشيل صورة انرفعت غلط.
		if req.PhotoURL != nil {
			if *req.PhotoURL == "" {
				employee.PhotoURL = nil
			} else {
				employee.PhotoURL = req.PhotoURL
			}
		}
		// (11-02) نهاية العقد من الإدارة — مرجع مطابقة استمارة الموظف
		if req.ContractEndDate != nil {
			if *req.ContractEndDate == "" {
				employee.ContractEndDate = nil
			} else if t, err := time.Parse("2006-01-02", *req.ContractEndDate); err == nil {
				employee.ContractEndDate = &t
			}
		}
		if req.Salary != nil {
			employee.Salary = req.Salary
		}
		if req.Shift != nil {
			employee.Shift = req.Shift
		}
		if req.ShiftStart != nil {
			employee.ShiftStart = req.ShiftStart
		}
		if req.ShiftEnd != nil {
			employee.ShiftEnd = req.ShiftEnd
		}
		if req.OffSystemWork != nil {
			employee.OffSystemWork = *req.OffSystemWork
		}
		if req.FlexibleHours != nil {
			employee.FlexibleHours = *req.FlexibleHours
		}
		if req.MonthlyLeaves != nil {
			employee.MonthlyLeaves = *req.MonthlyLeaves
		}
		if req.JobTitle != nil {
			employee.JobTitle = req.JobTitle
		}
		if req.Language != nil {
			if *req.Language != "ar" && *req.Language != "ur" {
				return fmt.Errorf("اللغة لازم ar أو ur")
			}
			employee.Language = *req.Language
		}

		// ═══ ملف الموارد البشرية ═══
		if req.Department != nil {
			employee.Department = req.Department
		}
		if req.HireDate != nil {
			if t, err := time.Parse("2006-01-02", *req.HireDate); err == nil {
				employee.HireDate = &t
			} else if *req.HireDate == "" {
				employee.HireDate = nil
			}
		}
		if req.ExperienceYears != nil {
			employee.ExperienceYears = req.ExperienceYears
		}
		if req.LastReview != nil {
			employee.LastReview = req.LastReview
		}
		if req.JobLevel != nil && *req.JobLevel >= 1 && *req.JobLevel <= 10 {
			employee.JobLevel = *req.JobLevel
		}
		if req.NextRole != nil {
			employee.NextRole = req.NextRole
		}
		if req.TrainingNeeds != nil {
			employee.TrainingNeeds = req.TrainingNeeds
		}
		// الحالة الوظيفية تنحسب بالسيرفر من الخبرة والمستوى والتقييم — قاعدة
		// وحدة للكل. الإداري يقدر يفرض «تحت المراقبة» يدوياً، وهاي الوحيدة
		// الي ما تنحسب لأنها قرار مو نتيجة.
		if req.CareerStatus != nil && *req.CareerStatus == model.CareerWatched {
			employee.CareerStatus = model.CareerWatched
		} else {
			exp := 0.0
			if employee.ExperienceYears != nil {
				exp = *employee.ExperienceYears
			}
			review := ""
			if employee.LastReview != nil {
				review = *employee.LastReview
			}
			employee.CareerStatus = model.EvaluateCareerStatus(exp, employee.JobLevel, review)
		}

		if req.Password != nil && *req.Password != "" {
			hashed, err := HashPassword(*req.Password)
			if err != nil {
				return err
			}
			employee.Password = &hashed
		} else {
			empty := ""
			employee.Password = &empty
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	// (ل) 11-22 دازاي «للمرة المليار… غيّرت دورها وتطلع الها اشياء مو من شغلها»: تغيير الدور چان
	// يضيف صلاحيات الدور الجديد وما يشيل صلاحيات القديم. هسه: أي صلاحية «افتراضية لدور» مو من
	// أدواره الجديدة تنشال. الصلاحيات اليدوية الي مو تابعة لأي دور تبقى.
	if !sameRoles(rolesBefore, rolesAfter) {
		if n, err := dropForeignRoleDefaults(s.repo.DB(), id, rolesAfter); err != nil {
			log.Printf("تحذير: تعذر تنظيف صلاحيات الدور القديم للموظف %s: %v", id, err)
		} else if n > 0 {
			log.Printf("صلاحيات: أُزيلت %d صلاحية دور قديم من %s بعد تغيير الدور", n, id)
		}
	}
	// تغيير الدور أو صفة الليدر يغيّر الاستحقاق للعدة القياسية: فني ينتقل
	// للمبيعات لازم تنشال عدته، وموظف يصير ليدر لازم ياخذها. فشل المزامنة
	// ما يبطّل تعديل الموظف — نسجّله بس.
	if s.inventoryRepo != nil && (req.Role != nil || req.IsLeader != nil) {
		if err := s.inventoryRepo.SyncPersonalToolKitForEmployee(id); err != nil {
			log.Printf("تحذير: تعذرت مزامنة العدة القياسية للموظف %s: %v", id, err)
		}
	}
	return s.repo.FindByID(id)
}

func (s *EmployeeService) Supervisors() ([]model.Employee, error) {
	return s.repo.Supervisors()
}

// Match كوادر ينفع تنكلّف بخدمة. serviceID فاضي مسموح: الحجز الي ما
// إله خدمة محددة (مثلاً حجز صيانة) لازم يطلعله كادر بعد — قبل، كان
// يرجع خطأ فتختفي خانات الفنيين كلها من الحجز.
func (s *EmployeeService) Match(serviceID string) ([]model.Employee, error) {
	return s.repo.MatchForService(serviceID)
}

// validateSkillsDivision يتأكد إن كل مهارة يراد تفعيلها فعلياً (canPerform=true)
// للموظف تنتمي لنفس شعبته (ENGINEERING/DECOR) — يمنع مثلاً تفعيل مهارة "حدادة"
// (ديكور) لموظف شعبة هندسية أو العكس. الواجهة ترسل دائماً القائمة الكاملة لكل
// خدمات النظام (كل الشُّعب) بكل طلب (استبدال كامل)، بس canPerform=false لأي
// خدمة مو من شعبة الموظف — فالتحقق يقتصر على المهارات المفعّلة فعلاً حتى ما
// يرفض حفظ فورم عادي يحوي مهارات كل الشعب بقيمة false.
func (s *EmployeeService) validateSkillsDivision(employeeDivision string, skills []model.EmployeeSkillInput) error {
	var activeIDs []string
	for _, sk := range skills {
		if sk.CanPerform {
			activeIDs = append(activeIDs, sk.SkillID)
		}
	}
	if len(activeIDs) == 0 {
		return nil
	}
	divisions, err := s.repo.SkillDivisions(activeIDs)
	if err != nil {
		return err
	}
	for _, id := range activeIDs {
		div, ok := divisions[id]
		if !ok {
			return errors.New("مهارة غير موجودة: " + id)
		}
		if div != employeeDivision {
			return errors.New("لا يمكن إسناد مهارة من شعبة مختلفة عن شعبة الموظف")
		}
	}
	return nil
}

func (s *EmployeeService) SetSkills(employeeID string, req model.SetEmployeeSkillsRequest) (*model.Employee, error) {
	employee, err := s.repo.FindByID(employeeID)
	if err != nil {
		return nil, err
	}
	if err := s.validateSkillsDivision(employee.Division, req.Skills); err != nil {
		return nil, err
	}
	if err := s.repo.SetSkills(employeeID, req.Skills); err != nil {
		return nil, err
	}
	employee, err = s.repo.FindByID(employeeID)
	if err != nil {
		return nil, err
	}
	skills, err := s.repo.SkillsForEmployee(employeeID)
	if err != nil {
		return nil, err
	}
	employee.Skills = skills
	return employee, nil
}

// requireEngineeringSkills يتأكد إن الموظف عنده المهارات الأربع الأساسية (تصميم/تخطيط/
// تنفيذ/إشراف) فعّالة قبل ما نسمح نرفعه لدور "مهندس".
func requireEngineeringSkills(employee *model.Employee) error {
	has := make(map[string]bool, len(model.EngineeringSkillNames))
	for _, s := range employee.Skills {
		if s.CanPerform && s.Skill != nil {
			has[s.Skill.Name] = true
		}
	}
	var missing []string
	for _, name := range model.EngineeringSkillNames {
		if !has[name] {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return errors.New("الموظف ما عنده مهارات الهندسة المطلوبة بعد: " + strings.Join(missing, "، "))
	}
	return nil
}

// LinkHistoricalRecords يربط سجلات تاريخية (حجوزات/شكاوى مستوردة بالاسم بس) بحساب
// الموظف هذا — يستخدمها الأدمن لما يسوي حساب لموظف قديم رجع للشركة.
func (s *EmployeeService) LinkHistoricalRecords(id string) (bookingsLinked int, complaintsLinked int, err error) {
	emp, err := s.repo.FindByID(id)
	if err != nil {
		return 0, 0, err
	}
	return s.repo.LinkHistoricalRecords(id, emp.Name)
}

var trainingClockRe = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

// normTrainingWindow (دازاي 11-18) يتحقق من وقت التدريب: الاثنين HH:MM والبداية قبل النهاية،
// أو الاثنين فارغين (= بلا وقت). الحقل الي ما انرسل يبقى مثل ما هو.
func normTrainingWindow(from, to, curFrom, curTo *string) (*string, *string, error) {
	pick := func(in, cur *string) string {
		if in != nil {
			return strings.TrimSpace(*in)
		}
		if cur != nil {
			return *cur
		}
		return ""
	}
	f, t := pick(from, curFrom), pick(to, curTo)
	if f == "" && t == "" {
		return nil, nil, nil
	}
	if !trainingClockRe.MatchString(f) || !trainingClockRe.MatchString(t) || f >= t {
		return nil, nil, errors.New("وقت التدريب لازم «من» و«إلى» بصيغة HH:MM والبداية قبل النهاية")
	}
	return &f, &t, nil
}

func sameRoles(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	m := map[string]int{}
	for _, r := range a {
		m[r]++
	}
	for _, r := range b {
		if m[r] == 0 {
			return false
		}
		m[r]--
	}
	return true
}

// dropForeignRoleDefaults يشيل من الموظف كل صلاحية هي افتراضية لدور ما وماهي افتراضية لأدواره الحالية.
func dropForeignRoleDefaults(db *sqlx.DB, empID string, roles []string) (int64, error) {
	keep := map[string]bool{}
	for _, n := range roleDefaultsUnion(roles) {
		keep[n] = true
	}
	drop := []string{}
	seen := map[string]bool{}
	for _, names := range model.RoleDefaultPermissions {
		for _, n := range names {
			if !keep[n] && !seen[n] {
				seen[n] = true
				drop = append(drop, n)
			}
		}
	}
	if len(drop) == 0 {
		return 0, nil
	}
	// ما ينمس: استثناء مثبّت (PermissionException)، والي جاية من المنصب بالهيكل (OrgPermissionGrant — مزامنة الهيكل تديرها)
	names := []string{}
	if err := db.Select(&names, `DELETE FROM "EmployeePermission" ep USING "Permission" p
		WHERE ep."permissionId" = p.id AND ep."employeeId" = $1 AND p.name = ANY($2)
		  AND NOT EXISTS (SELECT 1 FROM "PermissionException" x WHERE x."employeeId" = $1 AND x.permission = p.name)
		  AND NOT EXISTS (SELECT 1 FROM "OrgPermissionGrant" g WHERE g."employeeId" = $1 AND g.permission = p.name)
		RETURNING p.name`, empID, pq.Array(drop)); err != nil {
		return 0, err
	}
	if len(names) > 0 {
		for _, n := range names {
			errlog.Exec(db.Exec(`INSERT INTO "PermissionAuditLog" ("employeeId", action, permission, reason) VALUES ($1, 'ROLE_REVOKE', $2, 'تغيير الدور')`, empID, n))
		}
		// الجلسة المفتوحة تحدّث قائمتها
		errlog.Exec(db.Exec(`UPDATE "Employee" SET "accessVersion" = "accessVersion" + 1 WHERE id = $1`, empID))
	}
	return int64(len(names)), nil
}
