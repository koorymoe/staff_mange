package quotations

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 30, App: "quotations", Name: "quotations", SQL: `
-- ═══ الإعدادات (من الصفحة): الصلاحية، حد الخصم، الضريبة، اسم الشركة الرسمي ═══
CREATE TABLE quotations_config (
	id                 boolean PRIMARY KEY DEFAULT true CHECK (id),
	validity_days      integer NOT NULL DEFAULT 15 CHECK (validity_days BETWEEN 1 AND 365),   -- ٣.٣
	discount_limit_pct numeric(5,2) NOT NULL DEFAULT 5 CHECK (discount_limit_pct BETWEEN 0 AND 100), -- ٢.٣
	tax_pct            numeric(5,2) NOT NULL DEFAULT 0 CHECK (tax_pct BETWEEN 0 AND 100),     -- ٢.٤
	company_name       text NOT NULL DEFAULT 'شركة الأماني' CHECK (length(btrim(company_name)) BETWEEN 2 AND 120), -- ٥.٢
	updated_by         uuid REFERENCES accounts(id),
	updated_at         timestamptz NOT NULL DEFAULT now()
);
INSERT INTO quotations_config DEFAULT VALUES;

-- ═══ ٥.١ قوالب الشروط ═══
CREATE TABLE quotation_terms (
	id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	name       text NOT NULL UNIQUE CHECK (length(btrim(name)) BETWEEN 2 AND 80),
	body       text NOT NULL CHECK (length(btrim(body)) BETWEEN 10 AND 10000),
	is_default boolean NOT NULL DEFAULT false,
	active     boolean NOT NULL DEFAULT true,
	reason     text,
	created_by uuid NOT NULL REFERENCES accounts(id),
	created_at timestamptz NOT NULL DEFAULT now(),
	updated_at timestamptz NOT NULL DEFAULT now(),
	CHECK (active OR length(btrim(reason)) >= 3),
	CHECK (active OR NOT is_default)
);
CREATE UNIQUE INDEX quotation_terms_one_default ON quotation_terms (is_default) WHERE is_default;

-- ═══ ٣.٦ الرقم: QT-سنة بغداد-تسلسل، عدّاد لكل سنة بقفل الصف (ما يتصادم وما يوقف بعد 9999) ═══
CREATE TABLE quotation_counters (year integer PRIMARY KEY, last integer NOT NULL);

CREATE TABLE quotations (
	id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code           text NOT NULL UNIQUE CHECK (code ~ '^QT-[0-9]{4}-[0-9]{4,}$'),
	customer_id    uuid NOT NULL REFERENCES customers(id),  -- ٤.١
	owner_id       uuid NOT NULL REFERENCES accounts(id),   -- ١.٢ اللي سواه
	status         text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','pending','issued','accepted','rejected','expired','withdrawn')),
	current_version integer NOT NULL DEFAULT 1 CHECK (current_version >= 1),
	booking_id     uuid UNIQUE REFERENCES bookings(id),     -- ٤.٢
	reason         text,
	decided_by     uuid REFERENCES accounts(id),
	decided_at     timestamptz,
	created_at     timestamptz NOT NULL DEFAULT now(),
	updated_at     timestamptz NOT NULL DEFAULT now(),
	CHECK ((status IN ('rejected','withdrawn')) = (reason IS NOT NULL AND length(btrim(reason)) >= 3)),
	CHECK (booking_id IS NULL OR status = 'accepted')
);
CREATE INDEX quotations_owner ON quotations (owner_id, created_at DESC);
CREATE INDEX quotations_customer ON quotations (customer_id);

-- ٣.١ الأسهم بالقاعدة
CREATE FUNCTION quotation_step_ok(a text, b text) RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
	SELECT (a, b) IN (
		('draft','pending'), ('draft','issued'), ('draft','withdrawn'),
		('pending','draft'), ('pending','issued'),
		('issued','accepted'), ('issued','rejected'), ('issued','expired'), ('issued','withdrawn'), ('issued','draft'),
		('expired','draft')
	)
$$;

-- ═══ ٣.٢ النسخ: المسودة تتعدل، والمُصدَرة لقطة ما تتعدل ═══
CREATE TABLE quotation_versions (
	id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	quotation_id   uuid NOT NULL REFERENCES quotations(id),
	number         integer NOT NULL CHECK (number >= 1),
	state          text NOT NULL DEFAULT 'draft' CHECK (state IN ('draft','pending','issued')),
	discount_kind  text CHECK (discount_kind IN ('pct','amount')),
	discount_value numeric(14,2) NOT NULL DEFAULT 0 CHECK (discount_value >= 0),
	subtotal       bigint NOT NULL DEFAULT 0 CHECK (subtotal >= 0),
	discount       bigint NOT NULL DEFAULT 0 CHECK (discount >= 0),
	tax_pct        numeric(5,2) NOT NULL DEFAULT 0,
	tax            bigint NOT NULL DEFAULT 0 CHECK (tax >= 0),
	total          bigint NOT NULL DEFAULT 0 CHECK (total >= 0),
	terms          text CHECK (terms IS NULL OR length(terms) <= 10000),
	notes          text CHECK (notes IS NULL OR length(notes) <= 2000),
	priced_on      date,           -- يوم أسعار الخدمات (يوم الإصدار)
	valid_until    date,           -- ٣.٣
	workflow_id    uuid REFERENCES workflow_requests(id),
	issued_at      timestamptz,
	issued_by      uuid REFERENCES accounts(id),
	created_by     uuid NOT NULL REFERENCES accounts(id),
	created_at     timestamptz NOT NULL DEFAULT now(),
	UNIQUE (quotation_id, number),
	CHECK (discount <= subtotal),
	CHECK ((state = 'issued') = (issued_at IS NOT NULL AND valid_until IS NOT NULL AND priced_on IS NOT NULL))
);
CREATE UNIQUE INDEX quotation_one_open_version ON quotation_versions (quotation_id) WHERE state <> 'issued';

CREATE TABLE quotation_lines (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	version_id  uuid NOT NULL REFERENCES quotation_versions(id),
	sort        integer NOT NULL,
	kind        text NOT NULL CHECK (kind IN ('service','product','manual')), -- ٢.١–٢.٢
	service_id  uuid REFERENCES services(id),
	item_code   text,
	price_id    uuid REFERENCES service_prices(id),
	description text NOT NULL CHECK (length(btrim(description)) BETWEEN 1 AND 300),
	unit_label  text CHECK (unit_label IS NULL OR length(unit_label) <= 30),
	qty         numeric(12,2) NOT NULL CHECK (qty > 0),
	unit_price  bigint NOT NULL CHECK (unit_price >= 0),
	total       bigint NOT NULL CHECK (total >= 0),
	CHECK ((kind = 'service') = (service_id IS NOT NULL AND item_code IS NOT NULL AND price_id IS NOT NULL))
);
CREATE INDEX quotation_lines_version ON quotation_lines (version_id, sort);

CREATE TABLE quotation_events (
	id           bigserial PRIMARY KEY,
	quotation_id uuid NOT NULL REFERENCES quotations(id),
	kind         text NOT NULL,
	from_status  text,
	to_status    text,
	version      integer,
	reason       text,
	by_id        uuid REFERENCES accounts(id),
	at           timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX quotation_events_q ON quotation_events (quotation_id, id);

CREATE FUNCTION quotations_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE st text;
BEGIN
	IF TG_TABLE_NAME = 'quotations' THEN
		IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'quotations: ماكو حذف — اسحبه بسبب'; END IF;
		IF TG_OP = 'INSERT' THEN
			IF NEW.status <> 'draft' THEN RAISE EXCEPTION 'quotations: العرض يبدي مسودة'; END IF;
			RETURN NEW;
		END IF;
		IF (NEW.code, NEW.customer_id, NEW.owner_id, NEW.created_at) IS DISTINCT FROM (OLD.code, OLD.customer_id, OLD.owner_id, OLD.created_at) THEN
			RAISE EXCEPTION 'quotations: الرقم والزبون والمنشئ ما يتغيرون';
		END IF;
		IF NEW.status <> OLD.status AND NOT quotation_step_ok(OLD.status, NEW.status) THEN
			RAISE EXCEPTION 'quotations: ما يصير من % لـ%', OLD.status, NEW.status;
		END IF;
		IF OLD.status IN ('accepted','rejected','withdrawn') AND NEW.booking_id IS NOT DISTINCT FROM OLD.booking_id THEN
			RAISE EXCEPTION 'quotations: العرض انحسم';
		END IF;
		IF NEW.booking_id IS DISTINCT FROM OLD.booking_id AND OLD.booking_id IS NOT NULL THEN
			RAISE EXCEPTION 'quotations: الحجز المربوط ما يتغير';
		END IF;
	ELSIF TG_TABLE_NAME = 'quotation_versions' THEN
		IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'quotations: ماكو حذف للنسخ'; END IF;
		IF OLD.state = 'issued' THEN RAISE EXCEPTION 'quotations: النسخة المُصدَرة لقطة — ما تتعدل'; END IF;
		IF (NEW.quotation_id, NEW.number, NEW.created_by, NEW.created_at) IS DISTINCT FROM (OLD.quotation_id, OLD.number, OLD.created_by, OLD.created_at) THEN
			RAISE EXCEPTION 'quotations: هوية النسخة ما تتغير';
		END IF;
	ELSIF TG_TABLE_NAME = 'quotation_lines' THEN
		SELECT state INTO st FROM quotation_versions WHERE id = COALESCE(NEW.version_id, OLD.version_id);
		IF st <> 'draft' THEN RAISE EXCEPTION 'quotations: بنود النسخة المُصدَرة أو بانتظار الموافقة ما تتغير'; END IF;
		IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
	ELSIF TG_TABLE_NAME = 'quotation_events' THEN
		RAISE EXCEPTION 'quotations: السجل ما يتعدل';
	ELSIF TG_TABLE_NAME = 'quotation_terms' THEN
		IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'quotations: ماكو حذف للقالب — أوقفه بسبب'; END IF;
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER quotations_guard BEFORE INSERT OR UPDATE OR DELETE ON quotations FOR EACH ROW EXECUTE FUNCTION quotations_guard();
CREATE TRIGGER quotation_versions_guard BEFORE UPDATE OR DELETE ON quotation_versions FOR EACH ROW EXECUTE FUNCTION quotations_guard();
CREATE TRIGGER quotation_lines_guard BEFORE INSERT OR UPDATE OR DELETE ON quotation_lines FOR EACH ROW EXECUTE FUNCTION quotations_guard();
CREATE TRIGGER quotation_events_guard BEFORE UPDATE OR DELETE ON quotation_events FOR EACH ROW EXECUTE FUNCTION quotations_guard();
CREATE TRIGGER quotation_terms_guard BEFORE DELETE ON quotation_terms FOR EACH ROW EXECUTE FUNCTION quotations_guard();
`})
}
