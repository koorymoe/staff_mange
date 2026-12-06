package attendance

import (
	"time"

	"alamani/internal/platform/clock"
)

// ═══ قواعد الدوام (docs/rules/ATTENDANCE.md — معتمدة 12-02) ═══
// هنا الحساب بس، بلا قاعدة: يوم واحد لموظف واحد. كل قاعدة إلها اختبار باسمها (rules_test.go).

const (
	GraceMin     = 30  // ٣.١ سماحية نص ساعة
	FlexHours    = 8   // ٤.٣ الدوام المرن: 8 ساعات من الحضور
	AllDays      = 127 // ١.١/١.٦ ماكو عطلة أسبوعية والجمعة دوام: كل الأيام
	KindFixed    = "fixed"
	KindFlexible = "flexible"
)

// حالة اليوم
const (
	StNoSchedule = "no_schedule" // ما إله جدول بهاليوم (مو غياب)
	StOff        = "off"         // اليوم مو من أيام جدوله
	StHoliday    = "holiday"     // ١.٥ عطلة رسمية (إذا داوم، الحضور يبين وياها)
	StLeave      = "leave"       // ٥.٢ إجازة معتمدة
	StPresent    = "present"
	StLate       = "late"
	StAbsent     = "absent"   // ٥.١
	StPending    = "pending"  // اليوم بعده ما خلص وما سجّل
	StUpcoming   = "upcoming" // يوم جاي
	StFree       = "free"     // ٥.٣ مرن وما داوم — مو غياب
	StExtra      = "extra"    // مراجعة 12-04: داوم بيوم مو من جدوله (أو بلا جدول) — ينعرض، بس ما يدخل بنسبة الحضور (ت٢)
)

// Schedule جدول الموظف بيوم معيّن. Start/End دقائق من نص الليل (End ممكن 1440، أو أصغر من Start = يعبر نص الليل).
type Schedule struct {
	Kind  string `json:"kind"`
	Shift string `json:"shift,omitempty"` // morning · evening
	Start int    `json:"start,omitempty"`
	End   int    `json:"end,omitempty"`
	Days  int    `json:"days"` // bitmask: الأحد=1 … السبت=64
}

// DayInput كل اللي يحتاجه حساب يوم.
type DayInput struct {
	Date     time.Time   // التاريخ (بتوقيت بغداد، الساعة صفر)
	Schedule *Schedule   // nil = بلا جدول
	Holiday  string      // اسم العطلة الرسمية (فاضي = مو عطلة)
	Leave    string      // نوع الإجازة المعتمدة ليوم كامل (فاضي = ماكو)
	Hours    *LeaveHours // ٦.٦ إجازة زمنية (ساعات) بهاليوم
	CheckIn  *time.Time
	Now      time.Time
	HasWork  bool // ٢.٢ بكادر حجز أو زيارة مشروع بهاليوم: الحضور إجباري حتى لو مو من أيام جدوله
}

// LeaveHours إجازة زمنية: من دقيقة لدقيقة (من نص الليل).
type LeaveHours struct {
	Name     string
	From, To int
}

type Day struct {
	Date     string     `json:"date"`
	Status   string     `json:"status"`
	CheckIn  *time.Time `json:"checkIn"`
	CheckOut *time.Time `json:"checkOut"` // ٤.١ تلقائي
	LateMin  int        `json:"lateMin"`
	Holiday  string     `json:"holiday,omitempty"`
	Leave    string     `json:"leave,omitempty"`
	Shift    string     `json:"shift,omitempty"`
	// مراجعة الهجوم L40: أول حضور بعد ما خلص الشفت (مثل شغل ميداني مسائي) — الانصراف مو معروف (= وقت الحضور بس حتى ما يسبقه ٤.٤)
	OutsideShift bool `json:"outsideShift,omitempty"`
}

// at وقت بيوم d (بغداد) بعد m دقيقة من نص الليل.
func at(d time.Time, m int) time.Time {
	y, mo, dd := d.Date()
	return time.Date(y, mo, dd, 0, 0, 0, 0, clock.Baghdad).Add(time.Duration(m) * time.Minute)
}

