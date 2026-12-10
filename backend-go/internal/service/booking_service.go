package service

import (
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/google/uuid"

	"staffmange-api/internal/model"
	"staffmange-api/internal/repository"
	"staffmange-api/internal/timeutil"
)

type BookingService struct {
	// StageLimits حدود مراحل المشاريع (من ماتركس المشاريع) — اختياري.
	StageLimits      func() map[string]int
	repo             *repository.BookingRepository
	employees        *repository.EmployeeRepository
	customers        *repository.CustomerRepository
	qualityFollowUps *repository.QualityFollowUpRepository
	notifications    *repository.NotificationRepository
	inventory        *repository.InventoryRepository
	// discipline: فحص عدالة التوزيع وقت التعيين. اختياري — لو ما انربط
	// النظام يشتغل عادي بلا غرامات.
	discipline AssignmentBalanceChecker
	// solar: سعر المنظومة لحجز الطاقة الشمسية. اختياري.
	solar SolarPricer
	// departments: سجل الأقسام ومسؤوليها — للحجز داخل الشركة. اختياري.
	departments *repository.DepartmentRepository
	// monitor: صندوق المراقب. اختياري — بدونه النظام يشتغل عادي بس
	// المراقب ما يوصله شي.
	monitor MonitorFeed
	// ai: مسجّل إشارات التحليل. اختياري — بدونه النظام يشتغل عادي
	// بس ماكو تحليل يتراكم.
	ai AiSignalRecorder
	// missions: توليد مهمة الميدان عند تكليف الكادر. اختياري —
	// بدونه شاشة تتبع المهام تضل فارغة (وهذا الي كان صاير).
	missions MissionStarter
	// stories: محرّك القصص. اختياري — بدونه كلشي يشتغل بس ماكو مشهد.
	stories storyEmitter
}

// AiSignalRecorder يفصل خدمة الحجوزات عن نواة الذكاء الاصطناعي حتى
// ما يصير اعتماد متبادل بين الاثنين.
type AiSignalRecorder interface {
	RecordSignal(model.AiSignal) (*model.AiSignal, error)
}

// SetAiRecorder يربط مسجّل الإشارات بعد البناء.
func (s *BookingService) SetAiRecorder(a AiSignalRecorder) { s.ai = a }

// SetMonitorFeed يربط صندوق المراقب بعد بناء الخدمتين.
func (s *BookingService) SetMonitorFeed(m MonitorFeed) { s.monitor = m }

// SetStories يركّب محرّك القصص بعد الإنشاء.
//
// ⚠️ **بـsetter مو بالمُنشئ بقصد**: القصة **إضافة على** إكمال الحجز،
// مو شرط له. الحجز ينكمل كامل بلا محرّك قصص.
func (s *BookingService) SetStories(e storyEmitter) { s.stories = e }

// AssignmentBalanceChecker يفصل خدمة الحجوزات عن خدمة الانضباط حتى ما
// يصير اعتماد دائري بين الاثنين.
type AssignmentBalanceChecker interface {
	CheckAssignmentBalance(adminID, assignedLeaderID, bookingID, bookingCode string, activeByLeader map[string]int, leaderNames map[string]string)
}

// SolarPricer يعطي سعر المنظومة بدون ما تعتمد خدمة الحجوزات على
// مستودع الطاقة الشمسية كاملاً.
type SolarPricer interface {
	SystemTotalPrice(systemID string) (float64, error)
}

// SetSolarPricer يربط تسعير المنظومات.
func (s *BookingService) SetSolarPricer(p SolarPricer) { s.solar = p }

// SetDepartments يربط سجل الأقسام — يخدم الحجز الداخلي بس.
// اختياري: بدونه الحجز الداخلي يشتغل بالاسم الي يجي من الواجهة.
func (s *BookingService) SetDepartments(d *repository.DepartmentRepository) { s.departments = d }

// ═══ ليش شاشة «تتبع المهام» كانت فارغة للأبد ═══
//
// المهمة (Mission) هي الي تتبّع الكادر بالميدان: تم الإسناد → تجهيز
// المواد → بالطريق → وصل → جاري العمل → مكتمل. الشاشة مبنية كاملة،
// والـAPI شغّال، والمراحل معرّفة.
//
// بس **ماكو ولا سطر يخلق مهمة**. `POST /api/missions` موجود ومحد
// يناديه — لا الواجهة ولا السيرفر. يعني الجدول يضل فاضي مهما اشتغلت
// الشركة، والشاشة تعرض «ماكو مهام» للأبد، وكل إحصائيات الميدان صفر.
//
// اللحظة الطبيعية لولادة المهمة هي **تكليف الكادر**: هناك انولد شغل
// ميداني له ليدر ومكان وزبون. فنربطها بالتكليف.
//
// ⚠️ واجهة مستقلة مو استدعاء مباشر لخدمة المهام: خدمة الحجوزات ما
// تصير تعرف تفاصيل المهام، وخدمة المهام تحتاج الحجوزات — الربط
// المباشر بينهن يسوي دورة استيراد ما تنبني أصلاً.
type MissionStarter interface {
	// EnsureForBooking يخلق مهمة للحجز إذا ما إله وحدة، أو يحدّث
	// كادرها إذا موجودة. لازم تكون idempotent — تنستدعى بكل تكليف.
	EnsureForBooking(bookingID, leaderID string, memberIDs []string, address *string, lat, lng *float64) error
}

// SetMissionStarter يربط توليد المهام التلقائي.
func (s *BookingService) SetMissionStarter(m MissionStarter) { s.missions = m }

// SetDisciplineChecker يربط فحص عدالة التوزيع بعد بناء الخدمتين.
func (s *BookingService) SetDisciplineChecker(c AssignmentBalanceChecker) {
	s.discipline = c
}

func NewBookingService(repo *repository.BookingRepository, employees *repository.EmployeeRepository, customers *repository.CustomerRepository, qualityFollowUps *repository.QualityFollowUpRepository, notifications *repository.NotificationRepository, inventory *repository.InventoryRepository) *BookingService {
	return &BookingService{repo: repo, employees: employees, customers: customers, qualityFollowUps: qualityFollowUps, notifications: notifications, inventory: inventory}
}

func (s *BookingService) List(status, customerID, date string, limit int) ([]model.Booking, error) {
	return s.repo.List(status, customerID, date, limit)
}

// ListAssignedTo يرجّع حجوزات الموظف المعيّن عليها فقط. حد أعلى ٢٠٠
// حجز — الفني ما يحتاج أرشيفه كامل بلوحة المهام، ويمنع طلب واحد ثقيل
// لو موظف قديم عليه آلاف المهام.
func (s *BookingService) ListHandovers() ([]model.Booking, error) { return s.repo.ListHandovers() }

func (s *BookingService) ListAssignedTo(employeeID string) ([]model.Booking, error) {
	if employeeID == "" {
		return []model.Booking{}, nil
	}
	return s.repo.ListForAssignedEmployee(employeeID, 200)
}

// ListManagerPaperwork حجوزات خدماتي المؤشّرة الي ورقها عليّ.
func (s *BookingService) ListManagerPaperwork(employeeID string) ([]model.Booking, error) {
	if employeeID == "" {
		return []model.Booking{}, nil
	}
	return s.repo.ListManagerPaperwork(employeeID, 200)
}

