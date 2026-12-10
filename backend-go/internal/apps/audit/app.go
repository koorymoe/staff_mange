// Package audit — سجل التدقيق الموحّد (المرحلة ٢ — 12-10)، نفس apps/audit بـv2:
// كل كتابة وكل رفض يمر على النواة ينكتب سطر ما يتعدّل ولا ينحذف.
package audit

import "staffmange-api/internal/core"

func New() *core.SetApp {
	return core.NewSetApp("audit", map[core.Action]core.Rule{
		// أفعال المالك بس ودخول المالك بحساب موظف ما تطلع لغير المالك (بالخدمة)
		"audit.view": core.AdminRule("يطّلع على سجل التدقيق الموحّد: من فعل ماذا ومتى، وكل محاولة مرفوضة"),
	})
}
