package pm

import "math"

// ═══ 🧮 المستخلص (IPC) — حساب صافي بلا قاعدة ═══
//
// المنجز التراكمي لحد هالمستخلص − المنجز بالمستخلصات السابقة = منجز هالفترة.
// منه ينحجز المحتجز (نسبة الضمان)، وينسترد جزء من المقدمة بنفس نسبتها من العقد
// (بس مو أكثر من الباقي منها)، وتنطرح الخصومات اليدوية ← الصافي المستحق.

// IpcInput مدخلات المستخلص.
type IpcInput struct {
	GrossToDate      float64 // المنجز التراكمي (بالدينار)
	PrevGross        float64 // مجموع منجز المستخلصات السابقة غير الملغاة
	RetentionPct     float64 // 0–30
	ContractValue    float64 // قيمة العقد (للزبون: بعد التغييرات؛ للباطن: قيمة عقد الباطن)
	AdvanceAmount    float64 // المقدمة المدفوعة كلها
	AdvanceRecovered float64 // المسترد منها بالمستخلصات السابقة
	Deductions       float64 // خصومات يدوية (مواد مجهزة من عدنا مثلاً) — مو غرامات
}

// IpcOut الناتج — كله دنانير كاملة.
type IpcOut struct {
	ThisGross       float64 `json:"thisGross"`
	Retention       float64 `json:"retention"`
	AdvanceRecovery float64 `json:"advanceRecovery"`
	Deductions      float64 `json:"deductions"`
	Net             float64 `json:"net"`
}

// Ipc يحسب المستخلص. ok=false إذا المنجز التراكمي أقل من السابق أو الصافي يطلع سالب.
func Ipc(in IpcInput) (IpcOut, bool) {
	r := func(v float64) float64 { return math.Round(v) }
	o := IpcOut{ThisGross: r(in.GrossToDate) - r(in.PrevGross), Deductions: r(in.Deductions)}
	if o.ThisGross < 0 || o.Deductions < 0 {
		return o, false
	}
	o.Retention = r(o.ThisGross * in.RetentionPct / 100)
	if in.AdvanceAmount > 0 && in.ContractValue > 0 {
		left := r(in.AdvanceAmount) - r(in.AdvanceRecovered)
		rec := r(o.ThisGross * in.AdvanceAmount / in.ContractValue)
		if rec > left {
			rec = left
		}
		if rec > 0 {
			o.AdvanceRecovery = rec
		}
	}
	o.Net = o.ThisGross - o.Retention - o.AdvanceRecovery - o.Deductions
	return o, o.Net >= 0
}
