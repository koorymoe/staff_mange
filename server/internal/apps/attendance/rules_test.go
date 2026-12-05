package attendance

import (
	"testing"
	"time"

	"alamani/internal/platform/clock"
)

// كل قاعدة من docs/rules/ATTENDANCE.md إلها اختبار باسمها. إذا انكسرت قاعدة، يطيح اختبارها.

var mon = time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC) // اثنين (بصيغة clock.Day)

func hm(d time.Time, h, m int) *time.Time { t := at(d, h*60+m); return &t }

var morning = &Schedule{Kind: KindFixed, Shift: "morning", Start: 8 * 60, End: 16 * 60, Days: AllDays}

func day(in DayInput) Day {
	if in.Date.IsZero() {
		in.Date = mon
	}
	if in.Now.IsZero() {
		in.Now = at(mon, 23*60)
	}
	return Compute(in)
}

func TestRule_1_1_NoWeeklyOff(t *testing.T) {
	fri := mon.AddDate(0, 0, 4)
	if fri.Weekday() != time.Friday {
		t.Fatal("مو جمعة")
	}
	// ١.٦ الجمعة دوام للكل: بلا حضور = غياب
	if d := day(DayInput{Date: fri, Schedule: morning, Now: at(fri, 23*60)}); d.Status != StAbsent {
		t.Errorf("الجمعة بلا حضور: %s (المتوقع غياب)", d.Status)
	}
}

func TestRule_1_2_ScheduleDaysAndNoSchedule(t *testing.T) {
	if d := day(DayInput{}); d.Status != StNoSchedule {
		t.Errorf("بلا جدول: %s", d.Status)
	}
	sunOnly := &Schedule{Kind: KindFixed, Shift: "morning", Start: 480, End: 960, Days: 1}
	if d := day(DayInput{Schedule: sunOnly}); d.Status != StOff {
		t.Errorf("مو من أيامه: %s", d.Status)
	}
}

// مراجعة 12-04 (ت٢): الدوام بيوم مو من جدوله (أو بلا جدول) ينعرض بس ما يرفع نسبة الحضور.
func TestRule_ت2_ExtraDayNotInRatio(t *testing.T) {
	ci := time.Now()
	days := []Day{day(DayInput{CheckIn: &ci}), day(DayInput{Schedule: &Schedule{Kind: KindFixed, Shift: "morning", Start: 480, End: 960, Days: 0}, CheckIn: &ci})}
	sm := Summarize(days)
	if days[0].Status != StExtra || sm.Workdays != 0 || sm.Present != 0 || sm.Extra != 2 {
		t.Errorf("%v %+v", days[0].Status, sm)
	}
}

func TestRule_1_5_OfficialHoliday(t *testing.T) {
	if d := day(DayInput{Schedule: morning, Holiday: "عيد"}); d.Status != StHoliday || d.LateMin != 0 {
		t.Errorf("عطلة بلا حضور: %+v (لازم عطلة مو غياب)", d)
	}
	if d := day(DayInput{Schedule: morning, Holiday: "عيد", CheckIn: hm(mon, 11, 0)}); d.Status != StHoliday || d.CheckIn == nil || d.LateMin != 0 {
		t.Errorf("داوم بالعطلة: %+v (ينحسب حضوره بلا تأخير)", d)
	}
}

func TestRule_3_1_GraceHalfHour(t *testing.T) {
	if d := day(DayInput{Schedule: morning, CheckIn: hm(mon, 8, 25)}); d.Status != StPresent || d.LateMin != 0 {
		t.Errorf("8:25: %+v", d)
	}
	if d := day(DayInput{Schedule: morning, CheckIn: hm(mon, 8, 30)}); d.Status != StPresent {
		t.Errorf("8:30 بالضبط داخل السماحية: %+v", d)
	}
}

func TestRule_3_2_FlexibleNeverLate(t *testing.T) {
	flex := &Schedule{Kind: KindFlexible, Days: AllDays}
	if d := day(DayInput{Schedule: flex, CheckIn: hm(mon, 13, 0)}); d.Status != StPresent || d.LateMin != 0 {
		t.Errorf("مرن: %+v", d)
	}
}

