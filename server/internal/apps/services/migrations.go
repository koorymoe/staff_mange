package services

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 22, App: "services", Name: "catalog_prices", SQL: `
-- ═══ الخدمة وإعداداتها (قواعد الخدمات ١–٢) ═══
CREATE TABLE services (
	id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code              text NOT NULL UNIQUE CHECK (code ~ '^[a-z][a-z0-9_]{1,40}$'),
	name_ar           text NOT NULL CHECK (length(btrim(name_ar)) BETWEEN 2 AND 120),
	description       text CHECK (description IS NULL OR length(description) <= 2000),
	-- ٢.٦ النوع مأشّر دائماً (قواعد الورق والفواتير تعتمد عليه)
	category          text NOT NULL CHECK (category IN ('gps','dashcam','cctv','solar','network','smart_home','alarm','decor','other')),
	sla_hours         integer NOT NULL DEFAULT 48 CHECK (sla_hours BETWEEN 1 AND 8760), -- ٢.١
	skills            uuid[] NOT NULL DEFAULT '{}',                                     -- ٢.٢ من قائمة skills
	requires_devices  boolean NOT NULL DEFAULT false,                                   -- ٢.٣
	min_photos        integer NOT NULL DEFAULT 0 CHECK (min_photos BETWEEN 0 AND 50),   -- ٢.٤
	owner_position_id uuid REFERENCES org_positions(id),                                -- ٢.٥ مسؤول الخدمة
	sort_order        integer NOT NULL DEFAULT 0,
	active            boolean NOT NULL DEFAULT true,
	deactivated_at    timestamptz,
	deactivated_by    uuid REFERENCES accounts(id),
	reason            text,
	created_by        uuid REFERENCES accounts(id),
	created_at        timestamptz NOT NULL DEFAULT now(),
	updated_at        timestamptz NOT NULL DEFAULT now(),
	CHECK (active OR (deactivated_at IS NOT NULL AND length(btrim(reason)) >= 3))
);
CREATE UNIQUE INDEX services_name_once ON services (name_ar) WHERE active;

-- ═══ بنود الأسعار (٣.١): هوية البند ونمطه ثابتين، والسعر نفسه بجدول منفصل بتواريخ ═══
CREATE TABLE service_price_items (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	service_id  uuid NOT NULL REFERENCES services(id),
	code        text NOT NULL CHECK (code ~ '^[a-z][a-z0-9_]{1,40}$'),
	name_ar     text NOT NULL CHECK (length(btrim(name_ar)) BETWEEN 2 AND 120),
	unit_label  text CHECK (unit_label IS NULL OR length(btrim(unit_label)) BETWEEN 1 AND 30), -- جهاز، متر، لوح…
	mode        text NOT NULL CHECK (mode IN ('fixed','per_unit','tiers','steps')),
	sort_order  integer NOT NULL DEFAULT 0,
	active      boolean NOT NULL DEFAULT true,
	deactivated_at timestamptz,
	reason      text,
	created_by  uuid REFERENCES accounts(id),
	created_at  timestamptz NOT NULL DEFAULT now(),
	UNIQUE (service_id, code),
	CHECK (active OR (deactivated_at IS NOT NULL AND length(btrim(reason)) >= 3))
);

-- ٣.٢ السعر بتاريخ سريان، ما يتداخل، ما يتعدل — الجديد يسكّر القديم
CREATE TABLE service_prices (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	item_id     uuid NOT NULL REFERENCES service_price_items(id),
	params      jsonb NOT NULL CHECK (jsonb_typeof(params) = 'object'),
	valid_from  date NOT NULL,
	valid_to    date,
	reason      text NOT NULL CHECK (length(btrim(reason)) >= 3),
	created_by  uuid REFERENCES accounts(id),
	created_at  timestamptz NOT NULL DEFAULT now(),
	CHECK (valid_to IS NULL OR valid_to >= valid_from),
	CONSTRAINT service_price_no_overlap EXCLUDE USING gist (item_id WITH =, daterange(valid_from, valid_to, '[]') WITH &&)
);

CREATE FUNCTION services_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'services: ماكو حذف — أوقفه بسبب'; END IF;
	-- كل جدول بفرعه: plpgsql يقرا حقول NEW حتى لو الشرط الأول كذب
	IF TG_TABLE_NAME = 'services' THEN
		IF (NEW.code, NEW.created_by, NEW.created_at) IS DISTINCT FROM (OLD.code, OLD.created_by, OLD.created_at) THEN
			RAISE EXCEPTION 'services: رمز الخدمة ما يتغير';
		END IF;
	ELSIF TG_TABLE_NAME = 'service_price_items' THEN
		IF (NEW.service_id, NEW.code, NEW.mode, NEW.created_at) IS DISTINCT FROM (OLD.service_id, OLD.code, OLD.mode, OLD.created_at) THEN
			RAISE EXCEPTION 'services: رمز البند ونمطه ما يتغيرون — سوّي بند جديد';
		END IF;
	ELSIF to_jsonb(NEW) - 'valid_to' IS DISTINCT FROM to_jsonb(OLD) - 'valid_to' THEN
		RAISE EXCEPTION 'services: السعر ما يتعدل — حط سعر جديد من تاريخ';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER services_guard BEFORE UPDATE OR DELETE ON services FOR EACH ROW EXECUTE FUNCTION services_guard();
CREATE TRIGGER service_price_items_guard BEFORE UPDATE OR DELETE ON service_price_items FOR EACH ROW EXECUTE FUNCTION services_guard();
CREATE TRIGGER service_prices_guard BEFORE UPDATE OR DELETE ON service_prices FOR EACH ROW EXECUTE FUNCTION services_guard();
`})
	// دازاي 12-03: نمطين من الشبكات بالقديم (مقطوع + زيادة، وسعر الوحدة حسب الكمية)
	db.Register(db.Migration{Version: 23, App: "services", Name: "price_modes_base_extra_volume", SQL: `
ALTER TABLE service_price_items DROP CONSTRAINT service_price_items_mode_check;
ALTER TABLE service_price_items ADD CONSTRAINT service_price_items_mode_check
	CHECK (mode IN ('fixed','per_unit','tiers','steps','base_extra','volume'));
`})
	// دازاي 12-03: التعارض بالوقت مو بالوردية — كل خدمة إلها مدة تقديرية، والحجز ياخذها افتراضياً
	db.Register(db.Migration{Version: 27, App: "services", Name: "duration", SQL: `
ALTER TABLE services ADD COLUMN duration_minutes integer NOT NULL DEFAULT 60 CHECK (duration_minutes BETWEEN 15 AND 720);
`})
}
