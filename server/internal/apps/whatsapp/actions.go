package whatsapp

import "alamani/internal/core"

var (
	// محادثات الواتساب (نقل «محادثات الواتساب» القديمة 12-10): قناة الشركة الوحدة، ما مربوطة بوحدة.
	ActChats = core.Define(core.ActionDef{Code: "whatsapp.chats", LabelAr: "يشوف محادثات واتساب الشركة ويستلمها ويرد على الزبون ويسكّرها", Kinds: []core.Kind{core.Staff}, Unscoped: "قناة واتساب الشركة وحدة — ما مربوطة بوحدة"})
	// عام لأن Meta هي اللي تنادي: GET للربط بأول مرة (رمز التحقق)، وPOST للوارد — والمعالج يرفض أي جسم بلا توقيع HMAC صحيح بسر التطبيق.
	ActWebhook = core.Define(core.ActionDef{Code: "whatsapp.webhook", LabelAr: "استلام رسائل الواتساب من Meta (عام: Meta تنادي بلا دخول — التوقيع X-Hub-Signature-256 يتفحص بالمعالج، وبلا سر = مرفوض)", Public: true})
)
