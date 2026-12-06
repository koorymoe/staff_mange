package attendance

import "testing"

// TestFix_L40_EveningFieldWorkWithinShift مراجعة الهجوم L40: جدوله 8–4 وأول ضغطة ميدانية 22:17 —
// چان «متأخر 857 دقيقة» (أكثر من الشفت كله) والانصراف = الحضور كأنه يوم عادي.
func TestFix_L40_EveningFieldWorkWithinShift(t *testing.T) {
	d := day(DayInput{Schedule: morning, HasWork: true, CheckIn: hm(mon, 22, 17)})
	if d.Status != StLate || d.LateMin != 8*60 {
		t.Errorf("التأخير ما يعبر طول الشفت (480): %s %d", d.Status, d.LateMin)
	}
	if !d.OutsideShift {
		t.Errorf("الحضور بعد نهاية الشفت لازم يتعلّم: %+v", d)
	}
	if d.CheckOut == nil || d.CheckOut.Before(*d.CheckIn) {
		t.Errorf("٤.٤ الانصراف ما يسبق الحضور: %+v", d)
	}
	// شفت يعبر نص الليل (4م–12ل) وحضر 1 الصبح بعده: نفس السقف
	night := &Schedule{Kind: KindFixed, Shift: "evening", Start: 16 * 60, End: 0, Days: AllDays}
	if d := day(DayInput{Schedule: night, CheckIn: hm(mon, 25, 0), Now: at(mon, 26*60)}); d.LateMin != 8*60 || !d.OutsideShift {
		t.Errorf("شفت يعبر نص الليل: %d %v", d.LateMin, d.OutsideShift)
	}
	// اليوم العادي ما يتغير: 8:40 = 40 دقيقة، بلا علامة
	if d := day(DayInput{Schedule: morning, HasWork: true, CheckIn: hm(mon, 8, 40)}); d.LateMin != 40 || d.OutsideShift {
		t.Errorf("اليوم العادي: %d %v", d.LateMin, d.OutsideShift)
	}
	if s := Summarize([]Day{d}); s.LateMin != 8*60 {
		t.Errorf("الملخص يجمع المسقوف: %d", s.LateMin)
	}
}
