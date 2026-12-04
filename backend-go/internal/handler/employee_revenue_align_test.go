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

// (12-04 بلاغ #70) «داخل الشركة» = قيمة الشغل الداخلي (تقدير) — تبين بعمودها وما تغيّر المجموع،
// والي شغله داخلي بس يطلع بالقائمة.
func TestRule_70_MergeInternal(t *testing.T) {
	rows := []EmployeeRevenueRow{{EmployeeID: "a", Name: "أ", OnSite: 500, Total: 500, Bookings: 2}}
	out := mergeInternal(rows, []internalShare{
		{EmployeeID: "a", Name: "أ", Amount: 120.4, Bookings: 1},
		{EmployeeID: "b", Name: "ب", Amount: 80, Bookings: 1},
		{EmployeeID: "c", Name: "ج", Amount: 0, Bookings: 0},
	})
	if len(out) != 2 {
		t.Fatalf("TestRule_70_MergeInternal: %+v", out)
	}
	if a := out[0]; a.EmployeeID != "a" || a.InHouse != 120 || a.Total != 500 || a.Bookings != 3 {
		t.Errorf("TestRule_70_InternalNotInTotal: %+v", a)
	}
	if b := out[1]; b.EmployeeID != "b" || b.InHouse != 80 || b.Total != 0 {
		t.Errorf("TestRule_70_InternalOnlyListed: %+v", b)
	}
}
