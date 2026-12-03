package bookings

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 25, App: "bookings", Name: "field_done_paperwork", SQL: `
-- ═══ ٦.٢ مسار «مكرر» المرسوم: رئيس مراقبة الوحدات (برمز الوحدة الثابت، فيعبر نسخ الهيكل). الأدمن يگدر يرسم غيره ═══
INSERT INTO workflow_definitions (flow, code, version, name_ar, steps, status, published_at)
VALUES ('bookings.duplicate', 'default', 1, '«مكرر» — رئيس مراقبة الوحدات',
	'[{"name": "موافقة مراقبة الوحدات", "seat": "unit", "unit": "admin_monitoring"}]', 'active', now());

-- ═══ موقع الزبون (للبعد بالمراحل)، الجولة (تزيد بإعادة الفتح)، الإنجاز والورق ═══
ALTER TABLE bookings
	ADD COLUMN lat        double precision CHECK (lat BETWEEN -90 AND 90),
	ADD COLUMN lng        double precision CHECK (lng BETWEEN -180 AND 180),
	ADD COLUMN round      integer NOT NULL DEFAULT 1 CHECK (round >= 1),
	ADD COLUMN done_at    timestamptz,
	ADD COLUMN invoice_no text CHECK (invoice_no IS NULL OR length(btrim(invoice_no)) BETWEEN 1 AND 60),
	ADD COLUMN closed_by  uuid REFERENCES accounts(id),
	ADD CONSTRAINT bookings_latlng CHECK ((lat IS NULL) = (lng IS NULL)),
	ADD CONSTRAINT bookings_done_at CHECK (status NOT IN ('done','closed') OR done_at IS NOT NULL),
	-- ٥.٢ المسكّر = الورق كامل برقم الفاتورة
	ADD CONSTRAINT bookings_closed_invoice CHECK ((status = 'closed') = (invoice_no IS NOT NULL AND closed_by IS NOT NULL));

-- ═══ ٤ مراحل الميدان — ضغطة الليدر تنسجل للفريق كله، بوقتها الحقيقي ═══
CREATE TABLE booking_stages (
	id          bigserial PRIMARY KEY,
	booking_id  uuid NOT NULL REFERENCES bookings(id),
	round       integer NOT NULL,
	stage       text NOT NULL CHECK (stage IN ('received','materials','departed','arrived','started','finished')),
	at          timestamptz NOT NULL,                  -- ٤.٢ وقت الضغط بالجهاز (بلا نت يرتفع بعدين)
	received_at timestamptz NOT NULL DEFAULT now(),    -- وقت وصوله للسيرفر
	lat         double precision CHECK (lat BETWEEN -90 AND 90),
	lng         double precision CHECK (lng BETWEEN -180 AND 180),
	accuracy_m  integer CHECK (accuracy_m >= 0),
	distance_m  integer CHECK (distance_m >= 0),       -- البعد عن موقع الزبون (إذا الاثنين موجودين)
	origin      text CHECK (origin IN ('company','previous','outside')), -- ٤.١ الانطلاق يتصنّف
	crew        uuid[] NOT NULL,                        -- الفريق وقت الضغطة
	by_id       uuid NOT NULL REFERENCES accounts(id),
	UNIQUE (booking_id, round, stage),
	CHECK ((stage = 'departed') = (origin IS NOT NULL)),
	CHECK ((lat IS NULL) = (lng IS NULL)),
	CHECK (at <= received_at + interval '5 minutes')
);

-- ═══ ٥.١ تقرير العمل (الأخير بالجولة هو المعتمد) وصور «بعد الشغل» ═══
CREATE TABLE booking_reports (
	id            bigserial PRIMARY KEY,
	booking_id    uuid NOT NULL REFERENCES bookings(id),
	round         integer NOT NULL,
	outcome       text NOT NULL CHECK (outcome IN ('complete','stopped')),
	stop_reason   text,
	problems      text CHECK (problems IS NULL OR length(problems) <= 2000),
	extra_requests text CHECK (extra_requests IS NULL OR length(extra_requests) <= 2000),
	site_cleaned  boolean NOT NULL,
	customer_informed boolean NOT NULL,
	by_id         uuid NOT NULL REFERENCES accounts(id),
	at            timestamptz NOT NULL DEFAULT now(),
	CHECK ((outcome = 'stopped') = (stop_reason IS NOT NULL AND length(btrim(stop_reason)) >= 3))
);
CREATE INDEX booking_reports_booking ON booking_reports (booking_id, round, id DESC);

CREATE TABLE booking_photos (
	id          bigserial PRIMARY KEY,
	booking_id  uuid NOT NULL REFERENCES bookings(id),
	round       integer NOT NULL,
	file_id     uuid NOT NULL UNIQUE REFERENCES files(id),
	taken_at    timestamptz NOT NULL,
	by_id       uuid NOT NULL REFERENCES accounts(id),
	at          timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX booking_photos_booking ON booking_photos (booking_id, round);

CREATE TRIGGER booking_stages_guard BEFORE UPDATE OR DELETE ON booking_stages FOR EACH ROW EXECUTE FUNCTION bookings_append_only();
CREATE TRIGGER booking_reports_guard BEFORE UPDATE OR DELETE ON booking_reports FOR EACH ROW EXECUTE FUNCTION bookings_append_only();
CREATE TRIGGER booking_photos_guard BEFORE UPDATE OR DELETE ON booking_photos FOR EACH ROW EXECUTE FUNCTION bookings_append_only();

CREATE OR REPLACE FUNCTION bookings_append_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'bookings: ماكو حذف من %', TG_TABLE_NAME; END IF;
	IF TG_TABLE_NAME IN ('booking_events','booking_stages','booking_reports','booking_photos') THEN
		RAISE EXCEPTION 'bookings: % ما يتعدل', TG_TABLE_NAME;
	ELSIF TG_TABLE_NAME = 'booking_lines' THEN
		IF OLD.removed_at IS NOT NULL OR to_jsonb(NEW) - '{removed_at,removed_by,remove_reason}'::text[] IS DISTINCT FROM to_jsonb(OLD) - '{removed_at,removed_by,remove_reason}'::text[] THEN
			RAISE EXCEPTION 'bookings: البند ما يتعدل — شيله بسبب وضيف غيره';
		END IF;
	ELSIF TG_TABLE_NAME = 'booking_crew' THEN
		IF OLD.removed_at IS NOT NULL OR to_jsonb(NEW) - '{removed_at,removed_by,remove_reason}'::text[] IS DISTINCT FROM to_jsonb(OLD) - '{removed_at,removed_by,remove_reason}'::text[] THEN
			RAISE EXCEPTION 'bookings: خانة الكادر ما تتعدل — شيلها بسبب';
		END IF;
	ELSIF OLD.status <> 'pending' OR to_jsonb(NEW) - '{status,decided_at,workflow_id}'::text[] IS DISTINCT FROM to_jsonb(OLD) - '{status,decided_at,workflow_id}'::text[] THEN
		RAISE EXCEPTION 'bookings: الطلب ما يتعدل';
	END IF;
	RETURN NEW;
END $$;

-- ═══ الأسهم وشروطها بالقاعدة (١.٢ + ٤.٤ + ٥) ═══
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
	ELSIF OLD.status IN ('cancelled','closed') AND (NEW.appointment, NEW.shift, NEW.holder, NEW.invoice_no) IS DISTINCT FROM (OLD.appointment, OLD.shift, OLD.holder, OLD.invoice_no) THEN
		RAISE EXCEPTION 'bookings: الحجز الملغي/المسكّر ما يتغير';
	END IF;
	RETURN NEW;
END $$;
`})
}
