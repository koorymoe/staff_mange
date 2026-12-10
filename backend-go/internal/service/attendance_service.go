package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"staffmange-api/internal/model"
	"staffmange-api/internal/repository"
)

type AttendanceService struct {
	repo *repository.AttendanceRepository
}

func NewAttendanceService(repo *repository.AttendanceRepository) *AttendanceService {
	return &AttendanceService{repo: repo}
}

func (s *AttendanceService) CheckIn(employeeID string) (*model.Attendance, error) {
	return s.repo.CheckIn(employeeID)
}

func (s *AttendanceService) CheckOut(employeeID string) (*model.Attendance, error) {
	return s.repo.CheckOut(employeeID)
}

func (s *AttendanceService) Today() ([]model.Attendance, error) {
	return s.repo.Today()
}

func (s *AttendanceService) TodaySummary() ([]model.EmployeeDailyAttendanceSummary, error) {
	return s.repo.TodaySummary()
}

func (s *AttendanceService) DaySummary(date string) ([]model.EmployeeDailyAttendanceSummary, error) {
	return s.repo.DaySummary(date)
}

func (s *AttendanceService) Mine(employeeID string) (*model.Attendance, error) {
	return s.repo.FindToday(employeeID)
}

// OpenSession ترجع جلسة الحضور المفتوحة حالياً للموظف (لو موجودة) — هذا هو
// المعنى الحقيقي لـ"مسجل دخول حالياً" بعد دعم الجلسات المتعددة باليوم.
func (s *AttendanceService) OpenSession(employeeID string) (*model.Attendance, error) {
	return s.repo.FindOpenSession(employeeID)
}

// TodaySessions ترجع كل جلسات اليوم للموظف مع مجموع الدقائق (المؤكدة + الجارية
// لو فيه جلسة مفتوحة حالياً).
func (s *AttendanceService) TodaySessions(employeeID string) ([]model.Attendance, int, bool, error) {
	sessions, err := s.repo.TodaySessions(employeeID)
	if err != nil {
		return nil, 0, false, err
	}
	total := 0
	open := false
	now := time.Now()
	flex := false
	if g, gerr := s.repo.Gate(employeeID); gerr == nil && g != nil {
		flex = g.Flexible
	}
	for i := range sessions {
		total += countSession(&sessions[i], now, flex)
		if sessions[i].CheckOut == nil {
			open = true
		}
	}
	return sessions, total, open, nil
}

// month is expected in "YYYY-MM" form; defaults to the current month when empty.
func (s *AttendanceService) MonthlyReport(employeeID, month string) (*model.MonthlyAttendanceReport, error) {
	var start time.Time
	var err error
	if month == "" {
		now := time.Now().In(debriefLoc)
		start = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	} else {
		start, err = time.Parse("2006-01", month)
		if err != nil {
			return nil, fmt.Errorf("صيغة الشهر غير صحيحة")
		}
	}
	end := start.AddDate(0, 1, 0)

	records, err := s.repo.ForEmployeeInRange(employeeID, start.Format("2006-01-02"), end.Format("2006-01-02"))
	if err != nil {
		return nil, err
	}

	report := &model.MonthlyAttendanceReport{
		EmployeeID: employeeID,
		Month:      start.Format("2006-01"),
	}
	g, _ := s.repo.Gate(employeeID)
	// (المرحلة ٦ب — 12-11) يوم العطلة الرسمية: الحضور ينحسب عادي بلا تأخير (v2 ATTENDANCE.md ١.٥)
	holidays, _ := s.repo.HolidaysInRange(start.Format("2006-01-02"), end.Format("2006-01-02"))
	report.Days = groupByCalendarDate(records, g != nil && g.Flexible)
	for i := range report.Days {
		day := &report.Days[i]
		report.TotalMinutes += day.TotalMinutes
		if _, off := holidays[day.Date]; off {
			continue
		}
		if g != nil && !g.Flexible && (g.ShiftStart != nil || g.Shift != nil) {
			if d, err := time.ParseInLocation("2006-01-02", day.Date, debriefLoc); err == nil {
				from, _ := ShiftWindow(g.Shift, g.ShiftStart, g.ShiftEnd, d)
				late := day.FirstCheckIn.After(from.Add(lateGrace))
				day.Late = &late
			}
		}
	}
	report.DaysPresent = len(report.Days)
	return report, nil
}

