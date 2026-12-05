package bookings

import (
	"testing"
	"time"

	"alamani/internal/platform/clock"
)

// BOOKINGS ٤.٥: التأخيرات من المراحل — اللي ما ينطبق فاضي مو صفر، والجولة القديمة ما تدخل.
func TestRule_4_5_Timeline(t *testing.T) {
	day := time.Date(2026, 12, 1, 0, 0, 0, 0, clock.Baghdad)
	at := func(h, m int) time.Time { return day.Add(time.Duration(h*60+m) * time.Minute) }
	st := func(round int, stage string, a time.Time) StageRow {
		return StageRow{Round: round, Stage: stage, At: a}
	}
	start, dur := 9*60, 60
	stages := []StageRow{
		st(1, "arrived", at(8, 0)), // جولة قديمة — ما تنحسب
		st(2, "received", at(8, 0)), st(2, "departed", at(8, 40)), st(2, "arrived", at(9, 25)), st(2, "started", at(9, 30)), st(2, "finished", at(11, 0)),
	}
	tl := timeline(stages, 2, &day, &start, &dur)
	want := map[string]*int{"arriveLate": tl.ArriveLateMin, "travel": tl.TravelMin, "work": tl.WorkMin, "overrun": tl.OverrunMin, "total": tl.TotalMin}
	for k, v := range map[string]int{"arriveLate": 25, "travel": 45, "work": 90, "overrun": 30, "total": 180} {
		if want[k] == nil || *want[k] != v {
			t.Errorf("%s: %v (المتوقع %d)", k, want[k], v)
		}
	}
	// ناقصة مرحلة «البدء» وبلا موعد: الشغل والتجاوز والتأخير فاضية
	tl = timeline(stages[:4], 2, nil, nil, nil)
	if tl.WorkMin != nil || tl.OverrunMin != nil || tl.ArriveLateMin != nil || tl.TotalMin != nil || tl.TravelMin == nil {
		t.Errorf("الناقص فاضي: %+v", tl)
	}
}
