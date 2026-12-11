package pm

import (
	"testing"
	"time"
)

func tp(s string) *time.Time { v := d(s); return &v }

// سلسلة: أ (خلصت) ← ب (شغّالة 50%) ← ج (ما بدت)، ود موازية بفسحة.
func TestCpmChainFromToday(t *testing.T) {
	tasks := []CpmTask{
		{ID: "a", Name: "أ", PlannedStart: d("2026-01-01"), PlannedEnd: d("2026-01-10"), ActualStart: tp("2026-01-01"), ActualEnd: tp("2026-01-12"), Progress: 100},
		{ID: "b", Name: "ب", Pred: "a", PlannedStart: d("2026-01-11"), PlannedEnd: d("2026-01-30"), ActualStart: tp("2026-01-13"), Progress: 50},
		{ID: "c", Name: "ج", Pred: "b", PlannedStart: d("2026-01-31"), PlannedEnd: d("2026-02-09")},
		{ID: "x", Name: "د", PlannedStart: d("2026-02-01"), PlannedEnd: d("2026-02-05")},
	}
	r := Cpm(tasks, d("2026-01-25"))
	// ب مدتها 20 يوم، باقي 10 ← تخلص 25+9 = 02-03. ج تبدي 02-04 وتخلص 02-13 (10 أيام).
	if r.Rows[1].ForecastEnd != "2026-02-03" || r.Rows[2].ForecastStart != "2026-02-04" || r.Rows[2].ForecastEnd != "2026-02-13" {
		t.Fatalf("forward %+v %+v", r.Rows[1], r.Rows[2])
	}
	if r.ForecastFinish != "2026-02-13" || r.PlannedFinish != "2026-02-09" || r.SlipDays != 4 {
		t.Fatalf("finish %+v", r)
	}
	if !r.Rows[1].Critical || !r.Rows[2].Critical || r.Rows[0].Critical || r.Rows[0].Float != 0 {
		t.Fatalf("critical %+v", r.Rows)
	}
	if r.Rows[3].Critical || r.Rows[3].Float != 8 { // تخلص 02-05 والمشروع 02-13
		t.Fatalf("float %+v", r.Rows[3])
	}
	if r.Rows[2].Slip != 4 || len(r.CriticalPath) != 2 || r.CriticalPath[0] != "ب" {
		t.Fatalf("path %+v slip %d", r.CriticalPath, r.Rows[2].Slip)
	}
}

func TestCpmCycleAndPastStart(t *testing.T) {
	tasks := []CpmTask{
		{ID: "a", Name: "أ", Pred: "b", PlannedStart: d("2026-01-01"), PlannedEnd: d("2026-01-05")},
		{ID: "b", Name: "ب", Pred: "a", PlannedStart: d("2026-01-06"), PlannedEnd: d("2026-01-10")},
	}
	r := Cpm(tasks, d("2026-03-01"))
	if !r.Rows[0].Cycle {
		t.Fatalf("الحلقة ما انكشفت %+v", r.Rows)
	}
	// أ ما بدت ومخططها فات ← تبدي اليوم؛ ب بعدها.
	if r.Rows[0].ForecastStart != "2026-03-01" || r.Rows[1].ForecastStart != "2026-03-06" || r.ForecastFinish != "2026-03-10" {
		t.Fatalf("%+v", r)
	}
	if len(Cpm(nil, d("2026-01-01")).Rows) != 0 {
		t.Fatal("فارغ")
	}
}
