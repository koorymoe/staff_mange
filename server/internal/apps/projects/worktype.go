package projects

import (
	"context"
	"database/sql"
	"strings"

	"alamani/internal/apps/settings"
	"alamani/internal/core"
	"alamani/internal/platform/db"
)

// ═══ أنواع الأعمال (نقل «إعدادات إدارة المشاريع — أنواع الأعمال» القديم 12-10) ═══
// القائمة بالإعدادات (settings) مو enum: المالك يضيف ويوقف من «القوائم». المشروع ياخذ نوع واحد (اختياري).

const WorkTypes = "project_work_types"

func init() {
	settings.RegisterList(settings.List{Kind: WorkTypes, App: "projects", LabelAr: "أنواع أعمال المشاريع"})
	db.Register(db.Migration{Version: 105, App: "projects", Name: "work_types", SQL: `
ALTER TABLE projects ADD COLUMN work_type_id uuid REFERENCES settings_items(id);
CREATE INDEX projects_work_type ON projects (work_type_id) WHERE work_type_id IS NOT NULL;
-- نفس قائمة القديم (طاقة شمسية … أخرى)
INSERT INTO settings_items (kind, code, name_ar, sort_order) VALUES
	('project_work_types', 'solar', 'طاقة شمسية', 10), ('project_work_types', 'cameras', 'كاميرات', 20),
	('project_work_types', 'smart_home', 'بيت ذكي', 30), ('project_work_types', 'networks', 'شبكات', 40),
	('project_work_types', 'fire_alarm', 'إنذار حريق', 50), ('project_work_types', 'locks', 'أقفال وحاكيات', 60),
	('project_work_types', 'satellite', 'ستلايت', 70), ('project_work_types', 'sound', 'منظومة صوت', 80),
	('project_work_types', 'other', 'أخرى', 90)
ON CONFLICT (kind, code) DO NOTHING;
`})
}

func checkWorkType(ctx context.Context, tx *sql.Tx, id string) error {
	if strings.TrimSpace(id) == "" {
		return nil
	}
	return settings.Check(ctx, tx, WorkTypes, id)
}

// SetWorkType صاحب المشروع (أو الرئيس) يغيّر نوع العمل؛ فاضي = يشيله.
func (s *Service) SetWorkType(ctx context.Context, by core.Actor, id, workType string) error {
	workType = strings.TrimSpace(workType)
	return s.tx(ctx, func(tx *sql.Tx) error {
		h, _, err := s.open(ctx, tx, by, id, manageAccess)
		if err != nil {
			return err
		}
		if err := checkWorkType(ctx, tx, workType); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE projects SET work_type_id = $2 WHERE id = $1`, h.id, nz(workType)); err != nil {
			return err
		}
		return record(ctx, tx, by, ActOwn, h.id, map[string]any{"workType": workType}, "")
	})
}
