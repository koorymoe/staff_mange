package bookings

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 24, App: "bookings", Name: "bookings_core", SQL: `
CREATE SEQUENCE booking_code_seq;

-- ═══ الحجز (قواعد الحجوزات ١–٣) — حالة وحدة دائماً ═══
CREATE TABLE bookings (
	id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code             text NOT NULL UNIQUE DEFAULT ('BK-' || lpad(nextval('booking_code_seq')::text, 6, '0')), -- ٢.٢
	customer_id      uuid NOT NULL REFERENCES customers(id),
	kind_id          uuid NOT NULL REFERENCES settings_items(id), -- نوع الحجز (قائمة booking_kinds)
	urgent           boolean NOT NULL DEFAULT false,
	source           text NOT NULL DEFAULT 'staff' CHECK (source IN ('staff','partner','customer_app','agent','call')), -- ٢.٥
	source_ref       text CHECK (source_ref IS NULL OR length(source_ref) <= 120),
	governorate_code text REFERENCES geo_divisions(code),
	district_code    text REFERENCES geo_divisions(code),
	subdistrict_code text REFERENCES geo_divisions(code),
	locality_id      uuid REFERENCES geo_localities(id),
	address_text     text CHECK (address_text IS NULL OR length(address_text) <= 300),
	notes            text CHECK (notes IS NULL OR length(notes) <= 2000),
	device_count     integer CHECK (device_count IS NULL OR device_count BETWEEN 1 AND 1000), -- ٢.١ (خدمات «تفاصيل أجهزة»)
	vehicle_type     text CHECK (vehicle_type IS NULL OR length(btrim(vehicle_type)) BETWEEN 2 AND 60),
	-- ١.١ الحالة
	status           text NOT NULL DEFAULT 'new' CHECK (status IN ('new','waiting','confirmed','in_progress','done','closed','cancelled')),
	holder           text NOT NULL DEFAULT 'bookings' CHECK (holder IN ('bookings','technicians','projects')), -- ١.٥
	appointment      date,
	shift            text CHECK (shift IN ('morning','evening')),
	waiting_since    timestamptz,
	cancel_reason    text,
	duplicate_of     uuid REFERENCES bookings(id), -- ٦.٢
	return_of        uuid REFERENCES bookings(id), -- ٢.٨ رجعة مؤكدة
	return_decided   boolean NOT NULL DEFAULT false,
	total            bigint NOT NULL DEFAULT 0 CHECK (total >= 0),
	created_by       uuid REFERENCES accounts(id), -- فاضي = الشريك
	created_at       timestamptz NOT NULL DEFAULT now(),
	updated_at       timestamptz NOT NULL DEFAULT now(),
	CHECK ((appointment IS NULL) = (shift IS NULL)),
	-- ٣.١ المثبّت وما بعده إله موعد ووردية
	CHECK (status IN ('new','waiting','cancelled') OR appointment IS NOT NULL),
	CHECK ((status = 'waiting') = (waiting_since IS NOT NULL)),
	CHECK ((status = 'cancelled') = (cancel_reason IS NOT NULL AND length(btrim(cancel_reason)) >= 3)),
	CHECK (duplicate_of IS NULL OR (duplicate_of <> id AND status = 'cancelled')),
	CHECK (return_of IS NULL OR return_of <> id),
	CHECK ((device_count IS NULL) = (vehicle_type IS NULL))
);
CREATE INDEX bookings_customer ON bookings (customer_id, created_at DESC);
CREATE INDEX bookings_status ON bookings (status, appointment);

-- ١.٢ الأسهم المسموحة — بالقاعدة، فلا كود ولا يد تقفز محطة
CREATE FUNCTION booking_step_ok(a text, b text) RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
	SELECT (a, b) IN (
		('new','confirmed'), ('new','waiting'), ('new','cancelled'),
		('waiting','new'), ('waiting','confirmed'), ('waiting','cancelled'),
		('confirmed','in_progress'), ('confirmed','waiting'), ('confirmed','cancelled'),
		('in_progress','done'), ('done','closed'),
		('done','in_progress'), ('closed','in_progress') -- ٥.٤ إعادة فتح (التدقيق، بسبب)
	)
$$;

CREATE FUNCTION bookings_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'bookings: ماكو حذف — الغيه بسبب'; END IF;
	IF NOT geo_address_ok(NEW.governorate_code, NEW.district_code, NEW.subdistrict_code) THEN
		RAISE EXCEPTION 'bookings: تسلسل العنوان غلط';
	END IF;
	IF TG_OP = 'INSERT' THEN
		IF NEW.status <> 'new' THEN RAISE EXCEPTION 'bookings: الحجز يبدي «جديد»'; END IF;
		RETURN NEW;
	END IF;
	IF (NEW.code, NEW.customer_id, NEW.source, NEW.created_by, NEW.created_at) IS DISTINCT FROM (OLD.code, OLD.customer_id, OLD.source, OLD.created_by, OLD.created_at) THEN
		RAISE EXCEPTION 'bookings: الكود والزبون والمصدر ما يتغيرون';
	END IF;
	IF NEW.status <> OLD.status THEN
		IF NOT booking_step_ok(OLD.status, NEW.status) THEN
			RAISE EXCEPTION 'bookings: ما يصير من % لـ%', OLD.status, NEW.status;
		END IF;
		-- ٣.١ التثبيت بليدر
		IF NEW.status = 'confirmed' AND NOT EXISTS (SELECT 1 FROM booking_crew WHERE booking_id = NEW.id AND role = 'leader' AND removed_at IS NULL) THEN
			RAISE EXCEPTION 'bookings: التثبيت يحتاج ليدر';
		END IF;
	ELSIF OLD.status IN ('cancelled','closed') AND (NEW.appointment, NEW.shift, NEW.holder) IS DISTINCT FROM (OLD.appointment, OLD.shift, OLD.holder) THEN
		RAISE EXCEPTION 'bookings: الحجز الملغي/المسكّر ما يتغير';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER bookings_guard BEFORE INSERT OR UPDATE OR DELETE ON bookings FOR EACH ROW EXECUTE FUNCTION bookings_guard();

-- ═══ البنود بأسعارها المثبّتة (٢.٣) — ما تنحذف ولا تتعدل، البند الغلط ينشال بسبب ═══
CREATE TABLE booking_lines (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	booking_id  uuid NOT NULL REFERENCES bookings(id),
	service_id  uuid NOT NULL REFERENCES services(id),
	item_code   text NOT NULL,
	item_name   text NOT NULL,
	qty         numeric(12,2) NOT NULL CHECK (qty > 0),
	price_id    uuid NOT NULL REFERENCES service_prices(id), -- السعر اللي كان ساري يوم الإضافة
	total       bigint NOT NULL CHECK (total >= 0),
	added_by    uuid REFERENCES accounts(id),
	added_at    timestamptz NOT NULL DEFAULT now(),
	removed_at  timestamptz,
	removed_by  uuid REFERENCES accounts(id),
	remove_reason text,
	CHECK ((removed_at IS NULL) = (remove_reason IS NULL))
);
CREATE INDEX booking_lines_booking ON booking_lines (booking_id);

-- ═══ الكادر (٣) ═══
CREATE TABLE booking_crew (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	booking_id  uuid NOT NULL REFERENCES bookings(id),
	account_id  uuid NOT NULL REFERENCES accounts(id),
	role        text NOT NULL CHECK (role IN ('leader','helper')),
	assigned_by uuid NOT NULL REFERENCES accounts(id),
	assigned_at timestamptz NOT NULL DEFAULT now(),
	removed_at  timestamptz,
	removed_by  uuid REFERENCES accounts(id),
	remove_reason text,
	CHECK ((removed_at IS NULL) = (remove_reason IS NULL))
);
-- ٣.٢ نفس الشخص ما ياخذ خانتين، والليدر واحد
CREATE UNIQUE INDEX booking_crew_once ON booking_crew (booking_id, account_id) WHERE removed_at IS NULL;
CREATE UNIQUE INDEX booking_crew_one_leader ON booking_crew (booking_id) WHERE removed_at IS NULL AND role = 'leader';
CREATE INDEX booking_crew_account ON booking_crew (account_id) WHERE removed_at IS NULL;

-- ═══ قصة الحجز (١.٣) — تنضاف بس ═══
CREATE TABLE booking_events (
	id          bigserial PRIMARY KEY,
	booking_id  uuid NOT NULL REFERENCES bookings(id),
	kind        text NOT NULL CHECK (kind ~ '^[a-z_]{2,30}$'),
	from_status text,
	to_status   text,
	data        jsonb NOT NULL DEFAULT '{}',
	reason      text,
	by_id       uuid REFERENCES accounts(id),
	at          timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX booking_events_booking ON booking_events (booking_id, id);

-- ═══ التأجيل الطويل (٣.٥) والمكرر (٦.٢): بمحرك الموافقات ═══
CREATE TABLE booking_requests (
	id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	booking_id   uuid NOT NULL REFERENCES bookings(id),
	kind         text NOT NULL CHECK (kind IN ('postpone','duplicate')),
	to_date      date,
	to_shift     text CHECK (to_shift IN ('morning','evening')),
	original_id  uuid REFERENCES bookings(id),
	reason       text NOT NULL CHECK (length(btrim(reason)) BETWEEN 3 AND 500),
	status       text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected','withdrawn')),
	workflow_id  uuid REFERENCES workflow_requests(id),
	requested_by uuid NOT NULL REFERENCES accounts(id),
	created_at   timestamptz NOT NULL DEFAULT now(),
	decided_at   timestamptz,
	CHECK ((kind = 'postpone') = (to_date IS NOT NULL AND to_shift IS NOT NULL)),
	CHECK ((kind = 'duplicate') = (original_id IS NOT NULL)),
	CHECK ((status = 'pending') = (decided_at IS NULL))
);
CREATE UNIQUE INDEX booking_request_one_open ON booking_requests (booking_id) WHERE status = 'pending';

CREATE FUNCTION bookings_append_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'bookings: ماكو حذف من %', TG_TABLE_NAME; END IF;
	IF TG_TABLE_NAME = 'booking_events' THEN
		RAISE EXCEPTION 'bookings: قصة الحجز ما تتعدل';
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
CREATE TRIGGER booking_events_guard BEFORE UPDATE OR DELETE ON booking_events FOR EACH ROW EXECUTE FUNCTION bookings_append_only();
CREATE TRIGGER booking_lines_guard BEFORE UPDATE OR DELETE ON booking_lines FOR EACH ROW EXECUTE FUNCTION bookings_append_only();
CREATE TRIGGER booking_crew_guard BEFORE UPDATE OR DELETE ON booking_crew FOR EACH ROW EXECUTE FUNCTION bookings_append_only();
CREATE TRIGGER booking_requests_guard BEFORE UPDATE OR DELETE ON booking_requests FOR EACH ROW EXECUTE FUNCTION bookings_append_only();
`})
}
