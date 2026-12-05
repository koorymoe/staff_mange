package evaluation

import (
	"testing"
	"time"
)

// «المشاريع لكل المجموعات» (EVALUATION): الواكف صفر مرة وحدة مو كل أسبوع، و«بانتظار الزبون» ما ينحسب.
func TestRule_ProjectMoves_StallOnceHoldSkipped(t *testing.T) {
	from := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	wk := func(w, d int) time.Time { return from.AddDate(0, 0, 7*w+d) }
	ev := func(at time.Time) projEvent { return projEvent{Kind: "photo", At: at} }
	st := func(at time.Time, to string) projEvent { return projEvent{Kind: "status", To: to, At: at} }
	created := from.AddDate(0, -1, 0)
	cases := []struct {
		name          string
		evs           []projEvent
		moved, stalls int
	}{
		{"كل أسبوع حركة", []projEvent{ev(wk(0, 1)), ev(wk(1, 1)), ev(wk(2, 1)), ev(wk(3, 1))}, 4, 0},
		{"وقف 3 أسابيع = صفر وحدة", []projEvent{ev(wk(0, 1))}, 1, 1},
		{"وقفتين منفصلتين", []projEvent{ev(wk(1, 1)), ev(wk(3, 1))}, 2, 2},
		// بانتظار الزبون من الأسبوع 1 لحد 3: أسابيع الانتظار ما تنحسب، والرجوع حركة
		{"بانتظار الزبون ما ينحسب", []projEvent{ev(wk(0, 1)), st(wk(0, 3), "hold"), st(wk(3, 2), "active")}, 2, 0},
		{"انتظار بين وقفتين = نفس الوقفة", []projEvent{st(wk(0, 0), "hold"), st(wk(1, 0), "active"), st(wk(1, 6), "hold"), st(wk(2, 6), "active")}, 2, 1},
		{"كله انتظار", []projEvent{st(from.AddDate(0, 0, -3), "hold")}, 0, 0},
		{"المهلة والتصعيد مو حركة", []projEvent{{Kind: "deadline_set", At: wk(0, 1)}, {Kind: "deadline", To: "missed", At: wk(1, 1)}, {Kind: "escalation", At: wk(2, 1)}}, 0, 1},
		{"انكمل بالأسبوع الأول", []projEvent{st(wk(0, 2), "done")}, 1, 0},
	}
	for _, c := range cases {
		m, s := projectWeeks(created, c.evs, from, 4)
		if m != c.moved || s != c.stalls {
			t.Errorf("%s: تحرّك %d ووقف %d (المتوقع %d و%d)", c.name, m, s, c.moved, c.stalls)
		}
	}
	// المشروع الجديد بنص الشهر: الأسابيع قبل إنشاؤه ما تنحسب
	if m, s := projectWeeks(wk(2, 3), []projEvent{ev(wk(2, 4))}, from, 4); m != 1 || s != 1 {
		t.Errorf("مشروع جديد: %d %d", m, s)
	}
}
