package costcalc

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 104, App: "costcalc", Name: "network_prices", SQL: `
-- تسعيرة حاسبة الشبكات (نقل NetworkPriceItem القديم — 12-10). الفلوس بالدينار الكامل.
CREATE TABLE cost_network_items (
	id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	label          text NOT NULL CHECK (length(btrim(label)) BETWEEN 2 AND 120),
	unit           text NOT NULL DEFAULT 'قطعة' CHECK (length(btrim(unit)) BETWEEN 1 AND 30),
	mode           text NOT NULL CHECK (mode IN ('flat','tiered','bracket')),
	base_price     numeric(14,0) NOT NULL DEFAULT 0 CHECK (base_price >= 0),
	included_qty   numeric(10,2) NOT NULL DEFAULT 0 CHECK (included_qty >= 0),
	extra_per_unit numeric(14,0) NOT NULL DEFAULT 0 CHECK (extra_per_unit >= 0),
	brackets       jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(brackets) = 'array'),
	note           text CHECK (note IS NULL OR length(note) <= 500),
	sort_order     integer NOT NULL DEFAULT 0,
	CHECK (mode <> 'flat' OR base_price > 0),
	CHECK (mode <> 'tiered' OR (base_price > 0 AND included_qty > 0)),
	CHECK (mode <> 'bracket' OR jsonb_array_length(brackets) > 0),
	updated_by     uuid NOT NULL REFERENCES accounts(id),
	updated_at     timestamptz NOT NULL DEFAULT now(),
	active         boolean NOT NULL DEFAULT true,
	deactivated_at timestamptz,
	deactivated_by uuid REFERENCES accounts(id),
	reason         text,
	CHECK (active OR (deactivated_at IS NOT NULL AND deactivated_by IS NOT NULL AND length(btrim(reason)) >= 3))
);
CREATE UNIQUE INDEX cost_network_items_label ON cost_network_items (lower(btrim(label))) WHERE active;
CREATE FUNCTION costcalc_no_delete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'costcalc: ماكو حذف — الفقرة توقف بسبب'; END $$;
CREATE TRIGGER cost_network_items_no_delete BEFORE DELETE ON cost_network_items FOR EACH ROW EXECUTE FUNCTION costcalc_no_delete();
`})
}

func init() {
	db.Register(db.Migration{Version: 107, App: "costcalc", Name: "pricing_formulas", SQL: `
-- معادلات التسعير (طلب المالك 12-10): تحوّل كلفة الشغل لسعر الزبون، بأسلوب الإكسل (IF وغيرها).
-- التعديل = نسخة جديدة والقديمة تنطفي بسبب، حتى يبقى تاريخ كل معادلة. معادلة فعّالة وحدة لكل حاسبة.
CREATE TABLE cost_pricing_formulas (
	id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	target         text NOT NULL CHECK (target IN ('general','network','camera')),
	name           text NOT NULL CHECK (length(btrim(name)) BETWEEN 2 AND 120),
	expr           text NOT NULL CHECK (length(btrim(expr)) BETWEEN 1 AND 2000),
	note           text CHECK (note IS NULL OR length(note) <= 500),
	created_by     uuid NOT NULL REFERENCES accounts(id),
	created_at     timestamptz NOT NULL DEFAULT now(),
	active         boolean NOT NULL DEFAULT true,
	deactivated_at timestamptz,
	deactivated_by uuid REFERENCES accounts(id),
	reason         text,
	CHECK (active OR (deactivated_at IS NOT NULL AND deactivated_by IS NOT NULL AND length(btrim(reason)) >= 3))
);
CREATE UNIQUE INDEX cost_pricing_formulas_one ON cost_pricing_formulas (target) WHERE active;
CREATE INDEX cost_pricing_formulas_hist ON cost_pricing_formulas (target, created_at DESC);
CREATE TRIGGER cost_pricing_formulas_no_delete BEFORE DELETE ON cost_pricing_formulas FOR EACH ROW EXECUTE FUNCTION costcalc_no_delete();
-- النسخة ما تتعدل: بس تنطفي (مرة وحدة)
CREATE FUNCTION cost_pricing_formulas_fixed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF NEW.target <> OLD.target OR NEW.name <> OLD.name OR NEW.expr <> OLD.expr OR NEW.note IS DISTINCT FROM OLD.note
		OR NEW.created_by <> OLD.created_by OR NEW.created_at <> OLD.created_at OR NOT OLD.active OR NEW.active THEN
		RAISE EXCEPTION 'costcalc: المعادلة ما تتعدل — اكتب نسخة جديدة';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER cost_pricing_formulas_fixed BEFORE UPDATE ON cost_pricing_formulas FOR EACH ROW EXECUTE FUNCTION cost_pricing_formulas_fixed();
`})
}
