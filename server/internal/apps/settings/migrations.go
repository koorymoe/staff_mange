package settings

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 11, App: "settings", Name: "reference_lists", SQL: `
CREATE TABLE settings_items (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	kind        text NOT NULL CHECK (kind ~ '^[a-z][a-z0-9_]{1,40}$'),
	code        text NOT NULL CHECK (code ~ '^[a-z0-9][a-z0-9_]{0,40}$'),
	name_ar     text NOT NULL CHECK (length(btrim(name_ar)) BETWEEN 2 AND 80),
	sort_order  integer NOT NULL DEFAULT 0 CHECK (sort_order BETWEEN 0 AND 10000),
	active      boolean NOT NULL DEFAULT true,
	deactivated_at timestamptz,
	deactivated_by uuid REFERENCES accounts(id),
	reason      text,
	created_by  uuid REFERENCES accounts(id),
	created_at  timestamptz NOT NULL DEFAULT now(),
	updated_by  uuid REFERENCES accounts(id),
	updated_at  timestamptz NOT NULL DEFAULT now(),
	UNIQUE (kind, code),
	CHECK (active OR (deactivated_at IS NOT NULL AND length(btrim(reason)) >= 3))
);
CREATE UNIQUE INDEX settings_items_name_once ON settings_items (kind, lower(btrim(name_ar))) WHERE active;

CREATE FUNCTION settings_items_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'settings: ماكو حذف — يتوقف بسبب'; END IF;
	IF NEW.kind IS DISTINCT FROM OLD.kind OR NEW.code IS DISTINCT FROM OLD.code THEN
		RAISE EXCEPTION 'settings: القائمة والرمز ما يتغيرون';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER settings_items_guard BEFORE UPDATE OR DELETE ON settings_items FOR EACH ROW EXECUTE FUNCTION settings_items_guard();
`})
}