func (s *BookingService) Create(req model.CreateBookingRequest) (*model.Booking, error) {
	if req.CustomerID == "" {
		return nil, errors.New("اختار الزبون")
	}

	seq, err := s.repo.NextSequenceNumber()
	if err != nil {
		return nil, err
	}

	priority := "NORMAL"
	if req.Priority != nil {
		priority = *req.Priority
	}

	// الخدمات: نقبل قائمة (خدمات متعددة بنفس الحجز) وننزل على الخدمة المفردة
	// لو ما انرسلت قائمة — حتى أي شاشة قديمة تضل تشتغل بدون تعديل.
	serviceIDs := req.ServiceIDs
	if len(serviceIDs) == 0 && req.ServiceID != nil && *req.ServiceID != "" {
		serviceIDs = []string{*req.ServiceID}
	}
	primaryService := req.ServiceID
	if len(serviceIDs) > 0 {
		primaryService = &serviceIDs[0]
	}

	b := &model.Booking{
		ID:                 uuid.NewString(),
		Code:               fmt.Sprintf("B%d", seq),
		SequenceNumber:     &seq,
		CustomerID:         req.CustomerID,
		ServiceID:          primaryService,
		Notes:              req.Notes,
		VehicleType:        req.VehicleType,
		Priority:           priority,
		TransferEmployeeID: req.TransferEmployeeID,
		Address:            req.Address,
		MapLatitude:        req.MapLatitude,
		MapLongitude:       req.MapLongitude,
		LocationUrl:        req.LocationUrl,
		DeviceCount:        req.DeviceCount,
	}

	// حجز داخل الشركة: نثبت workLocation من هنا حتى إحصائية «الأعمال
	// داخل الشركة» تلقفه بلا ما ننتظر أحد يأشرها وقت الإنجاز.
	b.BookingType = "REGULAR"
	b.WorkLocation = model.WorkOnSite
	if req.BookingType != nil && *req.BookingType != "" {
		b.BookingType = *req.BookingType
	}
	// ═══ حجز طاقة شمسية ═══
	// المنظومة تجي من الكتالوك، فالسعر المقدّر ما ينكتب بالإيد — ينحسب
	// من مكوّناتها بأسعار المخزن اليوم. المبيعات ما يعرف أسعار المكوّنات
	// أصلاً، ولو خلّيناه يقدّر بالإيد يطلع رقم ما إله علاقة بالكلفة.
	if b.BookingType == "SOLAR" {
		b.SolarSystemID = req.SolarSystemID
		b.SolarMonthlyKwh = req.SolarMonthlyKwh
		if req.SolarSystemID != nil && *req.SolarSystemID != "" && s.solar != nil {
			if price, err := s.solar.SystemTotalPrice(*req.SolarSystemID); err == nil && price > 0 {
				b.QuotedPrice = &price
			}
		}
	}

	if b.BookingType == "INTERNAL" {
		b.WorkLocation = model.WorkInHouse
		b.InternalEmployeeName = req.InternalEmployeeName
		b.InternalEmployeePhone = req.InternalEmployeePhone
		b.InternalDepartment = req.InternalDepartment
		b.InternalApproved = req.InternalApproved
		b.InternalDepartmentID = req.InternalDepartmentID
		b.InternalHeadID = req.InternalHeadID
		b.InternalHrNote = req.InternalHrNote
		// ═══ اسم الطالب يجي من السجل، ما ينكتب بالإيد ═══
		//
		// «مسؤول القسم شلون راح يطلع اسمه؟ اذا هوه الي مسوي الحجز
		// يطلع اسمه مباشرة، بس اذا موظف مبيعات هوه الي مسوي الحجز
		// ف ينطلب اسم مسؤول القسم».
		//
		// ⚠️ الاسم والهاتف ينتنسخان **نصاً** من السجل: لو انحذف
		// المسؤول أو انتغيّر رقمه بعدين، الحجز القديم يبقى يگول منو
		// طلبه فعلاً وقتها — مو يتغيّر بأثر رجعي.
		if s.departments != nil && req.InternalHeadID != nil && *req.InternalHeadID != "" {
			if head, dept, err := s.departments.HeadWithDepartment(*req.InternalHeadID); err == nil && head != nil {
				b.InternalEmployeeName = &head.Name
				if head.Phone != nil && *head.Phone != "" {
					b.InternalEmployeePhone = head.Phone
				}
				b.InternalDepartmentID = &head.DepartmentID
				if dept != nil {
					name := dept.Name
					b.InternalDepartment = &name
				}
			}
		}
	}

	// ═══ الحقول الإجبارية حسب الخدمة ═══
	//
	// «موظف المبيعات من يسوي حجز جي بي اس يطلعله ريكوست فيلد».
	//
	// ⚠️ الفحص بالسيرفر مو بالواجهة بس: الواجهة تنخدع (طلب مباشر،
	// نسخة قديمة بالكاش)، والحجز الناقص ينحفظ وما ينكشف إلا بعد أيام
	// لما الفني يوصل ويلگى ماكو عدد أجهزة ولا نوع مركبة.
	//
	// ⚠️ شرط تعبئة بس — ماكو ولا رقم ولا حساب ينتغيّر.
	if len(serviceIDs) > 0 {
		needs, err := s.repo.AnyServiceRequiresDeviceInfo(serviceIDs)
		if err == nil && needs {
			if b.DeviceCount == nil || *b.DeviceCount <= 0 {
				return nil, errors.New("عدد الأجهزة مطلوب لهذه الخدمة")
			}
			if b.VehicleType == nil || strings.TrimSpace(*b.VehicleType) == "" {
				return nil, errors.New("نوع المركبة مطلوب لهذه الخدمة")
			}
		}
	}

	if err := s.repo.Create(b); err != nil {
		return nil, err
	}

	if len(serviceIDs) > 0 {
		if err := s.repo.SetServices(b.ID, serviceIDs); err != nil {
			return nil, err
		}
	}

	if req.Address != nil || req.MapLatitude != nil || req.MapLongitude != nil {
		_ = s.customers.UpdateLocation(req.CustomerID, req.Address, req.MapLatitude, req.MapLongitude)
	}

	// نوسم الزبون تلقائياً بالخدمة الي طلبها (جي بي اس، كاميرات...) حتى يظهر
	// بقائمة "زبائن هذي الخدمة" لاحقاً، بدون أي كود منفصل — نفس كود الزبون الموحّد.
	// نوسم الزبون بكل خدمة طلبها بهذا الحجز، مو بالخدمة الرئيسية بس
	for i := range serviceIDs {
		_ = s.customers.EnsureServiceTag(req.CustomerID, &serviceIDs[i])
	}

	created, err := s.repo.FindByID(b.ID)
	if err != nil {
		return nil, err
	}

	// ═══ الطاقة الشمسية → صندوق المراقب ═══
	//
	// السعر هنا انحسب **تلقائياً** من مكوّنات المنظومة، وموظف المبيعات
	// ما شافه ولا يقدر يعدّله. يعني ماكو ولا عين بشرية شافت الرقم قبل
	// ما يروح للزبون.
	//
	// لو مكوّن انتغيّر سعره بالمخزن، أو انختارت منظومة مو الي اتفقوا
	// عليها، الرقم يمشي غلط لآخر السلسلة. المراقب يشوفه بلحظة التسعير
	// — قبل ما ينبني عليه عرض سعر واتفاق مع الزبون.
	//
	// ⚠️ بس إذا فعلاً انتسعّر: منظومة بلا سعر ما بيها شي ينتراقب.
	if b.BookingType == "SOLAR" && b.QuotedPrice != nil && *b.QuotedPrice > 0 && s.monitor != nil {
		s.monitor.BookingStage(model.MonitorStageSolarQuoted, created, "MONITOR", nil)
	}

	return created, nil
}

