package devplans

import "alamani/internal/platform/db"

func init() {
	// مراجعة 12-04: اللي كتب الخطة ما يعتمدها (چان الشرط على اللي رفعها بس).
	db.Register(db.Migration{Version: 72, App: "devplans", Name: "dev_plans_no_creator_review", SQL: `
ALTER TABLE dev_plans ADD CONSTRAINT dev_plans_creator_not_reviewer CHECK (reviewed_by IS NULL OR reviewed_by <> created_by);
`})
}
