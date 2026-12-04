package attendance

import (
	"testing"
	"time"

	"alamani/internal/platform/clock"
)

// مراجعة 12-04 (ثانية): إجازة زمنية موافَق عليها تغطي الشفت كله وما سجّل حضور = إجازة مو غياب.
func TestRule_5_2_HourLeaveWholeShift(t *testing.T) {
	d := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, clock.Baghdad)
	sc := &Schedule{Kind: KindFixed, Shift: "morning", Start: 480, End: 960, Days: AllDays}
	if got := Compute(DayInput{Date: d, Schedule: sc, Hours: &LeaveHours{Name: "زمنية", From: 480, To: 960}, Now: now}); got.Status != StLeave {
		t.Errorf("TestRule_5_2_HourLeaveWholeShift: %s", got.Status)
	}
	// تغطي نص الشفت بس وما إجه = غياب
	if got := Compute(DayInput{Date: d, Schedule: sc, Hours: &LeaveHours{Name: "زمنية", From: 480, To: 720}, Now: now}); got.Status != StAbsent {
		t.Errorf("TestRule_5_1_HalfShiftLeaveNoCheckInAbsent: %s", got.Status)
	}
}