// countSession يحسب دقايق الجلسة بالقاعدة ويعلّمها إذا انقطع منها شي.
func countSession(a *model.Attendance, now time.Time, flexible ...bool) int {
	if a.ApprovedOut && a.CheckOut != nil {
		// انصراف معتمد (دليل، موافقة المراقب، أو تصحيح يدوي) — ينحسب مثل ما هو.
		a.CountedMinutes = int(a.CheckOut.Sub(a.CheckIn).Minutes())
		if a.CountedMinutes < 0 {
			a.CountedMinutes = 0
		}
		return a.CountedMinutes
	}
	end, assumed, why := CountedEnd(a.CheckIn, a.CheckOut, a.LastActivity, now)
	if len(flexible) > 0 && flexible[0] {
		end, assumed, why = FlexibleCountedEnd(a.CheckIn, a.CheckOut, now)
	}
	a.CountedMinutes = int(end.Sub(a.CheckIn).Minutes())
	if assumed {
		a.AssumedNote = why
	}
	return a.CountedMinutes
}

// lateGrace سماحية التأخير — model.LateGraceMinutes (دازاي 11-13: نص ساعة).
const lateGrace = model.LateGraceMinutes * time.Minute

// groupByCalendarDate يجمّع صفوف الحضور (ممكن أكثر من صف باليوم الواحد بعد
// دعم الجلسات المتعددة) بصف واحد لكل تاريخ تقويمي.
func groupByCalendarDate(records []model.Attendance, flexible bool) []model.DailyAttendance {
	order := []string{}
	byDate := map[string]*model.DailyAttendance{}
	now := time.Now()

	for _, rec := range records {
		key := rec.Date.Format("2006-01-02")
		day, ok := byDate[key]
		if !ok {
			day = &model.DailyAttendance{Date: key, FirstCheckIn: rec.CheckIn}
			byDate[key] = day
			order = append(order, key)
		}
		day.Sessions = append(day.Sessions, rec)
		if rec.CheckIn.Before(day.FirstCheckIn) {
			day.FirstCheckIn = rec.CheckIn
		}
		if rec.CheckOut != nil {
			if day.LastCheckOut == nil || rec.CheckOut.After(*day.LastCheckOut) {
				day.LastCheckOut = rec.CheckOut
			}
		} else {
			day.StillOpen = true
		}
		day.TotalMinutes += countSession(&day.Sessions[len(day.Sessions)-1], now, flexible)
		if day.Sessions[len(day.Sessions)-1].AssumedNote != "" {
			day.Assumed = true
		}
	}

	days := make([]model.DailyAttendance, 0, len(order))
	for _, key := range order {
		days = append(days, *byDate[key])
	}
	return days
}

func (s *AttendanceService) Correct(id string, req model.SetAttendanceCorrectionRequest) (*model.Attendance, error) {
	return s.repo.Correct(id, req.CheckIn, req.CheckOut)
}

// ═══ الحضور الإجباري — قرار (ع) 10-06 ═══
// «اول ما يفتح النظام الموظف اريده ينطلب منه تسجيل الحضور… ميعبر للنقطه
// الي بعدها». والي ما يسجّل انصراف ينسكّر تلقائياً بعد الشفت.

