package service

import (
	"errors"
	"fmt"
	"log"
	"strings"
	"unicode/utf8"

	"github.com/lib/pq"

	"staffmange-api/internal/model"
	"staffmange-api/internal/repository"
)

var projectStages = []string{
	"1. اتصال بالزبون",
	"2. مرحلة الكشف",
	"3. عرض السعر",
	// (ع) 10-17: الزبون يرجع يتفاوض أو تتغيّر الكميات — المشروع يرجع للتسعير بوضوح
	ProjectRepricingStage,
	"4. العقد",
	ProjectMediaStage,
	// (ع) 10-31: تجهيز المنتجات ورا توقيع العقد وقبل التنفيذ، والتسليم والاستلام ورا التنفيذ
	ProjectPrepareStage,
	ProjectExecutionStage,
	ProjectHandoverStage,
	"✅ مكتمل",
	"❌ مرفوض",
}

// ProjectExecutionStage المرحلة الي تفتح الحجز عند إداري الحجوزات:
// خلصت إجراءات المشروع (اتصال، كشف، عرض سعر، عقد) وصار جاهز للتنفيذ،
// و**نفس كادر الشد** هو الي راح ينفّذ — فيرجع للتنسيق العادي.
const ProjectExecutionStage = "6. البدء بالتنفيذ"

// ProjectPrepareStage (ع) 10-31: تجهيز المنتجات — ورا العقد وقبل التنفيذ (كانت «٦. شراء مواد المشروع»).
const ProjectPrepareStage = "5. تجهيز المنتجات"

// ProjectHandoverStage (ع) 10-31: التسليم والاستلام — ورا التنفيذ وقبل الإكمال.
const ProjectHandoverStage = "7. التسليم والاستلام"

// ProjectMediaStage قرار (ع) 10-05: قبل التنفيذ المشروع يتحوّل للإعلام حتى يصوّرون الشغل.
const ProjectMediaStage = "📸 الإعلام"

// ProjectRepricingStage (ع) 10-17: «حالة إعادة التسعير» — مرحلة متابَعة مثل غيرها.
const ProjectRepricingStage = "🔁 إعادة التسعير"

// stageUnlocksBooking المكتمل يفتح بعد، لو المشروع قفز المرحلة.
func stageUnlocksBooking(stage string) bool {
	// (بلاغ #50 — دازاي 11-18، خيار B) المنسّق يستلم الحجز كامل من «تجهيز المنتجات»:
	// يحدد الموعد والكادر وكل شي وهو بعده بالتجهيز. التسليم ورا التنفيذ يبقيه مفتوح.
	return stage == ProjectPrepareStage || stage == ProjectExecutionStage || stage == ProjectHandoverStage || stage == "✅ مكتمل"
}

// BookingUnlocker يخلي خدمة المشاريع تفتح الحجز بدون ما تعتمد على
// خدمة الحجوزات كاملة — نفس أسلوب بقية الحقن بالمشروع.
type BookingUnlocker interface {
	MarkProjectExecution(bookingID string) error
}

type ProjectService struct {
	repo *repository.ProjectRepository
	// bookings يُحقن من main — يفتح الحجز لما المشروع يوصل التنفيذ
	bookings BookingUnlocker
	// vipRepo يُحقن من main — أي مشروع ينضاف يرحّل صاحبه للشخصيات المهمة
	vipRepo      *repository.VipCustomerRepository
	customerRepo *repository.CustomerRepository
	// money فلوس المشروع — المشروع ما يكتمل بدون ما تنسجّل (قرار (ع) 10-06).
	money *repository.ProjectPaymentRepository
}

// SetPaymentChecker يربط دفعات المشاريع بقفل الإكمال.
func (s *ProjectService) SetPaymentChecker(r *repository.ProjectPaymentRepository) { s.money = r }

