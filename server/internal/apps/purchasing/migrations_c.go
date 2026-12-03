package purchasing

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 38, App: "purchasing", Name: "purchasing_project_requests", SQL: `
-- المشاريع ٥.٢: طلب مواد للمشروع — مربوط برقمه، واللي يتوفر ينصرف للمشروع
ALTER TABLE material_requests ADD COLUMN project_id uuid REFERENCES projects(id);
ALTER TABLE material_requests DROP CONSTRAINT material_requests_kind_check;
ALTER TABLE material_requests ADD CONSTRAINT material_requests_kind_check CHECK (kind IN ('customer','internal','project'));
ALTER TABLE material_requests ADD CONSTRAINT material_requests_project_kind CHECK ((kind = 'project') = (project_id IS NOT NULL));
CREATE INDEX material_requests_project ON material_requests (project_id) WHERE project_id IS NOT NULL;
`})
}