func (s *BookingService) Confirm(id string, req model.ConfirmBookingRequest) (*model.Booking, error) {
	if req.QuotedPrice != nil && *req.QuotedPrice < 0 {
		return nil, errors.New("المبلغ المقدّر ما يصير يكون بالسالب")
	}
	// نفس قصة التوقيت: الموعد المكتوب بالإيد بغداد → عالمي قبل التخزين
	if req.ScheduledAt != nil {
		normalized := timeutil.NormalizeCompanyLocal(*req.ScheduledAt)
		req.ScheduledAt = &normalized
	}
	if err := s.repo.Confirm(id, req, req.ScheduledAt); err != nil {
		return nil, err
	}
	booking, err := s.repo.FindByID(id)
	if err != nil {
		return nil, err
	}
	// نذكّر إداري الكوادر بالحجز المثبّت حديثاً حتى يوجّه الكادر المناسب له —
	// نفس فكرة تذكير الكي بي اي، بس هذا يخص تنسيق العمل مو تقييم الأداء.
	if booking != nil && s.notifications != nil {
		customerName := ""
		if booking.Customer != nil {
			customerName = booking.Customer.Name
		}
		_ = s.notifications.CreateForRolesOrPermission([]string{"HR_COORDINATOR"}, "coordinator", "booking_confirmed",
			fmt.Sprintf("📌 حجز جديد مثبّت (%s) للزبون %s — يحتاج تحديد الكادر المناسب له", booking.Code, customerName))
	}
	if s.monitor != nil {
		// (11-13) ملاحظة المراقب توصل للي ثبّت فعلاً، مو بس للأدمن.
		s.monitor.BookingStage(model.MonitorStageBookingAfterConfirm, booking, "HR_COORDINATOR", booking.ConfirmedByEmployeeID)
	}
	return booking, nil
}

func (s *BookingService) UpdateDetails(id string, req model.UpdateBookingDetailsRequest, editorID string) (*model.Booking, error) {
	if req.QuotedPrice != nil && *req.QuotedPrice < 0 {
		return nil, errors.New("المبلغ المقدّر ما يصير يكون بالسالب")
	}
	// ⚠️ الفترة تنتحقّق هنا مو بالقاعدة: قيمة غلط على عمود enum
	// ترجّع خطأ بوستكرس خام بالإنكليزي، والإداري يشوف طلسماً.
	if req.Shift != nil && *req.Shift != "" &&
		*req.Shift != "MORNING" && *req.Shift != "EVENING" {
		return nil, errors.New("الفترة لازم تكون صباحي أو مسائي")
	}
	// تعديل قائمة الخدمات (لو انرسلت) — الزبون ممكن يزيد منظومة أو يشيل وحدة
	if req.ServiceIDs != nil {
		if err := s.repo.SetServices(id, req.ServiceIDs); err != nil {
			return nil, err
		}
	}
	if err := s.repo.UpdateDetails(id, req); err != nil {
		return nil, err
	}
	_ = s.repo.TouchLastEdited(id, editorID)
	return s.repo.FindByID(id)
}

// IsCartItemOfAssignedBooking هل عنصر السلة يتبع حجز الموظف طرف بيه.
func (s *BookingService) IsCartItemOfAssignedBooking(cartItemID, employeeID string) (bool, error) {
	return s.repo.IsCartItemOfAssignedBooking(cartItemID, employeeID)
}

// IsAssignedTo هل الموظف طرف بهذا الحجز (مكلّف/مشرف/مسؤول مصاريف/رحّله).
func (s *BookingService) IsAssignedTo(bookingID, employeeID string) (bool, error) {
	return s.repo.IsAssignedTo(bookingID, employeeID)
}

func (s *BookingService) ScheduleLog(id string) ([]model.ScheduleChangeLog, error) {
	return s.repo.ScheduleLog(id)
}

func (s *BookingService) SetSchedule(id, changedByID, scheduledAt string) (*model.Booking, error) {
	// الموظف يكتب الوقت بتوقيت بغداد، والنظام يخزن بالتوقيت العالمي.
	// بدونها الموعد يتقدم ثلاث ساعات كل ما ينحفظ.
	scheduledAt = timeutil.NormalizeCompanyLocal(scheduledAt)

	existing, err := s.repo.FindByID(id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, errors.New("الحجز غير موجود")
	}

	var oldTime *string
	if existing.ScheduledAt != nil {
		s := existing.ScheduledAt.Format("2006-01-02T15:04:05")
		oldTime = &s
	}

	if err := s.repo.SetSchedule(id, scheduledAt); err != nil {
		return nil, err
	}
	if changedByID != "" {
		if err := s.repo.CreateScheduleLog(id, changedByID, oldTime, scheduledAt); err != nil {
			return nil, err
		}
	}
	updated, err := s.repo.FindByID(id)
	if err != nil {
		return nil, err
	}
	// المراقب يشوف الحجز وموعده **قبل** التثبيت — هذا الوقت الي ينفع
	// بيه الاعتراض، بعد التثبيت يصير تصليح مو منع.
	if s.monitor != nil {
		s.monitor.BookingStage(model.MonitorStageBookingBeforeConfirm, updated, "HR_COORDINATOR", ptrOrNil(changedByID))
	}
	return updated, nil
}

// ptrOrNil يحوّل النص الفارغ لـnil حتى ما ننحفظ معرّف موظف فاضي.
func ptrOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Assign يعيّن فني لمهمة الحجز، يتحقق من المهارة والدوام، ويحدد المسؤول عن المصاريف تلقائياً
// ensureNotProjectLocked يمنع تنسيق حجز لسه عند إدارة المشاريع.
//
// ⚠️ الإقفال لازم يكون هنا مو بالواجهة بس: زر مخفي ينلتف عليه بنداء
// API مباشر، والحجز يتنسّق وكادر الشد يتكلّف قبل ما المشروع يخلّص
// إجراءاته أصلاً.
func (s *BookingService) ensureNotProjectLocked(id string) error {
	b, err := s.repo.FindByID(id)
	if err != nil {
		return err
	}
	if b == nil {
		return errors.New("الحجز غير موجود")
	}
	if b.TransferToProjects && b.ProjectExecutionAt == nil {
		return errors.New("هذا الحجز لدى إدارة المشاريع — لا يمكنك تنسيقه حتى يصل إلى مرحلة التنفيذ")
	}
	return nil
}

// Unassign يشيل الكادر من خانة بحجز.
//
// ⚠️ الحجز يبقى **مثبّت** بعد الإلغاء — ما يرجع «بانتظار التثبيت».
// التثبيت اتفاق مع الزبون صار فعلاً، وإرجاعه يعني نمحي حقيقة حصلت
// ونربك الزبون بمكالمة تثبيت ثانية. يطلع بقائمة «مثبّت بلا تنسيق»
// حتى ينكلّف كادر جديد.
func (s *BookingService) Unassign(id, role string) (*model.Booking, error) {
	if err := s.ensureNotProjectLocked(id); err != nil {
		return nil, err
	}
	if role == "" {
		return nil, errors.New("يجب أن تحدد خانة الكادر التي تريد إزالتها")
	}
	if err := s.repo.RemoveAssignment(id, role); err != nil {
		return nil, err
	}
	// (11-13) الي انشال ما يبقى «مسؤول المصاريف» — وإلا يبقى يشتغل على الحجز.
	if err := s.repo.ReconcileExpenseResponsible(id); err != nil {
		return nil, err
	}
	return s.repo.FindByID(id)
}