// ProjectCompletionBlock سبب منع إكمال المشروع بسبب الفلوس ("" = يمشي).
// «مينتهي المشروع بدون ميكتبون» — الموظفين لازم يسجّلون الدفعات بأنفسهم.
func ProjectCompletionBlock(value *float64, paid float64, payments int, unpaidNote string) string {
	switch {
	case value == nil || *value <= 0:
		return "سجّل قيمة العقد من «💰 الدفعات» قبل ما يكتمل المشروع."
	case payments == 0:
		return "لا توجد أي دفعة مسجّلة على هذا المشروع — سجّل المبالغ المقبوضة من «💰 الدفعات» قبل اكتماله."
	case paid < *value && strings.TrimSpace(unpaidNote) == "":
		return fmt.Sprintf("متبقٍّ %s لم يُسجَّل — سجّل الدفعة، أو اكتب سبب وجود المتبقي.", fmtIQD(*value-paid))
	}
	return ""
}

func NewProjectService(repo *repository.ProjectRepository) *ProjectService {
	return &ProjectService{repo: repo}
}

// SetVipRepositories يربط ترحيل الشخصيات المهمة (يُنادى من main).
func (s *ProjectService) SetVipRepositories(vip *repository.VipCustomerRepository, customers *repository.CustomerRepository) {
	s.vipRepo = vip
	s.customerRepo = customers
}

// markProjectOwnerAsVip يرحّل صاحب المشروع للشخصيات المهمة.
//
// الناس الي يطلبون مشاريع دائماً ناس مهمين — فما ننتظر أحد يعلّمهم يدوياً.
// نلاقي الزبون من الحجز المرتبط، وإذا ماكو حجز نلاقيه (أو ننشئه) بالهاتف.
// فشل الترحيل ما يفشّل إنشاء المشروع — المشروع أهم.
func (s *ProjectService) markProjectOwnerAsVip(p *model.Project, createdBy *string) {
	if s.vipRepo == nil || s.customerRepo == nil || createdBy == nil || *createdBy == "" {
		return
	}
	customerID := ""
	if p.BookingID != nil && *p.BookingID != "" {
		if id, err := s.repo.CustomerIDForBooking(*p.BookingID); err == nil {
			customerID = id
		}
	}
	if customerID == "" && p.Phone != nil && *p.Phone != "" {
		if c, err := s.customerRepo.FindOrCreateByPhone(*p.Phone, p.Name); err == nil && c != nil {
			customerID = c.ID
		} else if err != nil {
			log.Printf("ترحيل VIP للمشروع %s: تعذر إيجاد/إنشاء الزبون: %v", p.Code, err)
		}
	}
	if customerID == "" {
		return
	}
	// المنصب: الشخص المرجعي بالمشروع هو أقرب شي عندنا لمنصب الزبون
	if err := s.vipRepo.MarkFromProject(p.ID, customerID, p.Name, p.RefPerson, *createdBy); err != nil {
		log.Printf("ترحيل VIP للمشروع %s: %v", p.Code, err)
	}
}

func computeProjectStats(projects []model.Project) model.ProjectStats {
	var stats model.ProjectStats
	for _, p := range projects {
		// مطابقة بالاسم الكامل: البحث بجزء من الاسم كان يفوّت مراحل (إعادة التسعير ما بيها «سعر» متصلة)
		switch p.Stage {
		case "1. اتصال بالزبون":
			stats.Contact++
		case "2. مرحلة الكشف":
			stats.Survey++
		case "3. عرض السعر", ProjectRepricingStage:
			stats.Price++
		case "4. العقد":
			stats.Contract++
		case ProjectMediaStage:
			stats.Media++
		case ProjectPrepareStage:
			stats.Prepare++
		case ProjectExecutionStage:
			stats.Execute++
		case ProjectHandoverStage:
			stats.Handover++
		case "✅ مكتمل":
			stats.Done++
		case "❌ مرفوض":
			stats.Rejected++
		}
	}
	return stats
}

func (s *ProjectService) List() (*model.ProjectListResponse, error) {
	projects, err := s.repo.List()
	if err != nil {
		return nil, err
	}
	return &model.ProjectListResponse{
		Projects: projects,
		Stats:    computeProjectStats(projects),
		Stages:   projectStages,
	}, nil
}

