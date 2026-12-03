package bookings

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 26, App: "bookings", Name: "followup_technicians_partner", SQL: `
-- ═══ ٧.٣ الترحيل للتقنيين: انحلّت بالتلفون (تتسكّر) أو يطلب طاقم (وبعدها ما يسكّره) ═══
ALTER TABLE bookings
	ADD COLUMN crew_requested boolean NOT NULL DEFAULT false,
	ADD COLUMN resolution     text CHECK (resolution IN ('phone')),
	DROP CONSTRAINT bookings_closed_invoice,
	-- ٥.٢ المسكّر = الورق كامل برقم الفاتورة، أو انحلّت بالتلفون (٧.٣) — وبيد شخص معروف
	ADD CONSTRAINT bookings_closed_how CHECK ((status = 'closed') = (invoice_no IS NOT NULL OR resolution IS NOT NULL)),
	ADD CONSTRAINT bookings_closed_by CHECK (status <> 'closed' OR closed_by IS NOT NULL);
-- المنحلّ بالتلفون مسكّر بلا موعد: «المثبّت وما بعده إله موعد» يستثنيه
DO $do$ DECLARE c text; BEGIN
	SELECT conname INTO STRICT c FROM pg_constraint WHERE conrelid = 'bookings'::regclass AND contype = 'c'
		AND pg_get_constraintdef(oid) LIKE '%cancelled%appointment IS NOT NULL%';
	EXECUTE 'ALTER TABLE bookings DROP CONSTRAINT ' || quote_ident(c);
END $do$;
ALTER TABLE bookings ADD CONSTRAINT bookings_appointment_needed CHECK (status IN ('new','waiting','cancelled') OR appointment IS NOT NULL OR resolution IS NOT NULL);

-- ═══ إعدادات الحجوزات: موقع الشركة («رتّب مسار اليوم» ٧.٥) ═══
CREATE TABLE bookings_config (
	id          boolean PRIMARY KEY DEFAULT true CHECK (id),
	company_lat double precision CHECK (company_lat BETWEEN 29 AND 38),
	company_lng double precision CHECK (company_lng BETWEEN 38 AND 49),
	updated_by  uuid REFERENCES accounts(id),
	updated_at  timestamptz NOT NULL DEFAULT now(),
	CHECK ((company_lat IS NULL) = (company_lng IS NULL))
);
INSERT INTO bookings_config DEFAULT VALUES;

-- ═══ ٢.٦ البروشور: مفاتيح الشركاء (البصمة بس تنخزن) وطلباتهم ═══
CREATE TABLE partner_keys (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	name        text NOT NULL UNIQUE CHECK (length(btrim(name)) BETWEEN 2 AND 80),
	key_hash    text NOT NULL UNIQUE CHECK (key_hash ~ '^[0-9a-f]{64}$'),
	key_hint    text NOT NULL, -- آخر 4 حروف للتعرّف
	active      boolean NOT NULL DEFAULT true,
	reason      text,
	created_by  uuid NOT NULL REFERENCES accounts(id),
	created_at  timestamptz NOT NULL DEFAULT now(),
	CHECK (active OR length(btrim(reason)) >= 3)
);

CREATE SEQUENCE booking_lead_seq;
CREATE TABLE booking_leads (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code        text NOT NULL UNIQUE DEFAULT ('BR-' || lpad(nextval('booking_lead_seq')::text, 6, '0')),
	partner_id  uuid NOT NULL REFERENCES partner_keys(id),
	name        text NOT NULL CHECK (length(btrim(name)) BETWEEN 2 AND 80),
	phone       text NOT NULL CHECK (phone ~ '^07[0-9]{9}$'),
	services    uuid[] NOT NULL CHECK (cardinality(services) BETWEEN 1 AND 5),
	governorate_code text NOT NULL REFERENCES geo_divisions(code),
	address_text text NOT NULL CHECK (length(btrim(address_text)) BETWEEN 2 AND 300),
	notes       text CHECK (notes IS NULL OR length(notes) <= 1000),
	ip          text,
	status      text NOT NULL DEFAULT 'open' CHECK (status IN ('open','converted','dismissed')),
	booking_id  uuid UNIQUE REFERENCES bookings(id),
	reason      text,
	decided_by  uuid REFERENCES accounts(id),
	decided_at  timestamptz,
	created_at  timestamptz NOT NULL DEFAULT now(),
	CHECK ((status = 'converted') = (booking_id IS NOT NULL)),
	CHECK ((status = 'dismissed') = (reason IS NOT NULL AND length(btrim(reason)) >= 3)),
	CHECK ((status = 'open') = (decided_at IS NULL))
);
CREATE INDEX booking_leads_phone ON booking_leads (phone, created_at DESC);

CREATE FUNCTION booking_leads_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'bookings: ماكو حذف لطلب البروشور — ارفضه بسبب'; END IF;
	IF OLD.status <> 'open' OR to_jsonb(NEW) - '{status,booking_id,reason,decided_by,decided_at}'::text[] IS DISTINCT FROM to_jsonb(OLD) - '{status,booking_id,reason,decided_by,decided_at}'::text[] THEN
		RAISE EXCEPTION 'bookings: طلب البروشور ما يتعدل';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER booking_leads_guard BEFORE UPDATE OR DELETE ON booking_leads FOR EACH ROW EXECUTE FUNCTION booking_leads_guard();

CREATE OR REPLACE FUNCTION bookings_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'bookings: ماكو حذف — الغيه بسبب'; END IF;
	IF NOT geo_address_ok(NEW.governorate_code, NEW.district_code, NEW.subdistrict_code) THEN
		RAISE EXCEPTION 'bookings: تسلسل العنوان غلط';
	END IF;
	IF TG_OP = 'INSERT' THEN
		IF NEW.status <> 'new' OR NEW.round <> 1 THEN RAISE EXCEPTION 'bookings: الحجز يبدي «جديد»'; END IF;
		RETURN NEW;
	END IF;
	IF (NEW.code, NEW.customer_id, NEW.source, NEW.created_by, NEW.created_at) IS DISTINCT FROM (OLD.code, OLD.customer_id, OLD.source, OLD.created_by, OLD.created_at) THEN
		RAISE EXCEPTION 'bookings: الكود والزبون والمصدر ما يتغيرون';
	END IF;
	IF NEW.round <> OLD.round AND NOT (NEW.round = OLD.round + 1 AND OLD.status IN ('done','closed') AND NEW.status = 'in_progress') THEN
		RAISE EXCEPTION 'bookings: الجولة تزيد بإعادة الفتح بس';
	END IF;
	IF NEW.status <> OLD.status THEN
		-- ٧.٣ التقني يسكّره «انحلّت بالتلفون» (المرحّل له بس، وما انطلب له طاقم)
		IF NEW.status = 'closed' AND OLD.status IN ('new','waiting','confirmed') THEN
			IF NEW.resolution IS DISTINCT FROM 'phone' OR OLD.holder <> 'technicians' OR OLD.crew_requested THEN
				RAISE EXCEPTION 'bookings: «انحلّت بالتلفون» للمرحّل للتقنيين وبلا طلب طاقم بس';
			END IF;
			RETURN NEW;
		END IF;
		IF NOT booking_step_ok(OLD.status, NEW.status) THEN
			RAISE EXCEPTION 'bookings: ما يصير من % لـ%', OLD.status, NEW.status;
		END IF;
		-- ٣.١ التثبيت بليدر
		IF NEW.status = 'confirmed' AND NOT EXISTS (SELECT 1 FROM booking_crew WHERE booking_id = NEW.id AND role = 'leader' AND removed_at IS NULL) THEN
			RAISE EXCEPTION 'bookings: التثبيت يحتاج ليدر';
		END IF;
		-- ٤.٤ «بالشغل» بضغطة «بدء»، وإعادة الفتح (٥.٤) بجولة جديدة
		IF NEW.status = 'in_progress' AND OLD.status = 'confirmed'
		   AND NOT EXISTS (SELECT 1 FROM booking_stages WHERE booking_id = NEW.id AND round = NEW.round AND stage = 'started') THEN
			RAISE EXCEPTION 'bookings: «بالشغل» يبدي بضغطة «بدء»';
		END IF;
		IF NEW.status = 'in_progress' AND OLD.status IN ('done','closed') AND NEW.round <> OLD.round + 1 THEN
			RAISE EXCEPTION 'bookings: إعادة الفتح بجولة جديدة';
		END IF;
		-- ٥.١ «منجز» بالتقرير وضغطة «إنجاز» بنفس الجولة
		IF NEW.status = 'done' AND (
			NOT EXISTS (SELECT 1 FROM booking_reports WHERE booking_id = NEW.id AND round = NEW.round) OR
			NOT EXISTS (SELECT 1 FROM booking_stages WHERE booking_id = NEW.id AND round = NEW.round AND stage = 'finished')) THEN
			RAISE EXCEPTION 'bookings: «منجز» يحتاج تقرير العمل وضغطة «إنجاز»';
		END IF;
	ELSIF OLD.status IN ('cancelled','closed') AND (NEW.appointment, NEW.shift, NEW.holder, NEW.invoice_no, NEW.resolution, NEW.crew_requested) IS DISTINCT FROM (OLD.appointment, OLD.shift, OLD.holder, OLD.invoice_no, OLD.resolution, OLD.crew_requested) THEN
		RAISE EXCEPTION 'bookings: الحجز الملغي/المسكّر ما يتغير';
	END IF;
	RETURN NEW;
END $$;
`})
}
