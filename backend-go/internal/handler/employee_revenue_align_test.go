package handler

import (
	"testing"

	"staffmange-api/internal/repository"
)

// (دازاي 11-29) تبويب الإيراد = نفس رقم التقييم، والتقسيم بنسبته.
func TestAlignRevenue(t *testing.T) {
	rows := []EmployeeRevenueRow{
		{EmployeeID: "a", InHouse: 100, OnSite: 300, Total: 400},
		{EmployeeID: "b", OnSite: 200, Total: 200}, // ما إله فلوس رسمية (مثلاً ترك الشغل أو بلا فاتورة)
	}
	rev := []repository.RevenueRow{{EmployeeID: "a", Kind: "WORK", Amount: 700}, {EmployeeID: "a", Kind: "GPS", Amount: 100}, {EmployeeID: "a", Kind: "BOOKED", Amount: 999}}
	out := alignRevenue(rows, rev)
	if len(out) != 1 || out[0].Total != 800 || out[0].InHouse != 200 || out[0].OnSite != 600 {
		t.Fatalf("غلط: %+v", out)
	}
}