type AttendanceGate struct {
	Required   bool      `json:"required"`   // لازم يسجّل حضور قبل ما يكمّل
	Open       bool      `json:"open"`       // عنده جلسة مفتوحة
	AfterShift bool      `json:"afterShift"` // دوامه خلص — اسأله «آخر حجز؟»
	ShiftStart time.Time `json:"shiftStart"`
	ShiftEnd   time.Time `json:"shiftEnd"`
	EndLabel   string    `json:"endLabel"`
	StartLabel string    `json:"startLabel"`
	Evening    bool      `json:"evening"`
	// Offer برّا وقت دوامه: نسأله «تريد تسجّل حضور؟» بدل ما نجبره.
	Offer bool `json:"offer"`
	// AutoClosed انسكّر انصرافه تلقائياً وماتركس ينتظر جوابه «شنو صار؟».
	AutoClosed *AutoClosedInfo `json:"autoClosed,omitempty"`
}

type AutoClosedInfo struct {
	ID    string    `json:"id"`
	At    time.Time `json:"at"`
	Label string    `json:"label"`
}

// Gate حالة الموظف هسه. المالك ومدير النظام والي بإجازة معتمدة ما ينطلب منهم.
func (s *AttendanceService) Gate(employeeID string, now time.Time) (*AttendanceGate, error) {
	g, err := s.repo.Gate(employeeID)
	if err != nil {
		return nil, err
	}
	day := now.In(debriefLoc)
	from, to := ShiftWindow(g.Shift, g.ShiftStart, g.ShiftEnd, day)
	// المسائي بعد نص الليل: الشفت مال البارحة.
	if day.Before(from) {
		pf, pt := ShiftWindow(g.Shift, g.ShiftStart, g.ShiftEnd, day.AddDate(0, 0, -1))
		if day.Before(pt.Add(autoCheckoutGrace)) {
			from, to = pf, pt
		}
	}
	exempt := model.IsAdminRole(g.Role)
	out := &AttendanceGate{Open: g.HasOpen, ShiftStart: from, ShiftEnd: to, EndLabel: clockLabel(to),
		StartLabel: clockLabel(from), Evening: IsEveningShift(from)}
	// قرار (ع) 10-07: بوقت دوامه إجباري، وبرّاه نسأله بس.
	need := !exempt && !g.OnLeave && !g.HasOpen && !g.HadToday
	// قرار (ع) 10-08: ماكو إجازة أسبوعية — الدوام يومي والإجازات بالطلب بس.
	in := InShift(from, to, now)
	out.Required = need && in
	// بدون جدول: ما ينطلب بوقت معيّن — يسجّل شوكت ما يبدي، والبوابة تسأله بس.
	if g.Flexible {
		out.Required = false
	}
	// (دازاي 10-25) الديكور: «تسجيل الحضور إجباري» — دوامهم يمشي ويا الشغل، فأي
	// يوم عنده بيه شغل، البوابة تقفل لحد ما يسجّل حتى لو برّا الشفت المكتوب.
	if g.Division == "DECOR" && g.JobToday {
		out.Required = need
	}
	out.Offer = need && !out.Required
	if !exempt && !g.HasOpen {
		if a, err := s.repo.AutoClosedUnanswered(employeeID); err == nil && a != nil {
			out.AutoClosed = &AutoClosedInfo{ID: a.ID, At: a.CheckOut, Label: clockLabel(a.CheckOut)}
		}
	}
	out.AfterShift = !exempt && g.HasOpen && !now.Before(to)
	return out, nil
}

// autoCheckoutIdle (دازاي 11-06): إذا الموظف سوّى أي طلب بالنظام خلال هالمدة، يعتبر بعده يشتغل.
const autoCheckoutIdle = 15 * time.Minute

// StillActive هل الموظف فاتح النظام ويشتغل هسه؟
func StillActive(lastSeen *time.Time, now time.Time) bool {
	return lastSeen != nil && now.Sub(*lastSeen) < autoCheckoutIdle
}