// Compute يحسب يوم واحد حسب القواعد.
func Compute(in DayInput) Day {
	d := Day{Date: clock.Format(in.Date), CheckIn: in.CheckIn, Holiday: in.Holiday, Leave: in.Leave}
	if in.Hours != nil && in.Leave == "" {
		d.Leave = in.Hours.Name + " (ساعات)"
	}
	today := clock.Day(in.Now)
	future := in.Date.After(today)
	sc := in.Schedule
	if sc != nil {
		d.Shift = sc.Shift
	}

	// الانصراف تلقائي (٤.١، ٤.٢): بنهاية الشفت، والمرن 8 ساعات من الحضور (٤.٣)
	if in.CheckIn != nil && sc != nil {
		var out time.Time
		if sc.Kind == KindFlexible {
			out = in.CheckIn.Add(FlexHours * time.Hour)
		} else {
			end := sc.End
			if end <= sc.Start {
				end += 1440 // يعبر نص الليل
			}
			out = at(in.Date, end)
			if !out.After(*in.CheckIn) {
				out = *in.CheckIn // سجّل بعد نهاية الشفت (٤.٤: ما ينسكر قبل حضوره)
				d.OutsideShift = true
			}
		}
		if !out.After(in.Now) { // الشفت بعده ما خلص = بعده بالدوام
			d.CheckOut = &out
		}
	}

	offDay := sc == nil || sc.Days&(1<<uint(in.Date.Weekday())) == 0
	switch {
	case in.Holiday != "": // ١.٥ عطلة رسمية: ماكو غياب ولا تأخير — والكادر اللي عنده شغل وسجّل = يوم دوام مثل أي يوم
		d.Status = StHoliday
		if in.HasWork && in.CheckIn != nil {
			d.Status = StPresent
		}
	case in.Leave != "": // ٥.٢ الإجازة المعتمدة مو غياب
		d.Status = StLeave
	case in.HasWork && (offDay || sc.Kind == KindFlexible): // ٢.٢ «الحضور إجباري بأي يوم عنده بيه شغل» — بلا وقت شفت = بلا تأخير
		switch {
		case in.CheckIn != nil:
			d.Status = StPresent
		case future:
			d.Status = StUpcoming
		case !in.Now.Before(at(in.Date, 1440)):
			d.Status = StAbsent
		default:
			d.Status = StPending
		}
	case sc == nil: // ١.٢ بلا جدول
		d.Status = StNoSchedule
		if in.CheckIn != nil {
			d.Status = StExtra
		}
	case sc.Days&(1<<uint(in.Date.Weekday())) == 0:
		d.Status = StOff
		if in.CheckIn != nil {
			d.Status = StExtra
		}
	case sc.Kind == KindFlexible: // ٣.٢ المرن ماكو عليه تأخير، و٥.٣ يوم ما داوم = مو غياب
		switch {
		case in.CheckIn != nil:
			d.Status = StPresent
		case future:
			d.Status = StUpcoming
		default:
			d.Status = StFree
		}
	case in.CheckIn != nil: // ٣.١ سماحية نص ساعة، ٣.٣ بعدها التأخير من وقت الدوام
		begin := sc.Start
		// ٦.٦ الإجازة الزمنية اللي تغطي بداية الدوام: الدوام يبدي من نهايتها (ساعاتها مو تأخير)
		if h := in.Hours; h != nil && h.From <= sc.Start+GraceMin && h.To > begin {
			begin = h.To
		}
		start := at(in.Date, begin)
		late := int(in.CheckIn.Sub(start).Minutes())
		// مراجعة الهجوم L40: التأخير ما يعبر الشفت نفسه — اللي إجه بعد نهايته فاته الشفت كله، مو «متأخر 857 دقيقة»
		end := sc.End
		if end <= sc.Start {
			end += 1440
		}
		if span := int(at(in.Date, end).Sub(start).Minutes()); late > span {
			late = max(span, 0)
		}
		if late > GraceMin {
			d.Status, d.LateMin = StLate, late
		} else {
			d.Status = StPresent
		}
	case future:
		d.Status = StUpcoming
	default: // ٥.١ يوم دوام بلا حضور وبلا إجازة = غياب (بعد ما يخلص الشفت)
		end := sc.End
		if end <= sc.Start {
			end += 1440
		}
		if h := in.Hours; h != nil && h.From <= sc.Start+GraceMin && h.To >= end {
			d.Status = StLeave // مراجعة 12-04 (ثانية): زمنية تغطي الشفت كله = إجازة مو غياب (٥.٢)
		} else if in.Now.Before(at(in.Date, end)) {
			d.Status = StPending
		} else {
			d.Status = StAbsent
		}
	}
	return d
}

// Summary أرقام الشهر — نفس الحساب للموظف والمدير والمراقب (OUTPUTS: «نفس الرقم للكل»).
type Summary struct {
	Workdays int `json:"workdays"` // أيام دوام انحسبت (حاضر + متأخر + غايب)
	Present  int `json:"present"`  // حاضر (ويه المتأخر)
	Late     int `json:"late"`
	LateMin  int `json:"lateMin"`
	Absent   int `json:"absent"`
	Leave    int `json:"leave"`
	Holiday  int `json:"holiday"`
	Free     int `json:"free"`  // مرن وما داوم
	Extra    int `json:"extra"` // داوم بيوم مو من جدوله (ما يدخل بالنسبة)
}

func Summarize(days []Day) Summary {
	var s Summary
	for _, d := range days {
		switch d.Status {
		case StPresent:
			s.Present++
		case StLate:
			s.Present++
			s.Late++
			s.LateMin += d.LateMin
		case StAbsent:
			s.Absent++ // ٥.٤ الغياب ينحسب مرة وحدة
		case StLeave:
			s.Leave++
		case StHoliday:
			s.Holiday++
		case StFree:
			s.Free++
		case StExtra:
			s.Extra++
		}
	}
	s.Workdays = s.Present + s.Absent
	return s
}
