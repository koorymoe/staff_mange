package pm

import "testing"

func TestIpcBasic(t *testing.T) {
	// عقد 100 مليون، مقدمة 20 مليون، محتجز 5%. المنجز التراكمي 40 مليون، السابق 10.
	o, ok := Ipc(IpcInput{GrossToDate: 40e6, PrevGross: 10e6, RetentionPct: 5, ContractValue: 100e6, AdvanceAmount: 20e6, AdvanceRecovered: 2e6, Deductions: 500000})
	if !ok {
		t.Fatal("لازم يمشي")
	}
	if o.ThisGross != 30e6 || o.Retention != 1.5e6 || o.AdvanceRecovery != 6e6 || o.Net != 30e6-1.5e6-6e6-500000 {
		t.Fatalf("%+v", o)
	}
}

func TestIpcAdvanceCapped(t *testing.T) {
	// الباقي من المقدمة مليون بس — ما يسترد أكثر.
	o, ok := Ipc(IpcInput{GrossToDate: 90e6, PrevGross: 60e6, ContractValue: 100e6, AdvanceAmount: 20e6, AdvanceRecovered: 19e6})
	if !ok || o.AdvanceRecovery != 1e6 || o.Net != 29e6 {
		t.Fatalf("%+v %v", o, ok)
	}
}

func TestIpcRejects(t *testing.T) {
	if _, ok := Ipc(IpcInput{GrossToDate: 5, PrevGross: 10}); ok {
		t.Fatal("التراكمي أقل من السابق لازم ينرفض")
	}
	if _, ok := Ipc(IpcInput{GrossToDate: 100, Deductions: 200}); ok {
		t.Fatal("صافي سالب لازم ينرفض")
	}
}