func (s *BookingService) Assign(id string, req model.AssignBookingRequest, editorID string) (*model.Booking, error) {
	if err := s.ensureNotProjectLocked(id); err != nil {
		return nil, err
	}
	if req.EmployeeID == "" || req.Role == "" {
		return nil, errors.New("اختار الموظف ودوره")
	}

	booking, err := s.repo.FindByID(id)
	if err != nil {
		return nil, err
	}
	if booking == nil {
		return nil, errors.New("الحجز غير موجود")
	}

	skillWarning := false
	if booking.ServiceID != nil {
		hasSkill, err := s.repo.EmployeeHasSkillForService(req.EmployeeID, *booking.ServiceID)
		if err != nil {
			return nil, err
		}
		skillWarning = !hasSkill
	}

	employee, err := s.employees.FindByID(req.EmployeeID)
	if err != nil || employee == nil {
		return nil, errors.New("الموظف غير موجود")
	}
	if !employee.OnDuty || employee.Status != "ACTIVE" {
		return nil, errors.New("هذا الموظف غير متاح حالياً (خارج الدوام)")
	}

	// (11-13) نفس الموظف ما ياخذ خانتين بنفس الحجز.
	for _, a := range booking.Assignments {
		if a.EmployeeID == req.EmployeeID && string(a.Role) != req.Role {
			return nil, errors.New("هذا الموظف مكلّف بخانة ثانية بنفس الحجز")
		}
	}
	if err := s.repo.UpsertAssignment(id, req.EmployeeID, req.Role, editorID); err != nil {
		return nil, err
	}

	// عدالة التوزيع: لو الإداري كلّف ليدر عنده شغل وبنفس الوقت أكو ليدر
	// فاضي تماماً، النظام يغرّمه نقطة. الفحص يصير بعد التعيين مباشرة —
	// وقتها بس نعرف منو انكلّف فعلاً.
	if s.discipline != nil && employee.IsLeader {
		if counts, names, err := s.repo.ActiveCountByLeader(); err == nil {
			// نشيل هذا الحجز من العدّ حتى ما نحسبه على المكلَّف تواً
			if counts[req.EmployeeID] > 0 {
				counts[req.EmployeeID]--
			}
			s.discipline.CheckAssignmentBalance(editorID, req.EmployeeID, id, booking.Code, counts, names)
		}
	}

	if req.AssignedVehicle != nil {
		if err := s.repo.SetAssignedVehicle(id, *req.AssignedVehicle); err != nil {
			return nil, err
		}
	}

	// ═══ ولادة مهمة الميدان ═══
	//
	// هنا انولد شغل ميداني حقيقي: أكو كادر مكلّف وزبون ومكان. فتنخلق
	// المهمة الي يتتبعها المراقب بشاشة «تتبع المهام».
	//
	// الليدر يجي من الكادر المكلّف: الي مؤشّر «تيم ليدر» بملفه. إذا
	// ماكو ليدر بعد (الإداري كلّف فني أول)، ناخذ أول مكلّف مؤقتاً —
	// وينتصحّح لحاله لمن ينضاف الليدر، لأن الدالة تحدّث الكادر مو
	// تخلق مهمة ثانية.
	//
	// ⚠️ الخطأ ينتسجّل وما ينرجّع: فشل إنشاء المهمة ما يصير يمنع
	// تكليف الكادر. التكليف هو الأصل، والمهمة تتبّع إله.
	if s.missions != nil {
		if assignments, err := s.repo.ListAssignments(id); err == nil && len(assignments) > 0 {
			leaderID := ""
			memberIDs := make([]string, 0, len(assignments))
			for _, a := range assignments {
				memberIDs = append(memberIDs, a.EmployeeID)
				if leaderID == "" {
					if emp, _ := s.employees.FindByID(a.EmployeeID); emp != nil && emp.IsLeader {
						leaderID = a.EmployeeID
					}
				}
			}
			if leaderID == "" {
				leaderID = assignments[0].EmployeeID
			}
			if err := s.missions.EnsureForBooking(
				id, leaderID, memberIDs, booking.Address, booking.MapLatitude, booking.MapLongitude,
			); err != nil {
				log.Printf("[mission] تعذر توليد مهمة للحجز %s: %v", booking.Code, err)
			}
		}
	}

	if skillWarning {
		warning := fmt.Sprintf("⚠️ تنبيه: الموظف %s لا يمتلك المهارة اللازمة لهذه الخدمة", employee.Name)
		existingNotes := ""
		if booking.AdminNotes != nil {
			existingNotes = *booking.AdminNotes
		}
		if existingNotes == "" || !strings.Contains(existingNotes, warning) {
			combined := warning
			if existingNotes != "" {
				combined = existingNotes + "\n" + warning
			}
			if err := s.repo.SetAdminNotes(id, combined); err != nil {
				return nil, err
			}
		}
	}

	// المسؤول عن المصاريف: الليدر أولاً، وإلا الفني الوحيد المعيّن. (11-13) يتحدّث
	// ويا كل تبديل — چان ينحط مرة وحدة، فالفني الي انبدّل يبقى «طرف» ويشتغل عليه.
	if err := s.repo.ReconcileExpenseResponsible(id); err != nil {
		return nil, err
	}

	_ = s.repo.TouchLastEdited(id, editorID)
	return s.repo.FindByID(id)
}

func (s *BookingService) SetSupervisor(id string, employeeID *string) (*model.Booking, error) {
	if err := s.ensureNotProjectLocked(id); err != nil {
		return nil, err
	}
	if employeeID != nil {
		employee, err := s.employees.FindByID(*employeeID)
		if err != nil || employee == nil || (employee.Role != "PROJECT_MANAGER" && !employee.IsLeader && !s.employees.HasOrgRole(employee.ID, "PROJECT_MANAGER")) {
			return nil, errors.New("يجب أن يكون تيم ليدر أو مدير مشاريع")
		}
	}
	if err := s.repo.SetSupervisor(id, employeeID); err != nil {
		return nil, err
	}
	return s.repo.FindByID(id)
}

func (s *BookingService) Start(id string) (*model.Booking, error) {
	if err := s.repo.StartWithResponseTime(id); err != nil {
		return nil, err
	}
	return s.repo.FindByID(id)
}

// StartWithToolsCheck تسجّل (لو انطلبت) لقطة الأدوات الشخصية الناقصة عند الموظف
// بلحظة استلامه الحجز، وبعدين تكمل نفس منطق Start العادي (تلف الدالة، ما تكررها).
// لو الموظف ماله أدوات شخصية مسجّلة أصلاً بالنظام، ما نسجل أي لقطة (نتجنب صف فاضي
// بلا فايدة) ونكمل الاستلام عادي — القرار: تخطي الفحص بالكامل بدل ما نجبر الموظف
// يواجه واجهة فاضية أو معطلة.
func (s *BookingService) StartWithToolsCheck(id, employeeID string, missingToolIDs []string) (*model.Booking, error) {
	if employeeID != "" && s.inventory != nil {
		allTools, err := s.inventory.ListPersonalTools(employeeID)
		if err == nil && len(allTools) > 0 && len(missingToolIDs) > 0 {
			missingTools, err := s.inventory.ListPersonalToolsByIDs(missingToolIDs)
			if err == nil && len(missingTools) > 0 {
				names := make([]string, 0, len(missingTools))
				for _, t := range missingTools {
					names = append(names, t.Name)
				}
				joined := strings.Join(names, "، ")
				_, _ = s.inventory.CreateBookingToolCheck(id, employeeID, &joined)
			}
		}
	}
	booking, err := s.Start(id)
	if err != nil {
		return nil, err
	}

	// إشارة تأخر الخروج — نفس حد DEPART الموجود بالخط الزمني (ساعة).
	// ⚠️ بلا موعد مجدول ما نگدر نحسب تأخير أصلاً، فالإشارة ما تنسجّل.
	if s.ai != nil && employeeID != "" && booking != nil && booking.ScheduledAt != nil && booking.StartedAt != nil {
		late := booking.StartedAt.Sub(*booking.ScheduledAt).Minutes()
		if int(late) > model.DelayDepartMinutes {
			if _, err := s.ai.RecordSignal(model.AiSignal{
				Kind:       model.AiSignalLateStart,
				EntityType: "BOOKING",
				EntityID:   id,
				EmployeeID: &employeeID,
			}); err != nil {
				log.Printf("[ai] تعذر تسجيل إشارة تأخر الخروج للحجز %s: %v", id, err)
			}
		}
	}
	return booking, nil
}

// MarkProjectExecution يفتح حجز المشاريع للتنسيق — تناديها خدمة
// المشاريع لما المشروع يوصل مرحلة التنفيذ.
func (s *BookingService) MarkProjectExecution(bookingID string) error {
	if err := s.repo.MarkProjectExecution(bookingID); err != nil {
		return err
	}
	b, err := s.repo.FindByID(bookingID)
	if err != nil || b == nil || s.notifications == nil {
		return nil
	}
	customerName := ""
	if b.Customer != nil {
		customerName = b.Customer.Name
	}
	// بدون الإشعار الحجز ينفتح بالسكوت والمنسّق ما يدري — يعني نفس
	// المشكلة القديمة بس بشكل ثاني.
	_ = s.notifications.CreateForRolesOrPermission([]string{"HR_COORDINATOR"}, "coordinator", "project_booking_ready",
		fmt.Sprintf("🏗️ حجز المشاريع %s (%s) وصل مرحلة التجهيز — جاهز للتنسيق بكادر الشد", b.Code, customerName))
	return nil
}