// ListDelegatedTo مشاريع مُسلَّمة لموظف معيّن — نفس شكل القائمة العامة (مع
// إحصائياتها والمراحل) حتى الواجهة تعرضها بنفس طريقة إدارة المشاريع بالضبط.
func (s *ProjectService) ListDelegatedTo(employeeID string) (*model.ProjectListResponse, error) {
	projects, err := s.repo.ListDelegatedTo(employeeID)
	if err != nil {
		return nil, err
	}
	return &model.ProjectListResponse{
		Projects: projects,
		Stats:    computeProjectStats(projects),
		Stages:   projectStages,
	}, nil
}

// Statistics إحصائيات المشاريع الكاملة: نظرة عامة + سطر لكل مشروع بقيمته +
// سطر لكل موظف يبيّن دوره الفعلي (أضاف / طلع كشف / كان مسؤول / استلم مشروع).
func (s *ProjectService) Statistics() (*model.ProjectStatisticsResponse, error) {
	projects, err := s.repo.ProjectValueRows()
	if err != nil {
		return nil, err
	}
	employees, err := s.repo.ProjectEmployeeStats()
	if err != nil {
		return nil, err
	}

	ov := model.ProjectStatisticsOverview{TotalProjects: len(projects)}
	for _, p := range projects {
		rejected := strings.Contains(p.Stage, "مرفوض")
		// قيمة العقد: السعر المكتوب، وإذا ماكو فصافي عرض السعر — والمرفوض ما ينحسب
		if !rejected {
			if p.PriceValue != nil {
				ov.TotalValue += *p.PriceValue
				ov.PricedProjects++
			} else if p.QuotedAmount != nil {
				ov.TotalValue += *p.QuotedAmount
				ov.PricedProjects++
			}
		}
		// الفلوس: المستلم فعلاً من الدفعات
		val := p.PaidAmount
		ov.ReceivedTotal += p.PaidAmount
		ov.UnverifiedTotal += p.UnverifiedAmount
		if p.PaidAmount > 0 {
			ov.PaidProjects++
		}
		if p.DelegatedToName != nil {
			ov.DelegatedCount++
		}
		if p.HasSurvey {
			ov.SurveysFilled++
		}
		switch {
		case strings.Contains(p.Stage, "مكتمل"):
			ov.CompletedCount++
			ov.CompletedValue += val
		case strings.Contains(p.Stage, "مرفوض"):
			ov.RejectedCount++
		default:
			ov.ActiveCount++
			ov.InProgressValue += val
		}
	}
	if ov.PricedProjects > 0 {
		ov.AverageValue = ov.TotalValue / float64(ov.PricedProjects)
	}
	ov.VerifiedTotal = ov.ReceivedTotal - ov.UnverifiedTotal
	if ov.PaidProjects > 0 {
		ov.AverageReceived = ov.ReceivedTotal / float64(ov.PaidProjects)
	}
	// نعيد استخدام نفس دالة توزيع المراحل المستخدمة بصفحة المشاريع حتى
	// الرقمين ما يختلفون بين الصفحتين
	stageSource := make([]model.Project, 0, len(projects))
	for _, p := range projects {
		stageSource = append(stageSource, model.Project{Stage: p.Stage})
	}
	ov.StageBreakdown = computeProjectStats(stageSource)

	return &model.ProjectStatisticsResponse{
		Overview:  ov,
		Projects:  projects,
		Employees: employees,
	}, nil
}

// Delegate يسلّم المشروع لموظف، أو يسحب التسليم لو employeeID فاضي.
func (s *ProjectService) Delegate(projectID, employeeID string, byEmployeeID *string, note string) (*model.Project, error) {
	var target *string
	if employeeID != "" {
		target = &employeeID
	}
	return s.repo.Delegate(projectID, target, byEmployeeID, note)
}

// IsDelegatedTo يفحص ملكية التوجيه — يستعملها الراوت قبل ما يسمح بالتعديل.
func (s *ProjectService) IsDelegatedTo(projectID, employeeID string) (bool, error) {
	return s.repo.IsDelegatedTo(projectID, employeeID)
}

// DelegationLog سجل التسليم لمشروع معيّن أو للكل.
func (s *ProjectService) DelegationLog(projectID string) ([]model.ProjectDelegationLogEntry, error) {
	return s.repo.DelegationLog(projectID)
}

