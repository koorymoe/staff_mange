package service

import (
	"fmt"
	"log"
	"time"

	"staffmange-api/internal/model"
	"staffmange-api/internal/repository"
	"strings"
	"unicode/utf8"
)

// MonitorFeed يخلي خدمة الحجوزات وخدمة الفواتير تدزّ للمراقب بدون ما
// تعتمد على مستودعه — نفس أسلوب AssignmentBalanceChecker، حتى ما يصير
// اعتماد دائري ولا يوقف الشغل الأصلي لو انكسر شي بالمراقبة.
type MonitorFeed interface {
	BookingStage(stage string, b *model.Booking, ownerRole string, ownerEmployeeID *string)
	// ⚠️ `urgent` آخر معامل بقصد: كل النداءات القديمة تمرّر `false`
	// صراحةً، فما يصير صف يطلع عاجلاً بالغلط لأن أحد نسى معاملاً.
	InvoiceStage(stage, invoiceID, title, summary, ownerRole string, ownerEmployeeID *string, urgent bool)
	// Stage عام لبقية الأقسام (مشتريات، جودة، جي بي اس، طاقة شمسية) —
	// كلها نفس الشكل: عنوان وملخص ومنو صاحب الشغل.
	Stage(stage, entityType, entityID, title, summary, ownerRole string, ownerEmployeeID *string)
	// StageUrgent نفس Stage بس بعلم العجلة — لمحطات تحتاج ترتيب
	// بالخطورة (أحكام ماتركس مثلاً) بلا ما تلمس تواقيع Stage القديمة.
	StageUrgent(stage, entityType, entityID, title, summary, ownerRole string, ownerEmployeeID *string, urgent bool)
}

// MonitorReviewService صندوق المراقب — إضافة وقرار.
type MonitorReviewService struct {
	repo          *repository.MonitorReviewRepository
	employees     *repository.EmployeeRepository
	notifications *repository.NotificationRepository
}

func NewMonitorReviewService(
	repo *repository.MonitorReviewRepository,
	employees *repository.EmployeeRepository,
	notifications *repository.NotificationRepository,
) *MonitorReviewService {
	return &MonitorReviewService{repo: repo, employees: employees, notifications: notifications}
}

func (s *MonitorReviewService) List(stage, status, ownerRole string, limit int) ([]model.MonitorReview, error) {
	return s.repo.List(stage, status, ownerRole, limit)
}

func (s *MonitorReviewService) Counts() ([]model.MonitorInboxCount, error) {
	return s.repo.Counts()
}

func (s *MonitorReviewService) Cards() (model.MonitorInboxCards, error) {
	return s.repo.Cards()
}

// TrimmedMonitorStages محطات انشالت من صندوق المراقب — قرار (ع) 10-04:
// «نريد نبسط الشغل مانعقده». الشغل نفسه يصير عادي، بس ما ينكتب بند بالصندوق:
//   - المنظومة الشمسية والجهاز المسلّم: ما يحتاجهن.
//   - المادة المشتراة: تطلع بقصة الحجز (BookingTimelineService).
//   - تعديل مبالغ الفاتورة: ما يحتاجه هنا.
//   - حكم الجودة: مكانه «الجودة والشكاوى» بمكتب المراقب.
var TrimmedMonitorStages = map[string]bool{
	model.MonitorStageSolarQuoted: true, model.MonitorStageGpsDeviceDone: true,
	model.MonitorStageProcurementFulfilled: true, model.MonitorStageInvoiceAdjusted: true,
	model.MonitorStageQualityVerdict: true,
}

// BookingStage يدزّ حجز لمحطة مراقبة.
//
// الخطأ ينتسجّل وما ينرجّع: فشل صف مراقبة ما يصير يمنع تثبيت حجز.
func (s *MonitorReviewService) BookingStage(stage string, b *model.Booking, ownerRole string, ownerEmployeeID *string) {
	if b == nil || TrimmedMonitorStages[stage] {
		return
	}
	when := "بلا موعد"
	if b.ScheduledAt != nil {
		when = b.ScheduledAt.Add(3 * time.Hour).Format("2006-01-02 15:04") // بتوقيت بغداد
	}
	customer := ""
	if b.Customer != nil {
		customer = b.Customer.Name
	}
	err := s.repo.Enqueue(model.EnqueueMonitorReview{
		Stage:           stage,
		EntityType:      "BOOKING",
		EntityID:        b.ID,
		Title:           fmt.Sprintf("حجز %s — %s", b.Code, customer),
		Summary:         fmt.Sprintf("الموعد: %s • الحالة: %s", when, b.Status),
		OwnerRole:       ownerRole,
		OwnerEmployeeID: ownerEmployeeID,
	})
	if err != nil {
		log.Printf("[monitor] تعذر إضافة صف مراقبة للحجز %s: %v", b.ID, err)
	}
}