// ListToolChecks ترجّع لقطات الأدوات الناقصة المسجّلة عند استلام حجز معيّن.
func (s *BookingService) ListToolChecks(bookingID string) ([]model.BookingToolCheck, error) {
	if s.inventory == nil {
		return []model.BookingToolCheck{}, nil
	}
	return s.inventory.ListBookingToolChecks(bookingID)
}

// MarkConfirmationContacted تسجّل لحظة "تم" ضغطها الإداري بعد ما تواصل فعلاً مع
// الزبون قبل تثبيت الحجز — خطوة سابقة ومنفصلة عن Confirm نفسها، حتى يقدر المراقب
// (صلاحية crew_management) يدقق هل صار التواصل قبل التثبيت الفعلي أو لا.
// ReturnToCrew يرجّع حجز محوّل لإدارة المشاريع رجعة لكادر الشد، وينبّه
// إداري الكوادر إنه رجع له حتى ما يضيع بلا متابعة.
func (s *BookingService) ReturnToCrew(id string, note *string, byID string) (*model.Booking, error) {
	if err := s.repo.ReturnToCrew(id, note, byID); err != nil {
		return nil, err
	}
	// الحجز رجع لكادر الشد — ما يبقى عليه أثر مشروع انلغى
	_ = s.repo.ClearProjectExecution(id)
	booking, err := s.repo.FindByID(id)
	if err != nil {
		return nil, err
	}
	if booking != nil && s.notifications != nil {
		customerName := ""
		if booking.Customer != nil {
			customerName = booking.Customer.Name
		}
		reason := ""
		if note != nil && *note != "" {
			reason = " — السبب: " + *note
		}
		// (ع) 10-23: الإشعار لصاحب صلاحية التنسيق والمدير — چان لدور «إداري
		// الكوادر» بس، والي ينسّق بالصلاحية ما يدري، فالحجز يضيع.
		_ = s.notifications.CreateForRolesOrPermission([]string{"HR_COORDINATOR", "ADMIN", "OWNER"}, "coordinator", "booking_returned_to_crew",
			fmt.Sprintf("↩️ الحجز (%s) للزبون %s رجع من إدارة المشاريع لكادر الشد%s — بمحطة «رجعت من المشاريع» بالحجوزات",
				booking.Code, customerName, reason))
	}
	return booking, nil
}

func (s *BookingService) MarkConfirmationContacted(id, employeeID string) (*model.Booking, error) {
	if err := s.repo.MarkConfirmationContacted(id, employeeID); err != nil {
		return nil, err
	}
	return s.repo.FindByID(id)
}

// MarkArrived يسجّل وصول الفنيين لموقع الزبون — خطوة سابقة لبدء العمل، تُستخدم كبديل
// عن startedAt عند حساب عيّنات مدة العمل التاريخية لو لم يُضغط "بدأ العمل" بشكل منفصل.
func (s *BookingService) MarkArrived(id string) (*model.Booking, error) {
	if err := s.repo.MarkArrived(id); err != nil {
		return nil, err
	}
	return s.repo.FindByID(id)
}

// StopWork يوقف العمل بسبب مكتوب. السبب إجباري — «توقف» بلا سبب ما
// تنفع لا للمتابعة ولا للتقرير.
func (s *BookingService) StopWork(id, reason, employeeID string) (*model.Booking, error) {
	if strings.TrimSpace(reason) == "" {
		return nil, errors.New("سبب توقف العمل مطلوب")
	}
	if err := s.repo.StopWork(id, strings.TrimSpace(reason), employeeID); err != nil {
		return nil, err
	}
	// إشارة للتحليل: «ليش وقّف الشغل؟».
	//
	// ⚠️ تنسجّل وبس — التحليل يصير بالخلفية. ربط التحليل بهاي اللحظة
	// چان يخلي بطؤه (أو فشله) يعطّل موظف واقف بموقع الزبون.
	// ⚠️ وفشلها ما يرجّع خطأ: توقف العمل انحفظ فعلاً، وإفشال الطلب
	// بسبب إشارة تحليل يخلي الموظف يعيد المحاولة بلا فايدة.
	if s.ai != nil {
		if _, err := s.ai.RecordSignal(model.AiSignal{
			Kind:       model.AiSignalWorkStopped,
			EntityType: "BOOKING",
			EntityID:   id,
			EmployeeID: &employeeID,
		}); err != nil {
			log.Printf("[ai] تعذر تسجيل إشارة توقف العمل للحجز %s: %v", id, err)
		}
	}
	return s.repo.FindByID(id)
}

// ResumeWork يرجّع الحجز شغّال بعد ما ينحل سبب التوقف.
func (s *BookingService) ResumeWork(id string) (*model.Booking, error) {
	if err := s.repo.ResumeWork(id); err != nil {
		return nil, err
	}
	return s.repo.FindByID(id)
}

// MonitorPermChecker: صاحب صلاحية monitoring = مراقب — (ع) 10-16. يُربط بالـmain.
var MonitorPermChecker func(employeeID string) bool

// SetMaterialsReady يسمح فقط لتيم ليدر مسند لهذا الحجز (أو أدمن/مراقب) بتأكيد تجهيز
// المواد — لحظة الضغط تصير بداية عدّاد استجابة الفنيين.
func (s *BookingService) SetMaterialsReady(id, employeeID string) (*model.Booking, error) {
	employee, err := s.employees.FindByID(employeeID)
	if err != nil {
		return nil, err
	}
	if employee == nil {
		return nil, errors.New("الموظف غير موجود")
	}
	// ⚠️ **والحجز الي ماكو بيه ليدر يسوقه الفني المكلَّف**: (ع) «هذا
	// الحجز كله مابي ليدر، لازم فني واحد بس يشتغله، ينتضر شنو؟».
	// وبلا هالاستثناء الحجز **يوقف للأبد** — ماكو منو يأشّر تجهيز
	// المواد، والشاشة تگول «انتظر الليدر» وماكو ليدر ينتظره.
	//
	// ⚠️ والفحص على **الحجز** مو على الطالب: لو أكو ليدر مكلَّف وياه،
	// الترفيض يبقى وما ينسحب القرار من الليدر.
	isMon := employee.Role == "MONITOR" || (MonitorPermChecker != nil && MonitorPermChecker(employee.ID))
	if !employee.IsLeader && employee.Role != "ADMIN" && !isMon {
		solo := false
		if none, err := s.repo.HasNoLeader(id); err == nil && none {
			if assigned, err := s.repo.IsAssignedTo(id, employeeID); err == nil && assigned {
				solo = true
			}
		}
		if !solo {
			return nil, errors.New("هذا الإجراء يقتصر على تيم ليدر الفريق أو الإدارة")
		}
	}
	if err := s.repo.SetMaterialsReady(id, employeeID); err != nil {
		return nil, err
	}
	return s.repo.FindByID(id)
}

// requirePhotos (دازاي 11-06، فكرة ٤): «تم» ما يمشي قبل أقل عدد صور «بعد الشغل» تطلبه الخدمة.
func (s *BookingService) requirePhotos(id string) error {
	need, have, err := s.repo.PhotosShort(id)
	if err != nil || need == 0 || have >= need {
		return nil // خطأ القراءة ما يوقف الشغل
	}
	return fmt.Errorf("📷 هذه الخدمة تحتاج %d صور «بعد العمل» قبل «تم» — المرفوع %d", need, have)
}