func (s *ProjectService) Create(req model.CreateProjectRequest, createdBy *string) (*model.Project, error) {
	if req.Name == "" {
		return nil, errors.New("اسم المؤسسة مطلوب")
	}
	priority := "عادي"
	if req.Priority != nil {
		priority = *req.Priority
	}

	// الكود يُبنى من أكبر رقم موجود مو من عدد الصفوف، ومع ذلك يبقى احتمال تضارب
	// لو موظفين ضافوا مشروع بنفس اللحظة — فنعيد المحاولة عدة مرات على خطأ
	// التكرار (23505) بدل ما نطلّع الخطأ بوجه المستخدم.
	// (11-13) حجز واحد = مشروع واحد. الواجهة بس چانت تمنع، والضغط مرتين (أو
	// شاشتين) يطلّع PRJ-0001 وPRJ-0002 لنفس الحجز.
	if req.BookingID != nil && *req.BookingID != "" {
		if taken, err := s.repo.BookingHasProject(*req.BookingID); err != nil {
			return nil, err
		} else if taken {
			return nil, errors.New("هذا الحجز إله مشروع من قبل")
		}
	}
	// (12-04 بلاغ #67) اقتراح الشخص الي يتوجّه إله المشروع — اقتراح بس: ما يوجّه
	// المشروع ولا يعطي صلاحية؛ الإدارة تختار بـ«توجيه المشروع» (الاقتراح يطلعلها هناك).
	sugID := emptyToNil(req.SuggestedDelegateID)
	var sugNote *string
	if sugID != nil {
		ok, err := s.repo.ActiveEmployee(*sugID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, errors.New("الموظف المقترح غير موجود أو غير فعّال")
		}
		if req.SuggestedDelegateNote != nil {
			if n := strings.TrimSpace(*req.SuggestedDelegateNote); n != "" {
				if utf8.RuneCountInString(n) > 500 {
					return nil, errors.New("ملاحظة الاقتراح طويلة (حتى 500 حرف)")
				}
				sugNote = &n
			}
		}
	}
	next, err := s.repo.NextCodeNumber()
	if err != nil {
		return nil, err
	}
	var lastErr error
	for attempt := 0; attempt < 10; attempt++ {
		code := fmt.Sprintf("PRJ-%04d", next+attempt)
		p, err := s.repo.Create(code, req.Name, req.Rep, req.Phone, req.Location, req.MapLatitude, req.MapLongitude, req.WorkType, req.RefPerson, priority, req.DeliveryDate, req.BookingID,
			emptyToNil(req.ResponsibleEmployeeID), emptyToNil(req.SurveyorEmployeeID), req.LocationUrl, createdBy, sugID, sugNote)
		if err == nil {
			s.markProjectOwnerAsVip(p, createdBy)
			// مشروع ينفتح مباشرة بمرحلة التنفيذ (مثلاً شغل بديت
			// بيه فعلاً وتنسجّل بعدين) لازم يفتح حجزه هو بعد —
			// وإلا يبقى مقفل ومحد يلاحظ.
			s.unlockBookingIfExecuting(p)
			return p, nil
		}
		lastErr = err
		if !isDuplicateKeyErr(err) {
			return nil, err
		}
	}
	return nil, lastErr
}

// isDuplicateKeyErr يميّز خطأ تكرار المفتاح الفريد بـPostgres (SQLSTATE 23505).
func isDuplicateKeyErr(err error) bool {
	if err == nil {
		return false
	}
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		return pqErr.Code == "23505"
	}
	return strings.Contains(err.Error(), "23505")
}

// emptyToNil يحوّل "" لـnil حتى لا نحاول نخزن سترنغ فاضي بعمود مفتاح أجنبي
// (الواجهة ترسل "" لما المستخدم ما يختار موظف من القائمة المنسدلة).
func emptyToNil(v *string) *string {
	if v == nil || *v == "" {
		return nil
	}
	return v
}

func (s *ProjectService) Get(id string) (*model.Project, error) {
	return s.repo.GetByID(id)
}