// Stage يدزّ أي شي ثاني لمحطة مراقبة — نفس منطق الحجز والفاتورة
// بالضبط، بس بلا معرفة بنوع الكيان.
func (s *MonitorReviewService) Stage(stage, entityType, entityID, title, summary, ownerRole string, ownerEmployeeID *string) {
	s.StageUrgent(stage, entityType, entityID, title, summary, ownerRole, ownerEmployeeID, false)
}

// StageUrgent نفس Stage بعلم العجلة — الصف العاجل يطلع أول المعلّق
// بإطار أحمر (آلية موجودة أصلاً لمحطة الفواتير).
func (s *MonitorReviewService) StageUrgent(stage, entityType, entityID, title, summary, ownerRole string, ownerEmployeeID *string, urgent bool) {
	if TrimmedMonitorStages[stage] {
		return
	}
	err := s.repo.Enqueue(model.EnqueueMonitorReview{
		Stage:           stage,
		EntityType:      entityType,
		EntityID:        entityID,
		Title:           title,
		Summary:         summary,
		OwnerRole:       ownerRole,
		OwnerEmployeeID: ownerEmployeeID,
		Urgent:          urgent,
	})
	if err != nil {
		log.Printf("[monitor] تعذر إضافة صف مراقبة (%s %s): %v", entityType, entityID, err)
	}
}

// InvoiceStage يدزّ فاتورة لمحطة مراقبة.
func (s *MonitorReviewService) InvoiceStage(stage, invoiceID, title, summary, ownerRole string, ownerEmployeeID *string, urgent bool) {
	if TrimmedMonitorStages[stage] {
		return
	}
	err := s.repo.Enqueue(model.EnqueueMonitorReview{
		Stage:           stage,
		EntityType:      "LEADER_INVOICE",
		EntityID:        invoiceID,
		Title:           title,
		Summary:         summary,
		OwnerRole:       ownerRole,
		OwnerEmployeeID: ownerEmployeeID,
		Urgent:          urgent,
	})
	if err != nil {
		log.Printf("[monitor] تعذر إضافة صف مراقبة للفاتورة %s: %v", invoiceID, err)
	}
}

// Decide قرار المراقب.
//
// «عندي ملاحظة» بدون نص ما تفيد أحد — الموظف الي توصله ما راح يعرف
// شنو يصلّح. فالنص إجباري بالتأشير، وبالحروف مو البايتات.
func (s *MonitorReviewService) Decide(id, monitorID string, req model.DecideMonitorReviewRequest) (*model.MonitorReview, error) {
	if req.Flag && utf8.RuneCountInString(strings.TrimSpace(req.Note)) < 5 {
		return nil, fmt.Errorf("اكتب الملاحظة — يجب أن يعرف الموظف ما الذي يصلحه")
	}
	row, err := s.repo.Decide(id, monitorID, req)
	if err != nil {
		return nil, err
	}
	if row.Status == model.MonitorStatusFlagged {
		s.notifyFlag(row)
	}
	return row, nil
}

// notifyFlag يوصّل الملاحظة لصاحب الشغل وللإدارة.
//
// بدون هذا، التأشير يبقى بشاشة المراقب بس — يعني نفس المشكلة القديمة
// بس بالاتجاه المعاكس.
func (s *MonitorReviewService) notifyFlag(row *model.MonitorReview) {
	msg := fmt.Sprintf("👁️ ملاحظة من المراقب على «%s» (%s): %s",
		row.Title, model.MonitorStageLabel(row.Stage), derefText(row.Note))

	if row.OwnerEmployeeID != nil {
		if err := s.notifications.Create(*row.OwnerEmployeeID, "monitor_flag", msg); err != nil {
			log.Printf("[monitor] تعذر إرسال إشعار الملاحظة للموظف: %v", err)
		}
	}
	// الإدارة تنبلغ دائماً: ملاحظة المراقب الي ما يشوفها المدير ما
	// تنفّذ، وتبقى بس تدوين.
	_ = s.notifications.CreateForRole("ADMIN", "monitor_flag", msg)
}

func derefText(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
