package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"staffmange-api/internal/model"
)

// ═══ ترحيل الحجز للتقني (قرار (ع) 10-07) ═══
// الإداري يتواصل ويا الزبون، وإذا المشكلة ما يعرفون الفنيين يحلّوها يرحّل
// الحجز لتقني أو مسؤول خدمة. من هنا الحجز برقبة التقني: يتواصل ويا الزبون
// مرة ثانية، يكتب الكشف، ويعالج بنفسه — أو يطلب طاقم من الإداريين.

var ErrNotHandoverOwner = errors.New("هذا الحجز ليس مرحّلاً إليك")

func (s *BookingService) Handover(id, toID, reason, byID string) (*model.Booking, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, errors.New("اكتب مشكلة الزبون ولماذا ترحّله إلى التقني")
	}
	b, err := s.repo.FindByID(id)
	if err != nil || b == nil {
		return nil, errors.New("الحجز غير موجود")
	}
	if b.Status == "COMPLETED" || b.Status == "CANCELLED" {
		return nil, errors.New("الحجز مخلّص أو ملغي — ما ينرحّل")
	}
	if err := s.ensureNotProjectLocked(id); err != nil {
		return nil, err
	}
	if b.ConfirmationContactedAt == nil {
		return nil, errors.New("تواصل مع الزبون أولاً واضغط «تواصلت مع الزبون»، ثم رحّله")
	}
	if !s.employees.IsHandoverTarget(toID) {
		return nil, errors.New("اختر تقنياً أو مسؤول خدمة (لا فنياً ميدانياً)")
	}
	if err := s.repo.Handover(id, toID, byID, reason); err != nil {
		return nil, err
	}
	if s.notifications != nil {
		_ = s.notifications.Create(toID, "booking_handover",
			fmt.Sprintf("🛠️ رُحّل إليك الحجز %s — أصبح على عاتقك. تواصل مع الزبون، واكتب الكشف، وعالج. المشكلة: %s", b.Code, reason))
	}
	return s.repo.FindByID(id)
}

// handoverOwned يرجّع الحجز إذا مرحّل لهالموظف وبعده مفتوح.
func (s *BookingService) handoverOwned(id, empID string) (*model.Booking, error) {
	b, err := s.repo.FindByID(id)
	if err != nil || b == nil {
		return nil, errors.New("الحجز غير موجود")
	}
	if b.HandoverToID == nil || *b.HandoverToID != empID {
		return nil, ErrNotHandoverOwner
	}
	if b.Status == "COMPLETED" || b.Status == "CANCELLED" {
		return nil, errors.New("الحجز مخلّص أو ملغي")
	}
	return b, nil
}

// TechContacted (ك 11-23) «تم الاتصال» + ملاحظة التقني (اتصل وما رد…) — التقرير يوصل للمراقب
// ومدراء العمليات والإدارة ونوابهم.
func (s *BookingService) TechContacted(id, empID, note string) (*model.Booking, error) {
	note = strings.TrimSpace(note)
	if len([]rune(note)) < 3 {
		return nil, errors.New("اكتب ملاحظة الاتصال (مثلاً: اتصلت وما رد)")
	}
	b, err := s.handoverOwned(id, empID)
	if err != nil {
		return nil, err
	}
	if err := s.repo.TechContacted(id, note); err != nil {
		return nil, err
	}
	s.reportTechContact(b, empID, note)
	return s.repo.FindByID(id)
}

// reportTechContact يوصل تقرير الاتصال للمراقب ومدراء العمليات والإدارة ونوابهم.
func (s *BookingService) reportTechContact(b *model.Booking, empID, note string) {
	if s.notifications == nil {
		return
	}
	var who string
	if e, _ := s.employees.FindByID(empID); e != nil {
		who = e.Name
	}
	_ = s.notifications.CreateForTechContactWatchers("tech_contact_report",
		fmt.Sprintf("☎️ تقرير اتصال — %s · الحجز %s: %s", who, b.Code, note), empID)
}

// markContactAttempt (ك 11-23) «الزبون ما رد» و«يرجع خبر» و«أجّل» = التقني اتصل وكتب ملاحظة،
// فتنحسب تقرير اتصال (ما ينخصم عليه ولا يبقى الرقم الأحمر). أول مرة بس.
func (s *BookingService) markContactAttempt(b *model.Booking, empID, note string) {
	if b.TechContactedAt != nil {
		return
	}
	if err := s.repo.TechContacted(b.ID, note); err == nil {
		s.reportTechContact(b, empID, note)
	}
}