func (s *BookingService) Complete(id string, req model.CompleteBookingRequest) (*model.Booking, error) {
	if req.AmountCollected != nil && *req.AmountCollected < 0 {
		return nil, errors.New("المبلغ المحصّل ما يصير يكون بالسالب")
	}
	if req.AdvancePaid != nil && *req.AdvancePaid < 0 {
		return nil, errors.New("الدفعة المقدمة ما يصير تكون بالسالب")
	}
	if err := model.CheckIQDPtr("المبلغ المحصّل", req.AmountCollected); err != nil {
		return nil, err
	}
	if err := model.CheckIQDPtr("الدفعة المقدمة", req.AdvancePaid); err != nil {
		return nil, err
	}
	if err := s.requirePhotos(id); err != nil {
		return nil, err
	}
	if err := s.repo.Complete(id, req); err != nil {
		return nil, err
	}
	booking, err := s.repo.FindByID(id)
	if err != nil {
		return nil, err
	}
	// يترحل الحجز تلقائياً لمهندس الجودة يتواصل مع الزبون ويتأكد ما اكو مشاكل —
	// فشل هذا الترحيل ما يوقف إكمال الحجز نفسه (ثانوي).
	if booking != nil {
		_ = s.qualityFollowUps.CreateForBooking(booking.ID, booking.CustomerID)
	}
	// بعد الإنجاز: المراقب يشوف شنو انعمل فعلاً قبل ما تصير فاتورة.
	if s.monitor != nil {
		// (11-13) الحجز العادي ما بيه مشرف — فالمسؤول الليدر (مسؤول المصاريف).
		owner := booking.ProjectSupervisorID
		if owner == nil {
			owner = booking.ExpenseResponsibleID
		}
		s.monitor.BookingStage(model.MonitorStageBookingAfterComplete, booking, "TECHNICIAN", owner)
	}

	// ⚠️ قصة «شغل انخلص» **لكل عضو بالكادر المكلَّف** — مو للّيدر بس.
	// الفهرس الفريد `(eventKind, eventId, recipientRef)` يخلي نفس
	// الحجز يوصل عدة أشخاص بلا تكرار على أي واحد منهم.
	//
	// ⚠️ وفشل هذا كله ما يمسّ إكمال الحجز: `Emit` ما ترجّع خطأ،
	// وفشل جلب الكادر ينسجّل ويُتجاوز.
	if s.stories != nil && booking != nil {
		if crew, err := s.repo.ListAssignments(booking.ID); err != nil {
			log.Printf("[booking] تعذر جلب الكادر لقصة الإنجاز: %v", err)
		} else {
			for _, a := range crew {
				if a.EmployeeID == "" {
					continue
				}
				s.stories.Emit(model.EmitStoryRequest{
					EventID:     booking.ID,
					EventKind:   model.StoryEventWorkCompleted,
					SenderName:  "النظام",
					RecipientID: a.EmployeeID,
					Payload: map[string]any{
						"title":  "انخلص شغل حجز " + booking.Code,
						"reason": "سُجّل الإنجاز — بقيت الأوراق (التقرير والفاتورة) قبل أن تنزل غرامة.",
						"link":   "/bookings",
					},
				})
			}
		}
	}
	return booking, nil
}

func (s *BookingService) Verify(id string) (*model.Booking, error) {
	if err := s.repo.Verify(id); err != nil {
		return nil, err
	}
	return s.repo.FindByID(id)
}

// Unverify يفتح الحجز للتدقيق من جديد — لمدير النظام حصراً.
func (s *BookingService) Unverify(id string) (*model.Booking, error) {
	if err := s.repo.Unverify(id); err != nil {
		return nil, err
	}
	return s.repo.FindByID(id)
}

// ═══ الأرشيف والتأجيل والانتظار ═══

// ListArchived الحجوزات المحذوفة — موجودة بالأرشيف مو ممحية.
func (s *BookingService) ListArchived(limit int) ([]model.Booking, error) {
	return s.repo.ListArchived(limit)
}

// Archive يحذف الحجز من الشاشات العاملة ويحفظه بالأرشيف.
func (s *BookingService) Archive(id, byEmployeeID, reason string) (*model.Booking, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, errors.New("سبب الحذف مطلوب")
	}
	if err := s.repo.Archive(id, byEmployeeID, reason); err != nil {
		return nil, err
	}
	return s.repo.FindByID(id)
}

// SetPartialJobLink يربط هذا الحجز بحجز آخر كإنجاز جزئي لنفس الشغلة
// (شغلة استوردت تاريخياً كصفوف منفصلة ليوم ١ ويوم ٢...). صاحب العمل
// يكتب كود الحجز الآخر الي يشوفه بالشاشة — نحل الكود لمعرّف حقيقي
// بلا تخمين، ونرفض لو ماكو حجز بهذا الكود أو لو حاول ربط الحجز بنفسه.
// كود فاضي = فك الربط.
func (s *BookingService) SetPartialJobLink(id, code string) (*model.Booking, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		if err := s.repo.SetPartialJobBookingID(id, nil); err != nil {
			return nil, err
		}
		return s.repo.FindByID(id)
	}
	target, err := s.repo.FindByCode(code)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, errors.New("كود الحجز \"" + code + "\" غير موجود بالنظام")
	}
	if target.ID == id {
		return nil, errors.New("لا يمكنك ربط الحجز بنفسه")
	}
	if err := s.repo.SetPartialJobBookingID(id, &target.ID); err != nil {
		return nil, err
	}
	return s.repo.FindByID(id)
}

// MarkAsSurveyRetroactively يأشّر حجزاً قديماً (فاته التصنيف وقت
// التنسيق) كـ«كشف» بأثر رجعي من شاشة تدقيق الحسابات، ويربطه فوراً
// بالحجز الحقيقي الي نتج عنه (لو موجود).
//
// ⚠️⚠️ **يتحقق من الكود قبل أي تعديل** — لا ينادي SetPartialJobLink
// بعد ChangeType: `ChangeType`/`SetPartialJobBookingID` نداءان
// منفصلان بلا معاملة مشتركة، فلو تحقّقنا من الكود **بعد** تغيير
// النوع ورفضناه (كود ذاتي أو غير موجود)، الحجز يضل معلَّماً «كشف»
// بلا رجوع رغم فشل الطلب كله ظاهرياً — بگ حقيقي طلع بالاختبار المحلي.
func (s *BookingService) MarkAsSurveyRetroactively(id, byEmployeeID, code string) (*model.Booking, error) {
	code = strings.TrimSpace(code)
	var targetID *string
	if code != "" {
		target, err := s.repo.FindByCode(code)
		if err != nil {
			return nil, err
		}
		if target == nil {
			return nil, errors.New("كود الحجز \"" + code + "\" غير موجود بالنظام")
		}
		if target.ID == id {
			return nil, errors.New("لا يمكنك ربط الحجز بنفسه")
		}
		targetID = &target.ID
	}
	if err := s.repo.ChangeType(id, "SURVEY", byEmployeeID); err != nil {
		return nil, err
	}
	if err := s.repo.SetPartialJobBookingID(id, targetID); err != nil {
		return nil, err
	}
	return s.repo.FindByID(id)
}

// Restore يرجّع حجز من الأرشيف للعمل.
func (s *BookingService) Restore(id string) (*model.Booking, error) {
	if err := s.repo.Restore(id); err != nil {
		return nil, err
	}
	return s.repo.FindByID(id)
}

