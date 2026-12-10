package pm

import (
	"math"
	"time"
)

// ═══ 🏢 جدول أقساط الإيجار — حساب صافي بلا قاعدة ═══
//
// الإيجار شهري، والدفع كل cycle شهر (1/3/6/12) مقدماً ببداية الفترة.
// آخر فترة إذا ناقصة تنحسب بالأيام من قيمة الفترة الكاملة — ماكو رقم مدوّر من الهوا.

// RentPeriod فترة وحدة من الجدول.
type RentPeriod struct {
	From, To time.Time
	Due      time.Time
	Amount   float64
}

// addMonths يضيف أشهر ويثبّت اليوم (31 كانون الثاني + شهر = 28/29 شباط، مو 3 آذار).
func addMonths(t time.Time, n int) time.Time {
	y, m, d := t.Date()
	first := time.Date(y, m+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	if d > last {
		d = last
	}
	return time.Date(first.Year(), first.Month(), d, 0, 0, 0, 0, time.UTC)
}

// RentSchedule الفترات من start لحد end (end آخر يوم بالعقد). الحد 240 فترة.
func RentSchedule(start, end time.Time, monthly float64, cycle int) []RentPeriod {
	start, end = dayOf(start), dayOf(end)
	out := []RentPeriod{}
	if cycle <= 0 || monthly <= 0 || !end.After(start) {
		return out
	}
	full := monthly * float64(cycle)
	for k := 0; k < 240; k++ {
		from := addMonths(start, k*cycle)
		if from.After(end) {
			break
		}
		next := addMonths(start, (k+1)*cycle)
		to := next.AddDate(0, 0, -1)
		amt := full
		if to.After(end) {
			fullDays := next.Sub(from).Hours() / 24
			days := end.Sub(from).Hours()/24 + 1
			amt = full * days / fullDays
			to = end
		}
		out = append(out, RentPeriod{From: from, To: to, Due: from, Amount: math.Round(amt)})
	}
	return out
}
