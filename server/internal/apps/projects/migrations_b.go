package projects

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 37, App: "projects", Name: "projects_crew_materials_followup", SQL: `
-- ═══ ٥.١ زيارات الكادر: عضو المشاريع يطلب ← إدارة الكوادر توافق وتعيّن (بفحص تعارض الحجوزات) ═══
CREATE TABLE project_visits (
	id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	project_id       uuid NOT NULL REFERENCES projects(id),
	day              date NOT NULL,
	start_min        integer NOT NULL CHECK (start_min BETWEEN 0 AND 1439),
	duration_minutes integer NOT NULL CHECK (duration_minutes BETWEEN 15 AND 720),
	notes            text CHECK (notes IS NULL OR length(notes) <= 1000),
	suggested        uuid[] NOT NULL DEFAULT '{}',   -- الفنيين المقترحين
	status           text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected','done','cancelled')),
	reason           text,
	requested_by     uuid NOT NULL REFERENCES accounts(id),
	decided_by       uuid REFERENCES accounts(id),
	decided_at       timestamptz,
	created_at       timestamptz NOT NULL DEFAULT now(),
	CHECK (status NOT IN ('rejected','cancelled') OR length(btrim(reason)) >= 3),
	CHECK (status = 'pending' OR status = 'cancelled' OR decided_by IS NOT NULL)
);
CREATE INDEX project_visits_day ON project_visits (day, status);
CREATE TABLE project_visit_crew (
	visit_id   uuid NOT NULL REFERENCES project_visits(id),
	account_id uuid NOT NULL REFERENCES accounts(id),
	PRIMARY KEY (visit_id, account_id)
);

-- ═══ ٥.٢ الصرف من المخزن للمشروع برقمه ═══
ALTER TABLE stock_moves ADD COLUMN project_id uuid REFERENCES projects(id);
ALTER TABLE stock_moves ADD CONSTRAINT stock_moves_project_target CHECK (project_id IS NULL OR target = 'project');
CREATE INDEX stock_moves_project ON stock_moves (project_id) WHERE project_id IS NOT NULL;

-- ═══ ٦.٢ المراقبة: مهلة · تصعيد · «المراقب متابع» — بلا نقاط ═══
CREATE TABLE project_deadlines (
	id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	project_id uuid NOT NULL REFERENCES projects(id),
	due        date NOT NULL,
	note       text NOT NULL CHECK (length(btrim(note)) >= 3),
	status     text NOT NULL DEFAULT 'open' CHECK (status IN ('open','met','missed')),
	by_id      uuid NOT NULL REFERENCES accounts(id),
	at         timestamptz NOT NULL DEFAULT now(),
	closed_at  timestamptz
);
CREATE UNIQUE INDEX project_deadlines_one ON project_deadlines (project_id) WHERE status = 'open';
CREATE TABLE project_escalations (
	id         bigserial PRIMARY KEY,
	project_id uuid NOT NULL REFERENCES projects(id),
	note       text NOT NULL CHECK (length(btrim(note)) >= 3),
	by_id      uuid NOT NULL REFERENCES accounts(id),
	at         timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE project_watchers (
	project_id uuid NOT NULL REFERENCES projects(id),
	account_id uuid NOT NULL REFERENCES accounts(id),
	active     boolean NOT NULL DEFAULT true,
	at         timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (project_id, account_id)
);

CREATE FUNCTION projects_followup_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'projects: ماكو حذف'; END IF;
	IF TG_TABLE_NAME IN ('project_escalations','project_visit_crew') THEN RAISE EXCEPTION 'projects: السجل ينضاف بس'; END IF;
	IF TG_TABLE_NAME = 'project_visits' THEN
		IF OLD.status IN ('rejected','done','cancelled') THEN RAISE EXCEPTION 'projects: الزيارة المحسومة ما تنعاد'; END IF;
		IF (NEW.project_id, NEW.day, NEW.start_min, NEW.duration_minutes, NEW.requested_by) IS DISTINCT FROM (OLD.project_id, OLD.day, OLD.start_min, OLD.duration_minutes, OLD.requested_by) THEN
			RAISE EXCEPTION 'projects: موعد الزيارة ثابت — ألغها واطلب غيرها';
		END IF;
	ELSIF TG_TABLE_NAME = 'project_deadlines' THEN
		IF OLD.status <> 'open' THEN RAISE EXCEPTION 'projects: المهلة المحسومة ما تنعاد'; END IF;
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER project_visits_guard BEFORE UPDATE OR DELETE ON project_visits FOR EACH ROW EXECUTE FUNCTION projects_followup_guard();
CREATE TRIGGER project_visit_crew_guard BEFORE UPDATE OR DELETE ON project_visit_crew FOR EACH ROW EXECUTE FUNCTION projects_followup_guard();
CREATE TRIGGER project_deadlines_guard BEFORE UPDATE OR DELETE ON project_deadlines FOR EACH ROW EXECUTE FUNCTION projects_followup_guard();
CREATE TRIGGER project_escalations_guard BEFORE UPDATE OR DELETE ON project_escalations FOR EACH ROW EXECUTE FUNCTION projects_followup_guard();
CREATE TRIGGER project_watchers_guard BEFORE DELETE ON project_watchers FOR EACH ROW EXECUTE FUNCTION projects_followup_guard();
`})
}
