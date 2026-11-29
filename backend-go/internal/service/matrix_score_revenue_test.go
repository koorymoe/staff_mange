package service

import (
	"testing"
	"time"

	"staffmange-api/internal/repository"
)

// (دازاي 11-13) «ماكو حد — المهم كل موظف يدخّل فلوس أكثر من راتبه»: الي ما يشتغل
// ما يطلع عالي، والي يغطي راتبه وأكثر ياخذ زيادة؛ وكل دور من مصدر شغله.
func TestApplyRevenue(t *testing.T) {
	revenueAdjustsFinal = true
	t.Cleanup(func() { revenueAdjustsFinal = false })
	f := func(v float64) *float64 { return &v }
	from := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	to := from.AddDate(0, 1, 0)
	now := to.Add(time.Hour) // شهر كامل
	rows := []StaffScore{
		{ID: "idle", Group: GroupTechs, Final: f(95)},     // ماكو شغل ولا مشاكل
		{ID: "half", Group: GroupDecor, Final: f(80)}, // غطّى نص راتبه (الديكور هدفه ١٠٠٪ لحد ما ننقّح قواعده — الفني والليدر والتقني ١٣٠٪)
		{ID: "star", Group: GroupSales, Final: f(80)},     // سجّل حجوزات دخّلت ٣ أضعاف راتبه
		{ID: "acct", Group: GroupFinance, Final: f(80)},   // المحاسب ما يدخّل فلوس مباشرة
		{ID: "techSold", Group: GroupTechs, Final: f(80)},
	}
	rev := []repository.RevenueRow{
		{EmployeeID: "half", Kind: "WORK", Amount: 500_000, Jobs: 4},
		{EmployeeID: "star", Kind: "BOOKED", Amount: 6_000_000, Jobs: 20}, // (11-19) هدف البيّاع ٣٠٠٪: ٦ أضعاف = ضعف هدفه
		{EmployeeID: "techSold", Kind: "BOOKED", Amount: 9_000_000, Jobs: 1}, // فني سجّل حجز: مو مصدره
	}
	sal := map[string]float64{"idle": 1_000_000, "half": 1_000_000, "star": 1_000_000, "acct": 1_000_000, "techSold": 1_000_000}
	ApplyRevenue(rows, rev, sal, from, to, now)
	by := map[string]StaffScore{}
	for _, r := range rows {
		by[r.ID] = r
	}
	if *by["idle"].Final != 47.5 {
		t.Fatalf("الي ما دخّل شي ينزل للنص: %v", *by["idle"].Final)
	}
	if *by["half"].Final != 60 || *by["half"].SalaryCoverage != 50 {
		t.Fatalf("نص الراتب = ٧٥٪ من نهائيه: %v", *by["half"].Final)
	}
	if *by["star"].Final != 90 || by["star"].RevenueJobs != 20 {
		t.Fatalf("٣ أضعاف = +١٠ (السقف): %v", *by["star"].Final)
	}
	if *by["acct"].Final != 80 || by["acct"].SalaryCoverage != nil {
		t.Fatal("المحاسب ما ينحسب عليه")
	}
	if by["techSold"].Revenue != 0 {
		t.Fatal("الفني ينحسب من شغله بس، مو من الحجوزات الي سجّلها")
	}
	// نص الشهر: الراتب المتوقع نصه
	rows2 := []StaffScore{{ID: "half", Group: GroupTechs, Final: f(80)}}
	ApplyRevenue(rows2, rev, sal, from, to, from.AddDate(0, 0, 15))
	if *rows2[0].SalaryCoverage != 100 {
		t.Fatalf("بنص الشهر نص الراتب يكفي: %v", *rows2[0].SalaryCoverage)
	}
	// (دازاي 11-17) أول أسبوع: ما دخّل بعد، فالتغطية ما تنقّص الرقم
	rows3 := []StaffScore{{ID: "newbie", Group: GroupTechs, Final: f(80)}}
	ApplyRevenue(rows3, nil, map[string]float64{"newbie": 900000}, from, to, from.AddDate(0, 0, 3))
	if *rows3[0].Final != 80 || !rows3[0].RevenueGrace || rows3[0].RevenueAdj != 0 {
		t.Fatalf("أول أسبوع ما ينقّص: %+v", rows3[0])
	}
	// بعد الأسبوع: ينقّص عادي
	rows4 := []StaffScore{{ID: "newbie", Group: GroupTechs, Final: f(80)}}
	ApplyRevenue(rows4, nil, map[string]float64{"newbie": 900000}, from, to, from.AddDate(0, 0, 10))
	if *rows4[0].Final != 40 || rows4[0].RevenueGrace {
		t.Fatalf("بعد الأسبوع الي ما دخّل ينزل للنص: %+v", rows4[0])
	}
}