// Postpone يأجّل موعد الحجز. الموعد يجي بتوقيت بغداد وينخزن عالمي —
// بدون التحويل الموعد يتقدم ثلاث ساعات كل ما ينحفظ.
func (s *BookingService) Postpone(id, newTime, reason, byEmployeeID string) (*model.Booking, error) {
	if err := s.ensureNotProjectLocked(id); err != nil {
		return nil, err
	}
	// الموعد اختياري: أكثر التأجيلات تصير والزبون ما محدّد متى يناسبه،
	// والإداري كان يضطر يحط تاريخ من راسه حتى يمرّر الشاشة — فيطلع
	// موعد كذب بالجدول والكادر يتحضّر لحجز ماكو.
	//
	// ⚠️ السبب يضل إجباري: «تأجل» بلا سبب ما تنفع لا للإحصاء ولا
	// للكادر الي راح يسأل ليش.
	newTime = strings.TrimSpace(newTime)
	if strings.TrimSpace(reason) == "" {
		return nil, errors.New("سبب التأجيل مطلوب")
	}
	if newTime != "" {
		newTime = timeutil.NormalizeCompanyLocal(newTime)
	}
	if err := s.repo.Postpone(id, newTime, reason, byEmployeeID); err != nil {
		return nil, err
	}
	booking, err := s.repo.FindByID(id)
	if err != nil {
		return nil, err
	}

	// إشارة تأجيل متكرر — أول تأجيل ظرف عادي، ثاني مرة يستاهل تحليل.
	// ⚠️ EmployeeID بس لمن مسجّل الحركة موجود — الحكم نفسه ما يلصق
	// تهمة بيه (شوف تعليق judgeRepeatPostpone).
	if s.ai != nil && booking != nil && booking.PostponeCount >= 2 {
		sig := model.AiSignal{
			Kind:       model.AiSignalRepeatPostpone,
			EntityType: "BOOKING",
			EntityID:   id,
		}
		if byEmployeeID != "" {
			sig.EmployeeID = &byEmployeeID
		}
		if _, err := s.ai.RecordSignal(sig); err != nil {
			log.Printf("[ai] تعذر تسجيل إشارة تأجيل متكرر للحجز %s: %v", id, err)
		}
	}
	return booking, nil
}

// ListPostponed الحجوزات المؤجلة بلا موعد — طابور قرارات الإداري.
func (s *BookingService) ListPostponed() ([]model.Booking, error) {
	return s.repo.ListPostponed()
}

// MarkWaiting يحط الحجز بحالة «في الانتظار»: يا اتصلنا وما رد، يا
// الزبون يستفسر ويرجعلنا خبر — و`kind` يفرّقهم.
func (s *BookingService) MarkWaiting(id, note, byEmployeeID, kind string) (*model.Booking, error) {
	if err := s.ensureNotProjectLocked(id); err != nil {
		return nil, err
	}
	if err := s.repo.MarkWaiting(id, note, byEmployeeID, kind); err != nil {
		return nil, err
	}
	return s.repo.FindByID(id)
}

// ListPaged صفحة وحدة من محطة — الفرز والعدّ بالسيرفر.
func (s *BookingService) ListPaged(q repository.BookingPageQuery) ([]model.Booking, int, error) {
	items, total, err := s.repo.ListPaged(q)
	if err == nil && (q.Bucket == "at_projects" || q.Bucket == "at_tech") {
		s.fillTracking(items, q.Bucket)
	}
	return items, total, err
}

// TechHandoverLimitDays (ع) 11-08: «خلي حد التقنيين يومين» — بعدها الحجز عند التقني يطلع متأخر.
const TechHandoverLimitDays = 2

// fillTracking (ع) 11-04: «من مشرف المشروع ينتقل من مرحلة لمرحلة يطلع وين واصل…
// حتى لا يضل متأخر». الحسبة بالأيام الكاملة من دخول المرحلة الحالية.
func (s *BookingService) fillTracking(items []model.Booking, bucket string) {
	now := time.Now()
	days := func(t time.Time) int { return int(now.Sub(t).Hours() / 24) }
	if bucket == "at_tech" {
		for i := range items {
			b := &items[i]
			if b.HandoverAt == nil {
				continue
			}
			d := days(*b.HandoverAt)
			b.Tracking = &model.BookingTracking{Kind: "TECH", Stage: "عند التقني", Since: *b.HandoverAt, Days: d, Limit: TechHandoverLimitDays, Late: d > TechHandoverLimitDays}
		}
		return
	}
	ids := make([]string, 0, len(items))
	for _, b := range items {
		ids = append(ids, b.ID)
	}
	stages, err := s.repo.ProjectStagesFor(ids)
	if err != nil {
		log.Printf("tracking: %v", err)
		return
	}
	lim := map[string]int{}
	if s.StageLimits != nil {
		lim = s.StageLimits()
	}
	for i := range items {
		st, ok := stages[items[i].ID]
		if !ok {
			// انرحّل وما انفتح مشروع بعد
			since := items[i].UpdatedAt
			d := days(since)
			items[i].Tracking = &model.BookingTracking{Kind: "PROJECT", Stage: "بانتظار فتح المشروع", Since: since, Days: d, Limit: 2, Late: d > 2}
			continue
		}
		l := lim[st.Stage]
		if l == 0 {
			l = 7 // نفس افتراض ماتركس المشاريع لمرحلة بلا عينات
		}
		d := days(st.Since)
		items[i].Tracking = &model.BookingTracking{Kind: "PROJECT", Stage: st.Stage, Since: st.Since, Days: d, Limit: l, Late: d > l}
	}
}

// LocateBookings «وين هذا الحجز؟» — يجاوب بالمحطة الي هو بيها.
func (s *BookingService) LocateBookings(term string) ([]repository.BookingLocation, error) {
	return s.repo.Locate(term)
}

// StationCounts عدّاد كل محطة — استعلام واحد.
func (s *BookingService) StationCounts() (map[string]int, error) {
	return s.repo.StationCounts()
}

// SettleLegacy تسوية إدارية لحجز قديم — «تم الإنجاز بدون تفاصيل».
func (s *BookingService) SettleLegacy(id, byEmployeeID, note string) (*model.Booking, error) {
	if err := s.repo.SettleLegacy(id, byEmployeeID, note); err != nil {
		return nil, err
	}
	return s.repo.FindByID(id)
}

// ResumeFromWaiting يرجّع الحجز من الانتظار — الزبون رد.
func (s *BookingService) ResumeFromWaiting(id string) (*model.Booking, error) {
	if err := s.repo.ResumeFromWaiting(id); err != nil {
		return nil, err
	}
	return s.repo.FindByID(id)
}

// ChangeType تغيير نوع الحجز — للمالك ومدير النظام (مقيّد بالراوتر).
// يرجّع الحجز بعد التغيير حتى الواجهة تحدّث الصف بلا إعادة تحميل.
func (s *BookingService) ChangeType(id, newType, byEmployeeID string) (*model.Booking, error) {
	if err := s.repo.ChangeType(id, newType, byEmployeeID); err != nil {
		return nil, err
	}
	return s.repo.FindByID(id)
}

// MarkInHouseDecor (12-06 بلاغ #73) يحوّل الحجز «عمل داخلي للديكور» أو يرجّعه — ويا السبب.
func (s *BookingService) MarkInHouseDecor(id string, on bool, reason, byEmployeeID string) (*model.Booking, error) {
	if err := s.repo.MarkInHouseDecor(id, on, reason, byEmployeeID); err != nil {
		return nil, err
	}
	return s.repo.FindByID(id)
}

// SendToSurvey الإداري، وهو يستلم حجز ممكن يصير مشروع، يطلّع ليدر
// يكشف على الموقع: الحجز يصير «كشف» (بلا فاتورة ولا عُدّة) وينكلّف
// الليدر بخانة الكادر الأولى — نفس مسار التكليف العادي، فمهمة الميدان
// وعدالة التوزيع يشتغلن بلا منطق جديد.
func (s *BookingService) SendToSurvey(id, leaderID, byEmployeeID string) (*model.Booking, error) {
	if leaderID == "" {
		return nil, errors.New("اختر الليدر الذي يخرج للكشف")
	}
	if err := s.ensureNotProjectLocked(id); err != nil {
		return nil, err
	}
	leader, err := s.employees.FindByID(leaderID)
	if err != nil || leader == nil {
		return nil, errors.New("الموظف غير موجود")
	}
	if !leader.IsLeader {
		return nil, errors.New("الكشف يطلعله ليدر")
	}
	if err := s.repo.ChangeType(id, "SURVEY", byEmployeeID); err != nil {
		return nil, err
	}
	return s.Assign(id, model.AssignBookingRequest{EmployeeID: leaderID, Role: "TECH_1"}, byEmployeeID)
}