func TestRule_3_3_LateCountsFromScheduleStart(t *testing.T) {
	if d := day(DayInput{Schedule: morning, CheckIn: hm(mon, 8, 40)}); d.Status != StLate || d.LateMin != 40 {
		t.Errorf("8:40 لازم تأخير 40 دقيقة مو 10: %+v", d)
	}
	if d := day(DayInput{Schedule: morning, CheckIn: hm(mon, 8, 31)}); d.LateMin != 31 {
		t.Errorf("8:31 = 31 دقيقة: %+v", d)
	}
}

func TestRule_4_1_AutoCheckoutAtShiftEnd(t *testing.T) {
	d := day(DayInput{Schedule: morning, CheckIn: hm(mon, 8, 0), Now: at(mon, 17*60)})
	if d.CheckOut == nil || !d.CheckOut.Equal(*hm(mon, 16, 0)) {
		t.Errorf("الانصراف تلقائي 16:00: %v", d.CheckOut)
	}
	if d := day(DayInput{Schedule: morning, CheckIn: hm(mon, 8, 0), Now: at(mon, 12*60)}); d.CheckOut != nil {
		t.Error("الشفت بعده ما خلص — ماكو انصراف")
	}
	// شفت يعبر نص الليل: 20:00 ← 04:00
	night := &Schedule{Kind: KindFixed, Shift: "evening", Start: 20 * 60, End: 4 * 60, Days: AllDays}
	d = day(DayInput{Schedule: night, CheckIn: hm(mon, 20, 5), Now: at(mon, 30*60)})
	if d.CheckOut == nil || !d.CheckOut.Equal(at(mon, 28*60)) || d.Status != StPresent {
		t.Errorf("شفت ليلي: %+v", d)
	}
}

func TestRule_4_3_FlexibleEightHours(t *testing.T) {
	flex := &Schedule{Kind: KindFlexible, Days: AllDays}
	d := day(DayInput{Schedule: flex, CheckIn: hm(mon, 10, 0)})
	if d.CheckOut == nil || !d.CheckOut.Equal(*hm(mon, 18, 0)) {
		t.Errorf("المرن 8 ساعات: %v", d.CheckOut)
	}
}

func TestRule_4_4_LateCheckInAfterShiftEnd(t *testing.T) {
	d := day(DayInput{Schedule: morning, CheckIn: hm(mon, 17, 0)})
	if d.CheckOut == nil || d.CheckOut.Before(*d.CheckIn) {
		t.Errorf("الانصراف ما يكون قبل الحضور: %+v", d)
	}
}

func TestRule_5_1_AbsentAfterShiftEnds(t *testing.T) {
	if d := day(DayInput{Schedule: morning, Now: at(mon, 12*60)}); d.Status != StPending {
		t.Errorf("الشفت بعده: %s (المتوقع بالانتظار، مو غياب)", d.Status)
	}
	if d := day(DayInput{Schedule: morning, Now: at(mon, 16*60)}); d.Status != StAbsent {
		t.Errorf("خلص الشفت بلا حضور: %s", d.Status)
	}
	if d := day(DayInput{Date: mon.AddDate(0, 0, 1), Schedule: morning, Now: at(mon, 12*60)}); d.Status != StUpcoming {
		t.Errorf("يوم جاي: %s", d.Status)
	}
}

func TestRule_5_2_LeaveIsNotAbsence(t *testing.T) {
	if d := day(DayInput{Schedule: morning, Leave: "اعتيادية"}); d.Status != StLeave {
		t.Errorf("إجازة: %s", d.Status)
	}
}

func TestRule_5_3_FlexibleMissIsNotAbsence(t *testing.T) {
	if d := day(DayInput{Schedule: &Schedule{Kind: KindFlexible, Days: AllDays}}); d.Status != StFree {
		t.Errorf("مرن ما داوم: %s", d.Status)
	}
}

func TestRule_5_4_AbsenceCountedOnce(t *testing.T) {
	s := Summarize([]Day{{Status: StAbsent}, {Status: StLate, LateMin: 40}, {Status: StPresent}, {Status: StFree}, {Status: StLeave}})
	if s.Absent != 1 || s.Present != 2 || s.Late != 1 || s.LateMin != 40 || s.Workdays != 3 || s.Free != 1 || s.Leave != 1 {
		t.Errorf("الملخص: %+v", s)
	}
}

