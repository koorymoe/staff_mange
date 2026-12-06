package services_test

import (
	"context"
	"testing"
	"time"

	"alamani/internal/apps/services"
	"alamani/internal/apps/settings"
	"alamani/internal/apptest"
	"alamani/internal/core"
)

// TestFix_C29_QtyRoundedBeforePricing (مراجعة الهجوم) الكمية تنحسب بدقة العمود (مرتبتين) — المبلغ يطابق الكمية المخزونة والمطبوعة:
// 10.004 بالدرجات = 10.00 ← درجة «لحد 10» (مو «أكثر من 10»)، و0.0149 × مليون = 0.01 ← 10,000 (مو 14,900).
func TestFix_C29_QtyRoundedBeforePricing(t *testing.T) {
	e := apptest.Setup(t, func(rt *core.Router, e *apptest.Env) {
		settings.Mount(rt, &settings.Service{DB: e.DB})
		services.Mount(rt, services.New(e.DB))
	})
	ctx, sv, own := context.Background(), services.New(e.DB), e.OwnerActor()
	svc, err := sv.Create(ctx, own, services.SvcIn{Code: "cable", NameAr: "كيبل", Category: "cctv"})
	if err != nil {
		t.Fatal(err)
	}
	item := func(code, mode string, p services.Params) {
		t.Helper()
		it, err := sv.AddItem(ctx, own, svc, services.ItemIn{Code: code, NameAr: "بند " + code, Mode: mode})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := sv.SetPrice(ctx, own, it, services.PriceIn{Params: p, From: apptest.Day(0), Reason: "سعر"}); err != nil {
			t.Fatal(err)
		}
	}
	item("steps", services.ModeSteps, services.Params{Bands: []services.Band{{UpTo: 10, Amount: 100000}, {Amount: 500000}}})
	item("unit", services.ModePerUnit, services.Params{Amount: 1000000})
	q, err := services.QuoteAt(ctx, e.DB, svc, []services.Line{{Item: "steps", Qty: 10.004}, {Item: "unit", Qty: 0.0149}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if l := q.Lines[0]; l.Qty != 10 || l.Total != 100000 {
		t.Errorf("TestFix_C29_StepsOnStoredQty: %v × = %d", l.Qty, l.Total)
	}
	if l := q.Lines[1]; l.Qty != 0.01 || l.Total != 10000 {
		t.Errorf("TestFix_C29_PerUnitOnStoredQty: %v × = %d", l.Qty, l.Total)
	}
	if q.Total != 110000 {
		t.Errorf("المجموع: %d", q.Total)
	}
	// تنقص تحت 0.01 بعد التقريب = خطأ واضح (مو بند ببلاش)
	if _, err := services.QuoteAt(ctx, e.DB, svc, []services.Line{{Item: "unit", Qty: 0.004}}, time.Now()); err == nil {
		t.Error("كمية 0.004 تنقرّب صفر — لازم ترفض")
	}
}