func (s *ProjectService) Update(id string, req model.UpdateProjectRequest) (*model.Project, error) {
	req.ResponsibleEmployeeID = emptyToNil(req.ResponsibleEmployeeID)
	req.SurveyorEmployeeID = emptyToNil(req.SurveyorEmployeeID)
	if s.money != nil && req.Stage != nil && strings.Contains(*req.Stage, "مكتمل") {
		if cur, err := s.repo.GetByID(id); err == nil && cur != nil && !strings.Contains(cur.Stage, "مكتمل") {
			m, err := s.money.Money(id)
			if err != nil {
				return nil, errors.New("تعذر فحص فلوس المشروع")
			}
			note := ""
			if req.UnpaidNote != nil {
				note = *req.UnpaidNote
			}
			if why := ProjectCompletionBlock(m.ContractValue, m.Paid, m.Payments, note); why != "" {
				return nil, errors.New(why)
			}
			if m.ContractValue != nil && m.Paid < *m.ContractValue {
				line := fmt.Sprintf("اكتمل وباقي %s: %s", fmtIQD(*m.ContractValue-m.Paid), strings.TrimSpace(note))
				if req.Task != nil && *req.Task != "" {
					line = *req.Task + " | " + line
				}
				req.Task = &line
			}
		}
	}
	p, err := s.repo.Update(id, req)
	if err != nil {
		return nil, err
	}
	// وصول المشروع للتنفيذ يفتح حجزه عند إداري الحجوزات. الفشل هنا ما
	// يرجّع خطأ — تحديث المشروع نجح فعلاً، وما يصير نرجّع فشل ونخلي
	// مدير المشاريع يعيد المحاولة ويغيّر المرحلة مرتين.
	// ⚠️ نعتمد مرحلة المشروع **بعد** التحديث مو `req.Stage` بس.
	//
	// كان الشرط يطلب إن الطلب نفسه يحمل المرحلة — يعني مشروع واصل
	// «٥. البدء بالتنفيذ» ينتحدث بأي شي ثاني (رقم هاتف، مسؤول) بلا
	// ما يرسل `stage`، فالحجز **يبقى مقفل للأبد** وإداري الحجوزات
	// ما يكدر ينسّقه أبداً وما يعرف ليش.
	s.unlockBookingIfExecuting(p)
	return p, nil
}

// unlockBookingIfExecuting يفتح حجز المشروع إذا وصل مرحلة التنفيذ.
//
// الفشل ما يرجّع خطأ — العملية الأصلية (إنشاء/تحديث المشروع) نجحت
// فعلاً، وما يصير نرجّع فشل ونخلي مدير المشاريع يعيدها مرتين.
func (s *ProjectService) unlockBookingIfExecuting(p *model.Project) {
	if s.bookings == nil || p == nil || p.BookingID == nil || *p.BookingID == "" {
		return
	}
	if !stageUnlocksBooking(p.Stage) {
		return
	}
	if err := s.bookings.MarkProjectExecution(*p.BookingID); err != nil {
		log.Printf("[project] تعذر فتح حجز المشروع %s: %v", p.ID, err)
	}
}

// SetBookingUnlocker يربط فتح الحجز (يُنادى من main) — بعد البناء حتى
// ما يصير اعتماد دائري بين خدمة المشاريع وخدمة الحجوزات.
func (s *ProjectService) SetBookingUnlocker(b BookingUnlocker) { s.bookings = b }

func (s *ProjectService) Delete(id string) error {
	return s.repo.Delete(id)
}

// PurgeRejected يحذف المشروع المرفوض نهائياً بسبب، ونسخته تبقى بالأرشيف.
func (s *ProjectService) PurgeRejected(id, byID, reason string) (string, error) {
	return s.repo.PurgeRejected(id, byID, reason)
}

// Restore يرجّع المشروع المرفوض لمرحلته قبل الرفض.
func (s *ProjectService) Restore(id, byID, reason string) (string, error) {
	return s.repo.Restore(id, byID, reason)
}

// FillInfo يكمّل السعر والمسؤول من شاشة الإحصائيات.
func (s *ProjectService) FillInfo(id, byID string, price, responsibleID *string) error {
	return s.repo.FillInfo(id, byID, price, responsibleID)
}
