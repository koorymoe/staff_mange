package projects

import "alamani/internal/platform/db"

// مراجعة الهجوم C14: سقف المبالغ بالقاعدة هم (نفس حد العروض 999,999,999,999) — بلا سقف چان مجموع دفعتين يفيض ويطيّح القوائم.
// NOT VALID: القديم ما ينفحص، والدفعة/الطلب المتجاوز ينلغي/ينرفض بس (ما ينأكد ولا ينوافق عليه).
func init() {
	db.Register(db.Migration{Version: 79, App: "projects", Name: "amount_caps", SQL: `
ALTER TABLE project_payments ADD CONSTRAINT project_payments_cap CHECK (amount <= 999999999999 OR status = 'cancelled') NOT VALID;
ALTER TABLE project_contract_changes ADD CONSTRAINT project_contract_changes_cap CHECK (new_value <= 999999999999 OR status IN ('rejected','withdrawn')) NOT VALID;
`})
}