// ═══ تتبّع المراحل ═══

// RecordCreator يسجّل منو أدخل الحجز — ينندى بعد الإنشاء مباشرة.
//
// ⚠️ منفصل عن Create مو معاه: Create عنده منادين آخرين (استيراد،
// مهام مجدولة) ما إلهم موظف، وتغيير توقيعه چان يفرض عليهم يمرّرون
// معرّفاً وهمياً — يعني ننسب الحجز لواحد ما أدخله.
//
// ⚠️ الفشل ما يوقف إنشاء الحجز: «منو أدخله» معلومة زينة، بس ضياعها
// ما يسوّي حجز الزبون ينرفض.
func (s *BookingService) RecordCreator(bookingID, employeeID string) {
	if bookingID == "" || employeeID == "" {
		return
	}
	_ = s.repo.SetCreatedBy(bookingID, employeeID)
}

// SetCrewNotes ملاحظة الإداري للكادر المنفّذ — يقراها الفريق بشاشته.
func (s *BookingService) SetCrewNotes(id, note, byEmployeeID string) (*model.Booking, error) {
	if err := s.repo.SetCrewNotes(id, note, byEmployeeID); err != nil {
		return nil, err
	}
	return s.repo.FindByID(id)
}

// SetProjectNotes ملاحظة الإداري لمدير المشاريع.
func (s *BookingService) SetProjectNotes(id, note, byEmployeeID string) (*model.Booking, error) {
	if err := s.repo.SetProjectNotes(id, note, byEmployeeID); err != nil {
		return nil, err
	}
	return s.repo.FindByID(id)
}

// Cancel إلغاء الحجز — السبب إجباري.
//
// ⚠️ «ملغى» بلا سبب ما تفيد أحد: المراقب ما يعرف ليش، والإحصائية ما
// تفرّق بين زبون بدّل رأيه وبين غلط منّا خسّرنا شغلاً.
func (s *BookingService) Cancel(id, reason, byEmployeeID string) (*model.Booking, error) {
	if strings.TrimSpace(reason) == "" {
		return nil, errors.New("سبب الإلغاء إجباري")
	}
	if err := s.ensureNotProjectLocked(id); err != nil {
		return nil, err
	}
	if err := s.repo.Cancel(id, strings.TrimSpace(reason), byEmployeeID); err != nil {
		return nil, err
	}
	b, err := s.repo.FindByID(id)
	// (11-15) الكادر المعيّن لازم يعرف إن الحجز انلغى — چان يبقى بمهامه ويمكن يطلع للزبون عالفاضي.
	if err == nil && b != nil && s.notifications != nil {
		crew, _ := s.repo.CrewIDs(id)
		seen := map[string]bool{byEmployeeID: true}
		for _, eid := range crew {
			if eid == "" || seen[eid] {
				continue
			}
			seen[eid] = true
			_ = s.notifications.Create(eid, "booking_cancelled",
				fmt.Sprintf("✖️ أُلغي الحجز %s — لا تخرج إليه. السبب: %s", b.Code, strings.TrimSpace(reason)))
		}
	}
	return b, err
}

// ListByStageBucket و StageBucketCounts — تمرير مباشر للمستودع.
func (s *BookingService) ListByStageBucket(bucket string, limit int) ([]model.Booking, error) {
	return s.repo.ListByStageBucket(bucket, limit)
}

func (s *BookingService) StageBucketCounts() (map[string]int, error) {
	return s.repo.StageBucketCounts()
}

// Get حجز واحد بمعرّفه — للمنادين الي يحتاجون النسخة المهدرجة
// (بالأسماء وسلّة المرحلة) بعد عملية كتابة.
// RecentDuplicate يرجّع حجز مطابق انحفظ قبل أقل من دقيقتين (أو "" إذا ماكو).
func (s *BookingService) RecentDuplicate(req model.CreateBookingRequest) string {
	sid := req.ServiceID
	if len(req.ServiceIDs) > 0 {
		sid = &req.ServiceIDs[0]
	}
	id, _ := s.repo.RecentDuplicate(req.CustomerID, sid, req.Address)
	return id
}

// CreateDecor حجز ديكور مربوط بحجز الشعبة: نفس الزبون والموقع، بخدمة ديكور،
// وموعده قبل الأب بيوم (BEFORE) أو بنفس موعده (WITH) إذا ما انطى موعد.
func (s *BookingService) CreateDecor(parentID, serviceID, timing string, scheduledAt *string, notes *string) (*model.Booking, error) {
	if timing != "BEFORE" && timing != "WITH" {
		return nil, errors.New("التوقيت يجب أن يكون «قبل» أو «مع الشعبة»")
	}
	if serviceID == "" {
		return nil, errors.New("اختار مهنة الديكور")
	}
	p, err := s.repo.FindByID(parentID)
	if err != nil || p == nil {
		return nil, errors.New("الحجز الأصلي غير موجود")
	}
	// (11-07) الموعد الي يكتبه الموظف بتوقيت بغداد — بلا التحويل ينخزن ٣ ساعات غلط (نفس SetSchedule)
	if scheduledAt != nil && *scheduledAt != "" {
		n := timeutil.NormalizeCompanyLocal(*scheduledAt)
		scheduledAt = &n
	}
	if scheduledAt == nil || *scheduledAt == "" {
		if p.ScheduledAt != nil {
			t := *p.ScheduledAt
			if timing == "BEFORE" {
				t = t.AddDate(0, 0, -1)
			}
			v := t.UTC().Format(time.RFC3339)
			scheduledAt = &v
		}
	}
	bt := "DECOR"
	req := model.CreateBookingRequest{
		CustomerID: p.CustomerID, ServiceIDs: []string{serviceID}, Notes: notes,
		Address: p.Address, MapLatitude: p.MapLatitude, MapLongitude: p.MapLongitude, LocationUrl: p.LocationUrl,
		BookingType: &bt,
	}
	b, err := s.Create(req)
	if err != nil {
		return nil, err
	}
	if err := s.repo.LinkDecor(b.ID, parentID, timing); err != nil {
		return nil, err
	}
	if scheduledAt != nil && *scheduledAt != "" {
		if err := s.repo.SetSchedule(b.ID, *scheduledAt); err != nil {
			return nil, err
		}
	}
	return s.repo.FindByID(b.ID)
}

// DecorChildren حجوزات الديكور المربوطة بهذا الحجز.
func (s *BookingService) DecorChildren(parentID string) ([]model.Booking, error) {
	return s.repo.DecorChildren(parentID)
}

func (s *BookingService) Get(id string) (*model.Booking, error) {
	return s.repo.FindByID(id)
}

// ListServicePaperworkByKind حجوزات خدماتي المنجزة مرشّحة بنوع الخدمة
// (جي بي اس / داش كام) — منتقي الربط بفاتورة الخدمة.
func (s *BookingService) ListServicePaperworkByKind(kind string) ([]model.Booking, error) {
	return s.repo.ListServicePaperworkByKind(kind, 0)
}

// ListInternal حجوزات الشغل داخل الشركة.
//
// partyEmployeeID فاضي = الكل (للي عنده رؤية شاملة)، ومملوء =
// حجوزاته هو وبس.
func (s *BookingService) ListInternal(status, partyEmployeeID string, limit int) ([]model.Booking, error) {
	return s.repo.ListInternal(status, partyEmployeeID, limit)
}

// Repo للقراءات البسيطة من الهاندلر (محطة «رجعت من المشاريع»).
func (s *BookingService) Repo() *repository.BookingRepository { return s.repo }