// AutoCheckout يسكّر الجلسات المفتوحة بعد نهاية الشفت بـ٣ ساعات — إلا إذا الموظف بعده فاتح النظام ويشتغل.
func (s *AttendanceService) AutoCheckout(now time.Time, notify func(employeeID, msg string)) (int, error) {
	rows, err := s.repo.OpenWithShift()
	if err != nil {
		return 0, err
	}
	n := 0
	for _, r := range rows {
		at, ok := AutoCheckoutAt(r.CheckIn, r.LastActivity, now)
		if r.Flexible {
			at, ok = FlexibleAutoCheckoutAt(r.CheckIn, r.LastActivity, now)
		}
		if !ok {
			continue
		}
		// بنص حجز بعده ما خلص: ننطيه لحد ١٢ ساعة بعد الحد، بعدين ينسكر.
		if r.Busy && now.Before(at.Add(12*time.Hour)) {
			continue
		}
		// (دازاي 11-06) فاتح النظام ويضغط: ما ينسكر خروجه حتى لو عبر وقت دوامه.
		if StillActive(r.LastSeen, now) {
			continue
		}
		_, _, why := CountedEnd(r.CheckIn, nil, r.LastActivity, now)
		if r.Flexible {
			why = "بدون جدول محدد — حُسبت له ٨ ساعات من حضوره وأُغلق الساعة " + clockLabel(at) + "."
		}
		reason := "لم يسجّل انصرافاً — أُغلق الساعة " + clockLabel(at) + "."
		if why != "" {
			reason = why
		}
		// سد النظام بعد الحد: الانصراف بوقت آخر ضغطة إله، مو بوقت الحد.
		if r.LastSeen != nil && r.LastSeen.After(at) && r.LastSeen.After(r.CheckIn) {
			at = *r.LastSeen
			reason = "لم يسجّل انصرافاً — أُغلق بوقت آخر نشاط له في النظام (" + clockLabel(at) + ")."
		}
		if err := s.repo.AutoClose(r.ID, r.EmployeeID, at, reason); err != nil {
			continue
		}
		n++
		if notify != nil {
			notify(r.EmployeeID, "🤖 ماتركس: ما سجّلت انصراف، فسجّلتلك انصراف تلقائي الساعة "+clockLabel(at)+". لا تنسى تسجّل انصرافك بنفسك من تخلص.")
		}
	}
	return n, nil
}

// ═══ «شنو صار بعد ما خلص دوامك؟» — قرار (ع) 10-06 ═══

const evidenceSlack = 30 * time.Minute