func (s *BookingService) TechDiagnose(id, empID, diagnosis string) (*model.Booking, error) {
	diagnosis = strings.TrimSpace(diagnosis)
	if len([]rune(diagnosis)) < 10 {
		return nil, errors.New("اكتب الكشف بالتفصيل: ما المشكلة وما الحل")
	}
	b, err := s.handoverOwned(id, empID)
	if err != nil {
		return nil, err
	}
	if b.TechDecision == nil || *b.TechDecision != "VISIT" {
		return nil, errors.New("حدد أولاً: حُلّت بالهاتف أم تحتاج زيارة")
	}
	if b.TechVisitedAt == nil {
		return nil, errors.New("سجّل وصولك إلى الزبون أولاً، ثم اكتب الكشف")
	}
	if err := s.repo.TechDiagnose(id, diagnosis); err != nil {
		return nil, err
	}
	return s.repo.FindByID(id)
}

func (s *BookingService) TechRequestCrew(id, empID, note string) (*model.Booking, error) {
	b, err := s.handoverOwned(id, empID)
	if err != nil {
		return nil, err
	}
	if b.TechDiagnosedAt == nil {
		return nil, errors.New("اكتب الكشف أولاً ليعرف الطاقم ما المشكلة")
	}
	if err := s.repo.TechRequestCrew(id); err != nil {
		return nil, err
	}
	if s.notifications != nil {
		msg := fmt.Sprintf("👷 التقني يطلب طاقم للحجز %s. الكشف: %s", b.Code, *b.TechDiagnosis)
		if n := strings.TrimSpace(note); n != "" {
			msg += " — " + n
		}
		_ = s.notifications.CreateForRolesOrPermission([]string{"HR_COORDINATOR"}, "coordinator", "booking_tech_crew", msg)
	}
	return s.repo.FindByID(id)
}

func (s *BookingService) TechResolve(id, empID, notes string) (*model.Booking, error) {
	notes = strings.TrimSpace(notes)
	if notes == "" {
		return nil, errors.New("اكتب كيف حُلّت المشكلة")
	}
	b, err := s.handoverOwned(id, empID)
	if err != nil {
		return nil, err
	}
	if b.TechDiagnosedAt == nil {
		return nil, errors.New("اكتب الكشف أول")
	}
	// (11-13) طلب كادر وانعيّن = الحجز صار بطريق الكادر؛ التقني ما يسكّره من
	// يمّه — چان ينغلق «منجز» والكادر المعيّن ما يگدر يبدي.
	if b.TechCrewRequestedAt != nil && len(b.Assignments) > 0 {
		return nil, errors.New("طُلب لهذا الحجز كادر وعُيّن — يُنجَز من الكادر")
	}
	if err := s.requirePhotos(id); err != nil {
		return nil, err
	}
	if err := s.repo.TechResolve(id, notes); err != nil {
		return nil, err
	}
	// مثل أي حجز يخلص: الجودة تتصل بالزبون تتأكد انحلّت.
	if s.qualityFollowUps != nil {
		_ = s.qualityFollowUps.CreateForBooking(b.ID, b.CustomerID)
	}
	// (دازاي 10-28) حجز مرحّل خلص بشغل (مو بالتلفون) = إله فاتورة على التقني.
	// طلب الكادر يخلص بطريق الكادر العادي، والليدر يكتبها هناك.
	if s.notifications != nil && (b.TechDecision == nil || *b.TechDecision != "PHONE") && b.TechCrewRequestedAt == nil {
		_ = s.notifications.Create(empID, "handover_invoice",
			"🧾 حجز "+b.Code+" خلص — اكتب فاتورته من «فواتير حجوزاتي المرحّلة».")
	}
	return s.repo.FindByID(id)
}

func (s *BookingService) HandoverCandidates() ([]model.EmployeeBrief, error) {
	return s.employees.HandoverCandidates()
}