func TestDayIsBaghdadDate(t *testing.T) {
	if clock.Format(mon) != "2026-11-30" {
		t.Fatal(clock.Format(mon))
	}
}

func TestRule_6_6_HourlyLeaveIsNotLateness(t *testing.T) {
	h := &LeaveHours{Name: "زمنية", From: 8 * 60, To: 10 * 60}
	if d := day(DayInput{Schedule: morning, Hours: h, CheckIn: hm(mon, 10, 20)}); d.Status != StPresent || d.LateMin != 0 {
		t.Errorf("إجازة 8–10 وحضر 10:20: %+v (المتوقع بوقته)", d)
	}
	if d := day(DayInput{Schedule: morning, Hours: h, CheckIn: hm(mon, 10, 45)}); d.Status != StLate || d.LateMin != 45 {
		t.Errorf("إجازة 8–10 وحضر 10:45: %+v (المتوقع تأخير 45 من نهاية الإجازة)", d)
	}
	// إجازة بنص اليوم ما تغيّر حساب الحضور الصبح
	mid := &LeaveHours{Name: "زمنية", From: 12 * 60, To: 13 * 60}
	if d := day(DayInput{Schedule: morning, Hours: mid, CheckIn: hm(mon, 8, 40)}); d.LateMin != 40 || d.Leave == "" {
		t.Errorf("إجازة بنص اليوم: %+v", d)
	}
}

// ٢.٢ «الحضور إجباري بأي يوم عنده بيه شغل» (و١.٥ للعطلة): يوم الشغل يدخل بنسبة الحضور حتى لو مو من جدوله.
func TestRule_2_2_WorkDayCounts(t *testing.T) {
	sunOnly := &Schedule{Kind: KindFixed, Shift: "morning", Start: 480, End: 960, Days: 1}
	flex := &Schedule{Kind: KindFlexible, Days: AllDays}
	next := at(mon, 24*60+60)
	for name, sc := range map[string]*Schedule{"بلا جدول": nil, "مو من أيامه": sunOnly, "مرن": flex} {
		if d := day(DayInput{Schedule: sc, HasWork: true, CheckIn: hm(mon, 11, 0)}); d.Status != StPresent || d.LateMin != 0 {
			t.Errorf("%s + شغل + حضور: %s (المتوقع حاضر بلا تأخير)", name, d.Status)
		}
		if d := day(DayInput{Schedule: sc, HasWork: true, Now: next}); d.Status != StAbsent {
			t.Errorf("%s + شغل بلا حضور بعد اليوم: %s (المتوقع غياب)", name, d.Status)
		}
		if d := day(DayInput{Schedule: sc, HasWork: true}); d.Status != StPending {
			t.Errorf("%s + شغل واليوم ما خلص: %s", name, d.Status)
		}
	}
	// العطلة: اللي سجّل = يوم دوام، واللي ما سجّل ما ينحسب غايب (١.٥)
	if d := day(DayInput{Schedule: morning, Holiday: "عيد", HasWork: true, CheckIn: hm(mon, 9, 0)}); d.Status != StPresent {
		t.Errorf("عطلة + شغل + حضور: %s", d.Status)
	}
	if d := day(DayInput{Schedule: morning, Holiday: "عيد", HasWork: true, Now: next}); d.Status != StHoliday {
		t.Errorf("عطلة + شغل بلا حضور: %s (ماحد ينحسب غايب بالعطلة)", d.Status)
	}
	// الإجازة المعتمدة تبقى إجازة، واليوم العادي يبقى بتأخيره
	if d := day(DayInput{Leave: "اعتيادية", HasWork: true, Now: next}); d.Status != StLeave {
		t.Errorf("إجازة + شغل: %s", d.Status)
	}
	if d := day(DayInput{Schedule: morning, HasWork: true, CheckIn: hm(mon, 9, 0)}); d.Status != StLate || d.LateMin != 60 {
		t.Errorf("يوم جدوله + شغل: %s %d", d.Status, d.LateMin)
	}
	if s := Summarize([]Day{day(DayInput{HasWork: true, CheckIn: hm(mon, 11, 0)})}); s.Workdays != 1 || s.Extra != 0 {
		t.Errorf("يوم الشغل يدخل بالنسبة: %+v", s)
	}
}
