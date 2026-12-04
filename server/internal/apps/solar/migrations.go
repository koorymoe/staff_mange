package solar

import "alamani/internal/platform/db"

// الطاقة الشمسية — المرحلة أ: الاستفسار (rules/SOLAR.md، مسودة ت٥٧).
func init() {
	db.Register(db.Migration{Version: 58, App: "solar", Name: "solar_inquiries", SQL: `
-- ٤ جدول الأجهزة والأحجام (يدوي)
CREATE TABLE solar_settings (
	id         boolean PRIMARY KEY DEFAULT true CHECK (id),
	appliances jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(appliances) = 'array'),
	bands      jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(bands) = 'array'),
	updated_by uuid REFERENCES accounts(id),
	updated_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO solar_settings DEFAULT VALUES;

CREATE SEQUENCE solar_inquiry_seq;
CREATE TABLE solar_inquiries (
	id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	number        integer NOT NULL UNIQUE DEFAULT nextval('solar_inquiry_seq'),
	customer_name text NOT NULL CHECK (length(btrim(customer_name)) BETWEEN 2 AND 120),
	phone         text NOT NULL CHECK (phone ~ '^07[0-9]{9}$'),
	area          text CHECK (area IS NULL OR length(area) <= 120),
	note          text CHECK (note IS NULL OR length(note) <= 1000),
	intake        jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(intake) = 'object'), -- ١.١ أسئلة المكالمة
	est_min_kw    numeric(8,2), -- ١.٢ التقدير وقت التسجيل
	est_max_kw    numeric(8,2),
	est_tiers     jsonb NOT NULL DEFAULT '[]',
	site_visit_at timestamptz, -- ١.٣ (أ) كشف موقعي
	answered_at   timestamptz, -- ١.٣ (ب) الموظف جاوبه
	created_by    uuid NOT NULL REFERENCES accounts(id),
	created_at    timestamptz NOT NULL DEFAULT now(),
	-- ٢ التقني
	tech_id       uuid REFERENCES accounts(id),
	tech_claimed_at timestamptz,
	tech_outcome  text CHECK (tech_outcome IN ('just_asking','wants_install','no_answer','not_interested')),
	tech_note     text CHECK (tech_note IS NULL OR length(tech_note) <= 1000),
	tech_at       timestamptz,
	quote_given   boolean,
	quote_amount  bigint CHECK (quote_amount IS NULL OR quote_amount BETWEEN 0 AND 999000000000),
	overdue_sent  boolean NOT NULL DEFAULT false,
	-- ٣ أبو الجودة
	verified_by   uuid REFERENCES accounts(id),
	verified_at   timestamptz,
	q_reached     boolean,
	q_tech_called text CHECK (q_tech_called IN ('yes','no','unsure')),
	q_intent      text CHECK (q_intent IN ('just_asking','wants_install','not_interested')),
	q_got_quote   text CHECK (q_got_quote IN ('yes','no','unsure')),
	q_quote_fair  text CHECK (q_quote_fair IN ('yes','no','unsure')),
	q_note        text CHECK (q_note IS NULL OR length(q_note) <= 1000),
	CHECK ((tech_outcome IS NULL) = (tech_at IS NULL)),
	CHECK ((verified_at IS NULL) = (q_reached IS NULL)),
	CHECK (NOT COALESCE(q_reached, false) OR (q_tech_called IS NOT NULL AND q_intent IS NOT NULL AND q_got_quote IS NOT NULL AND q_quote_fair IS NOT NULL))
);
CREATE INDEX solar_inquiries_open ON solar_inquiries (created_at) WHERE verified_at IS NULL;

CREATE FUNCTION solar_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'solar: ماكو حذف'; END IF;
	IF TG_TABLE_NAME = 'solar_inquiries' THEN
		IF OLD.verified_at IS NOT NULL THEN RAISE EXCEPTION 'solar: الاستفسار المسكّر ما يتغير'; END IF;
		IF (NEW.number, NEW.customer_name, NEW.phone, NEW.intake, NEW.est_min_kw, NEW.est_max_kw, NEW.created_by, NEW.created_at)
			IS DISTINCT FROM (OLD.number, OLD.customer_name, OLD.phone, OLD.intake, OLD.est_min_kw, OLD.est_max_kw, OLD.created_by, OLD.created_at) THEN
			RAISE EXCEPTION 'solar: تفاصيل الاستفسار ما تتعدل';
		END IF;
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER solar_settings_guard BEFORE DELETE ON solar_settings FOR EACH ROW EXECUTE FUNCTION solar_guard();
CREATE TRIGGER solar_inquiries_guard BEFORE UPDATE OR DELETE ON solar_inquiries FOR EACH ROW EXECUTE FUNCTION solar_guard();
`})
}
