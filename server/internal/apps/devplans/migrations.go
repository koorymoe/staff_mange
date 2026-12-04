package devplans

import (
	_ "alamani/internal/apps/org"
	"alamani/internal/platform/db"
)

// تطوير الوحدة (rules/DEVPLANS.md — ت٧٠ على قرار دازاي 10-30).
func init() {
	db.Register(db.Migration{Version: 70, App: "devplans", Name: "unit_dev_plans", SQL: `
CREATE TABLE dev_plans (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	unit_id     uuid NOT NULL REFERENCES org_units(id),
	month       date NOT NULL CHECK (extract(day FROM month) = 1),
	status      text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','submitted','approved','returned')),
	diagnosis   text CHECK (diagnosis IS NULL OR length(diagnosis) <= 4000),   -- ١.٢ التشخيص
	created_by  uuid NOT NULL REFERENCES accounts(id),
	created_at  timestamptz NOT NULL DEFAULT now(),
	submitted_at timestamptz,
	submitted_by uuid REFERENCES accounts(id),
	reviewed_by uuid REFERENCES accounts(id),
	reviewed_at timestamptz,
	review_note text,
	UNIQUE (unit_id, month),
	CHECK (status = 'draft' OR submitted_at IS NOT NULL),
	CHECK (status <> 'returned' OR length(btrim(review_note)) >= 5),
	CHECK (reviewed_by IS NULL OR reviewed_by <> submitted_by)
);
CREATE TABLE dev_plan_items (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	plan_id     uuid NOT NULL REFERENCES dev_plans(id),
	kind        text NOT NULL CHECK (kind IN ('problem','development')),
	title       text NOT NULL CHECK (length(btrim(title)) BETWEEN 3 AND 200),
	solution    text CHECK (solution IS NULL OR length(solution) <= 2000),   -- ١.٣ المشكلة بخطة حل
	due_date    date NOT NULL,
	owner_id    uuid NOT NULL REFERENCES accounts(id),
	progress    smallint NOT NULL DEFAULT 0 CHECK (progress BETWEEN 0 AND 100),
	done_at     timestamptz,
	removed_at  timestamptz,
	removed_by  uuid REFERENCES accounts(id),
	created_at  timestamptz NOT NULL DEFAULT now(),
	CHECK (kind <> 'problem' OR length(btrim(solution)) >= 5),
	CHECK ((done_at IS NOT NULL) = (progress = 100))
);
CREATE INDEX dev_plan_items_plan ON dev_plan_items (plan_id) WHERE removed_at IS NULL;

CREATE FUNCTION dev_plans_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'devplans: ماكو حذف'; END IF;
	IF (NEW.unit_id, NEW.month, NEW.created_by) IS DISTINCT FROM (OLD.unit_id, OLD.month, OLD.created_by) THEN
		RAISE EXCEPTION 'devplans: الوحدة والشهر ثابتين';
	END IF;
	RETURN NEW;
END $$;
CREATE FUNCTION dev_plan_items_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'devplans: ماكو حذف'; END IF;
	IF OLD.removed_at IS NOT NULL THEN RAISE EXCEPTION 'devplans: البند المشال ما يتعدل'; END IF;
	IF NEW.plan_id <> OLD.plan_id THEN RAISE EXCEPTION 'devplans: البند ما ينقل'; END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER dev_plans_guard BEFORE UPDATE OR DELETE ON dev_plans FOR EACH ROW EXECUTE FUNCTION dev_plans_guard();
CREATE TRIGGER dev_plan_items_guard BEFORE UPDATE OR DELETE ON dev_plan_items FOR EACH ROW EXECUTE FUNCTION dev_plan_items_guard();
`})
}
