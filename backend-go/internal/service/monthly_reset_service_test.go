package service

import (
	"testing"
	"time"
)

func TestResetDue(t *testing.T) {
	at := func(d, h int) time.Time { return time.Date(2026, 10, d, h, 0, 0, 0, debriefLoc) }
	cases := []struct {
		t    time.Time
		want bool
	}{{at(1, 0), true}, {at(1, 9), true}, {at(15, 23), true}} // (11-29) أول الشهر — والعلامة تمنع التكرار
	for _, c := range cases {
		if got := resetDue(c.t); got != c.want {
			t.Errorf("%v: got %v want %v", c.t, got, c.want)
		}
	}
}

// (11-29) فترة التقييم = الشهر الميلادي.
func TestScorePeriod(t *testing.T) {
	at := func(m time.Month, d, h int) time.Time { return time.Date(2026, m, d, h, 0, 0, 0, debriefLoc) }
	key, from, to := MonthRange("", at(11, 27, 10))
	if key != "2026-11" || from.Format("2006-01-02") != "2026-11-01" || to.Format("2006-01-02") != "2026-12-01" {
		t.Fatalf("27/11 → %s %v %v", key, from, to)
	}
	if key, _, _ := MonthRange("", at(12, 1, 1)); key != "2026-12" {
		t.Fatalf("1/12 → %s", key)
	}
	if _, from, _ := MonthRange("2027-01", time.Now()); from.Format("2006-01-02") != "2027-01-01" {
		t.Fatalf("2027-01 from %v", from)
	}
}