// AnswerAuto جواب الموظف على الانصراف التلقائي.
//   - ACK: خلص وطلع.
//   - BACK: رجع يشتغل هسه ← جلسة جديدة.
//   - WORKED: چان يشتغل لحد until ← ماتركس يدوّر دليل بالنظام؛ الدليل يصحّح
//     الوقت لحاله (لحد الدليل + نص ساعة)، والي بلا دليل يروح للمراقب.
func (s *AttendanceService) AnswerAuto(employeeID, attendanceID, kind string, until *time.Time, note string, now time.Time) (string, error) {
	a, err := s.repo.AutoClosedUnanswered(employeeID)
	if err != nil || a == nil || a.ID != attendanceID {
		return "", errors.New("لا يوجد انصراف تلقائي ينتظر جوابك")
	}
	c := repository.AttendanceClaimIn{AttendanceID: a.ID, EmployeeID: employeeID, Kind: kind, AutoAt: a.CheckOut, Note: &note, Status: "OK"}
	switch kind {
	case "ACK":
		return "تمام — انصرافك يبقى الساعة " + clockLabel(a.CheckOut) + ".", s.repo.SaveClaim(c)
	case "BACK":
		if _, err := s.repo.CheckIn(employeeID); err != nil {
			return "", err
		}
		return "سُجّل رجوعك الآن — لا تنسَ تسجيل انصرافك عند الانتهاء.", s.repo.SaveClaim(c)
	case "WORKED":
		if until == nil || !until.After(a.CheckOut) || until.After(now) {
			return "", errors.New("حدد إلى متى كنت تعمل (بعد " + clockLabel(a.CheckOut) + " وحتى الآن)")
		}
		if strings.TrimSpace(note) == "" {
			return "", errors.New("اكتب ما كنت تعمل عليه")
		}
		c.ClaimedUntil = until
		ev, _ := s.repo.LastEvidence(employeeID, a.CheckOut, *until)
		if ev != nil {
			c.EvidenceAt, c.Evidence = &ev.At, &ev.Label
		}
		switch {
		case ev != nil && !ev.At.Add(evidenceSlack).Before(*until):
			// الدليل يغطي الوقت كله — يتصحّح لحاله.
			if err := s.repo.SetCheckOut(a.ID, *until); err != nil {
				return "", err
			}
			return "✅ وجدت الدليل (" + ev.Label + ") — صحّحت انصرافك للساعة " + clockLabel(*until) + ".", s.repo.SaveClaim(c)
		case ev != nil:
			// دليل لحد وقت معيّن: لحده يتصحّح، والباقي للمراقب.
			if err := s.repo.SetCheckOut(a.ID, ev.At.Add(evidenceSlack)); err != nil {
				return "", err
			}
			c.Status = "PENDING"
			return "وجدت دليلاً حتى الساعة " + clockLabel(ev.At) + " (" + ev.Label + ") وصحّحت لحده. الباقي راح للمراقب يقرر.", s.repo.SaveClaim(c)
		default:
			c.Status = "PENDING"
			return "لم أجد عملاً مسجّلاً في النظام بعد " + clockLabel(a.CheckOut) + " — طلبك راح للمراقب يقرر.", s.repo.SaveClaim(c)
		}
	}
	return "", errors.New("جواب غير معروف")
}

// ExtendAutoByEvidence الي انسكّر تلقائياً وبعدين خلّص شغل (حجز، فاتورة…)
// قبل ما يجاوب — الانصراف يتمدّد لحاله لحد آخر دليل.
func (s *AttendanceService) ExtendAutoByEvidence(now time.Time) int {
	rows, err := s.repo.ExtendableAuto()
	if err != nil {
		return 0
	}
	n := 0
	for _, r := range rows {
		ev, _ := s.repo.LastEvidence(r.EmployeeID, r.CheckOut, now)
		if ev == nil {
			continue
		}
		if err := s.repo.SetCheckOut(r.ID, ev.At); err == nil {
			s.repo.NoteAuto(r.ID, "لم يسجّل انصرافاً — مُدّد حتى آخر عمل في النظام: "+ev.Label+" ("+clockLabel(ev.At)+").")
			n++
		}
	}
	return n
}

func (s *AttendanceService) Claims(status string) ([]repository.AttendanceClaimRow, error) {
	return s.repo.Claims(status)
}

// DecideClaim المراقب يقرر طلب «چنت أشتغل» الي ماله دليل كافي.
func (s *AttendanceService) DecideClaim(id, byID string, approve bool) error {
	c, err := s.repo.Claim(id)
	if err != nil || c.Status != "PENDING" {
		return errors.New("الطلب غير موجود أو حُسم")
	}
	// (11-07) نحسم أول (بشرط PENDING) وبعدين نمدّد الانصراف: چان يمدّد أول، فموافقة ورفض
	// بنفس اللحظة = الساعات تنمدّ والطلب ينسجّل مرفوض.
	status := "REJECTED"
	if approve && c.ClaimedUntil != nil {
		status = "APPROVED"
	}
	won, err := s.repo.DecideClaim(id, byID, status)
	if err != nil {
		return err
	}
	if !won {
		return errors.New("الطلب غير موجود أو حُسم")
	}
	if status == "APPROVED" {
		return s.repo.SetCheckOut(c.AttendanceID, *c.ClaimedUntil)
	}
	return nil
}