// TechDecide بعد التواصل (قرار (ع) 10-07): PHONE = انحلّت بالتلفون (يكتب شلون
// ويتسكّر الحجز)، VISIT = يحتاج كشف/زيارة ويحدد موعد. visitAt بتوقيت بغداد
// «2006-01-02T15:04» أو RFC3339.
func (s *BookingService) TechDecide(id, empID, decision, text, visitAt string) (*model.Booking, error) {
	b, err := s.handoverOwned(id, empID)
	if err != nil {
		return nil, err
	}
	if b.TechContactedAt == nil {
		return nil, errors.New("تواصل مع الزبون أولاً")
	}
	text = strings.TrimSpace(text)
	switch decision {
	case "PHONE":
		if len([]rune(text)) < 10 {
			return nil, errors.New("اكتب كيف حُلّت بالهاتف (ما المشكلة وماذا فعلت)")
		}
		if err := s.repo.TechDecide(id, "PHONE", nil); err != nil {
			return nil, err
		}
		if err := s.repo.TechDiagnose(id, text); err != nil {
			return nil, err
		}
		if err := s.repo.TechResolve(id, "حُلّت بالهاتف: "+text); err != nil {
			return nil, err
		}
		if s.qualityFollowUps != nil {
			_ = s.qualityFollowUps.CreateForBooking(b.ID, b.CustomerID)
		}
		return s.repo.FindByID(id)
	case "VISIT":
		at, err := parseVisitAt(visitAt)
		if err != nil {
			return nil, err
		}
		if at.Before(time.Now().Add(-time.Hour)) {
			return nil, errors.New("يجب أن يكون الموعد من الآن فصاعداً")
		}
		if err := s.repo.TechDecide(id, "VISIT", &at); err != nil {
			return nil, err
		}
		if s.notifications != nil {
			_ = s.notifications.CreateForRolesOrPermission([]string{"HR_COORDINATOR"}, "coordinator", "booking_tech_visit",
				fmt.Sprintf("🔍 التقني حدد زيارة كشف للحجز %s يوم %s", b.Code, at.In(debriefLoc).Format("2006-01-02 15:04")))
		}
		return s.repo.FindByID(id)
	}
	return nil, errors.New("اختر: حُلّت بالهاتف أم تحتاج زيارة")
}

func parseVisitAt(v string) (time.Time, error) {
	v = strings.TrimSpace(v)
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t, nil
	}
	if t, err := time.ParseInLocation("2006-01-02T15:04", v, debriefLoc); err == nil {
		return t, nil
	}
	return time.Time{}, errors.New("حدد موعد الزيارة (اليوم والساعة)")
}

// TechVisited التقني وصل للزبون بموعد الزيارة.
func (s *BookingService) TechVisited(id, empID string) (*model.Booking, error) {
	b, err := s.handoverOwned(id, empID)
	if err != nil {
		return nil, err
	}
	if b.TechDecision == nil || *b.TechDecision != "VISIT" {
		return nil, errors.New("لا توجد زيارة محددة لهذا الحجز")
	}
	if err := s.repo.TechVisited(id); err != nil {
		return nil, err
	}
	return s.repo.FindByID(id)
}

// ═══ خيارات الزبون للتقني (دازاي 11-01) ═══
// نفس خيارات الإداري: «الزبون ما رد» و«يرجع خبر» و«أجّل» — والتقني يحسمها
// على حجزه المرحّل بلا صلاحية coordinator (الحارس = ملكية الترحيل)، والملاحظة
// إجبارية حتى المراقب وماتركس يشوفون ليش.
func techNote(note string) (string, error) {
	note = strings.TrimSpace(note)
	if len([]rune(note)) < 5 {
		return "", errors.New("اكتب ملاحظة واضحة — المراقب يشوفها")
	}
	return note, nil
}

func (s *BookingService) TechWaiting(id, empID, note, kind string) (*model.Booking, error) {
	n, err := techNote(note)
	if err != nil {
		return nil, err
	}
	b, err := s.handoverOwned(id, empID)
	if err != nil {
		return nil, err
	}
	s.markContactAttempt(b, empID, n)
	return s.MarkWaiting(id, n, empID, kind)
}

func (s *BookingService) TechPostpone(id, empID, when, reason string) (*model.Booking, error) {
	n, err := techNote(reason)
	if err != nil {
		return nil, err
	}
	b, err := s.handoverOwned(id, empID)
	if err != nil {
		return nil, err
	}
	s.markContactAttempt(b, empID, n)
	return s.Postpone(id, when, n, empID)
}

func (s *BookingService) TechResume(id, empID string) (*model.Booking, error) {
	if _, err := s.handoverOwned(id, empID); err != nil {
		return nil, err
	}
	return s.ResumeFromWaiting(id)
}
