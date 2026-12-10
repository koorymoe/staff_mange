package pm

import "testing"

func TestRentScheduleYearMonthly(t *testing.T) {
	p := RentSchedule(d("2026-01-01"), d("2026-12-31"), 500_000, 1)
	if len(p) != 12 || p[0].Amount != 500_000 || p[11].To != d("2026-12-31") || p[11].Amount != 500_000 {
		t.Fatalf("%d %+v", len(p), p[len(p)-1])
	}
}

func TestRentScheduleQuarterPartial(t *testing.T) {
	// 2026-01-15 لحد 2026-08-14 = فترتين كاملات (3 أشهر) + شهر من الثالثة.
	p := RentSchedule(d("2026-01-15"), d("2026-08-14"), 1_000_000, 3)
	if len(p) != 3 || p[0].Amount != 3_000_000 || p[1].From != d("2026-04-15") || p[2].To != d("2026-08-14") {
		t.Fatalf("%+v", p)
	}
	// الثالثة: 15/7 لحد 14/8 = 31 يوم من 92 يوم (15/7 → 15/10)
	if p[2].Amount != 1_010_870 {
		t.Fatalf("partial %v", p[2].Amount)
	}
}

func TestRentScheduleMonthEnd(t *testing.T) {
	p := RentSchedule(d("2026-01-31"), d("2026-04-29"), 100, 1)
	if p[1].From != d("2026-02-28") || p[2].From != d("2026-03-31") {
		t.Fatalf("%+v", p)
	}
}
