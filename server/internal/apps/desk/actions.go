package desk

import "alamani/internal/core"

var (
	// ActFollow أرقام الشركة كلها (حجوزات، شكاوى، دوام، إيراد) — مو مربوطة بوحدة، فتنعطى على مستوى الشركة بس.
	ActFollow = core.Define(core.ActionDef{Code: "desk.follow", LabelAr: "يشوف «المتابعة» بمكتب المدير: أرقام الشركة اليوم (الحجوزات، الشكاوى، الدوام، الإيراد)", GlobalOnly: true})
)
