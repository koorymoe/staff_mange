package pm

import (
	"math"
	"strings"
	"testing"
	"time"
)

func d(s string) time.Time   { t, _ := time.Parse("2006-01-02", s); return t }
func dp(s string) *time.Time { t := d(s); return &t }

// مشروع 100 يوم، بيومه الخمسين: المفروض نص الشغل. منجز 40% والمصروف أكثر من المكتسب.
func TestComputeEarnedValue(t *testing.T) {
	in := Input{
		Today: d("2026-02-19"), Status: "active", ContractValue: 120_000_000, RetentionPct: 5,
		Start: dp("2026-01-01"), End: dp("2026-04-10"),
		Tasks:     []Task{{Name: "كله", Weight: 1, PlannedStart: d("2026-01-01"), PlannedEnd: d("2026-04-10"), Progress: 40}},
		Boq:       []Boq{{Qty: 100, DoneQty: 40, UnitCost: 1_000_000, UnitPrice: 1_200_000}},
		CostTotal: 50_000_000,
		Billings:  []Billing{{Amount: 30_000_000, PaidAmount: 30_000_000, Status: "paid"}, {Amount: 20_000_000, Status: "invoiced", DueDate: dp("2026-02-01")}},
		Changes:   []Change{{Amount: 10_000_000, Days: 10, Status: "approved"}, {Amount: 5, Status: "pending"}},
		Risks:     []Risk{{Title: "تأخر المواد", Probability: 4, Impact: 4, Open: true}},
	}
	m := Compute(in)
	if math.Abs(m.PlannedPct-0.5) > 0.001 {
		t.Fatalf("المخطط %v", m.PlannedPct)
	}
	if m.BAC != 100_000_000 || m.EV != 40_000_000 || m.AC != 50_000_000 {
		t.Fatalf("BAC/EV/AC %v %v %v", m.BAC, m.EV, m.AC)
	}
	if *m.SPI != 0.8 || *m.CPI != 0.8 || *m.EAC != 125_000_000 {
		t.Fatalf("SPI/CPI/EAC %v %v %v", *m.SPI, *m.CPI, *m.EAC)
	}
	if m.RevisedContract != 130_000_000 || m.ExtraDays != 10 || *m.RevisedEnd != "2026-04-20" || m.ChangesPending != 1 {
		t.Fatalf("العقد المعدّل %v %v %v", m.RevisedContract, m.ExtraDays, *m.RevisedEnd)
	}
	if m.ForecastProfit != 5_000_000 {
		t.Fatalf("الربح المتوقع %v", m.ForecastProfit)
	}
	if m.Billed != 50_000_000 || m.Collected != 30_000_000 || m.Receivable != 20_000_000 || m.OverdueBillings != 1 || m.CashPosition != -20_000_000 {
		t.Fatalf("الفلوس %+v", m)
	}
	if m.Health != "red" || m.HighRisks != 1 || m.DelayDays <= 0 {
		t.Fatalf("الصحة %v %v %v", m.Health, m.HighRisks, m.DelayDays)
	}
}

// بلا مراحل: الإنجاز من جدول الكميات، والمخطط من تواريخ المشروع. وبلا مصاريف CPI ما ينحسب (nil مو صفر).
func TestComputeFromBoqOnly(t *testing.T) {
	m := Compute(Input{Today: d("2026-01-10"), Status: "active", ContractValue: 10_000, Start: dp("2026-01-01"), End: dp("2026-01-10"),
		Boq: []Boq{{Qty: 10, DoneQty: 10, UnitCost: 500}, {Qty: 10, DoneQty: 0, UnitCost: 500}}})
	if m.ActualPct != 0.5 || m.PlannedPct != 1 || m.CPI != nil || m.EAC != nil {
		t.Fatalf("%+v", m)
	}
	if m.Health != "red" {
		t.Fatalf("SPI 0.5 لازم أحمر: %v", m.Health)
	}
	if idle := Compute(Input{Today: d("2026-01-10"), Status: "lead"}); idle.Health != "idle" || idle.SPI != nil {
		t.Fatalf("العرض بعده ما بدى: %+v", idle)
	}
}

func TestPlannedFracBounds(t *testing.T) {
	if plannedFrac(d("2026-01-05"), d("2026-01-05"), d("2026-01-05")) != 1 || plannedFrac(d("2026-01-05"), d("2026-01-09"), d("2026-01-04")) != 0 {
		t.Fatal("الحدود")
	}
	if money(-1234567) != "-1,234,567 د.ع" {
		t.Fatal(money(-1234567))
	}
}

// بعد التسليم: إنذارات الجدول (SPI والمراحل المتأخرة) تسكت، بس الفلوس تبقى تنذر.
func TestComputeHandedOverQuietsSchedule(t *testing.T) {
	in := Input{
		Today: d("2026-03-01"), Status: "closing", ContractValue: 10_000_000, HandedOver: true,
		Start: dp("2026-01-01"), End: dp("2026-02-01"),
		Tasks:    []Task{{Name: "كله", Weight: 1, PlannedStart: d("2026-01-01"), PlannedEnd: d("2026-02-01"), Progress: 50}},
		Billings: []Billing{{Amount: 5_000_000, Status: "invoiced", DueDate: dp("2026-02-15")}},
	}
	m := Compute(in)
	for _, a := range m.Alerts {
		if strings.Contains(a.Text, "متأخر بالجدول") || strings.Contains(a.Text, "تأخير خفيف") || strings.Contains(a.Text, "مرحلة فات موعدها") {
			t.Fatalf("إنذار جدول بعد التسليم: %v", a.Text)
		}
	}
	if m.OverdueBillings != 1 || m.Health != "red" {
		t.Fatalf("إنذار الدفعة المتأخرة لازم يبقى %+v", m.Alerts)
	}
	in.HandedOver = false
	if n := len(Compute(in).Alerts); n <= len(m.Alerts) {
		t.Fatalf("قبل التسليم لازم إنذارات أكثر: %d مقابل %d", n, len(m.Alerts))
	}
}
