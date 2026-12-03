package purchasing

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 34, App: "purchasing", Name: "purchasing", SQL: `
-- ═══ الإعدادات (من الصفحة): الحدّين ونسب الرقابة ═══
CREATE TABLE purchasing_config (
	id                 integer PRIMARY KEY DEFAULT 1 CHECK (id = 1),
	two_quote_limit    bigint NOT NULL DEFAULT 500000 CHECK (two_quote_limit >= 0),   -- ٣.٢ / ٣.١٠
	approve_limit      bigint NOT NULL DEFAULT 2000000 CHECK (approve_limit >= 0),    -- ٣.٢ / ٣.٨ فوگه يرفع
	pct_over_standard  integer NOT NULL DEFAULT 10 CHECK (pct_over_standard BETWEEN 1 AND 100), -- ٣.١٥
	pct_supplier_raise integer NOT NULL DEFAULT 15 CHECK (pct_supplier_raise BETWEEN 1 AND 100),
	pct_bias           integer NOT NULL DEFAULT 70 CHECK (pct_bias BETWEEN 1 AND 100),
	updated_by         uuid REFERENCES accounts(id),
	updated_at         timestamptz NOT NULL DEFAULT now()
);
INSERT INTO purchasing_config (id) VALUES (1);

-- ═══ ٣.٣ / ٣.١٢ / ٣.١٣ الموردين: نوعين، والجديد معلّق لحد الموافقة، ماكو حذف ═══
CREATE TABLE suppliers (
	id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	kind       text NOT NULL CHECK (kind IN ('company','technician')),
	name_ar    text NOT NULL CHECK (length(btrim(name_ar)) BETWEEN 2 AND 120),
	phone      text CHECK (phone IS NULL OR phone ~ '^[0-9+ ]{6,20}$'),
	contact    text CHECK (contact IS NULL OR length(contact) <= 120),
	address    text CHECK (address IS NULL OR length(address) <= 300),
	notes      text CHECK (notes IS NULL OR length(notes) <= 2000),
	status     text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','active','rejected','stopped')),
	reason     text,
	created_by uuid NOT NULL REFERENCES accounts(id),
	created_at timestamptz NOT NULL DEFAULT now(),
	decided_at timestamptz,
	CHECK (status NOT IN ('rejected','stopped') OR length(btrim(reason)) >= 3)
);
CREATE UNIQUE INDEX suppliers_name_once ON suppliers (lower(btrim(name_ar))) WHERE status <> 'rejected';

-- «العلاقات»: سجل تواصل — ينضاف بس
CREATE TABLE supplier_contacts (
	id          bigserial PRIMARY KEY,
	supplier_id uuid NOT NULL REFERENCES suppliers(id),
	note        text NOT NULL CHECK (length(btrim(note)) BETWEEN 2 AND 1000),
	by_id       uuid NOT NULL REFERENCES accounts(id),
	at          timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX supplier_contacts_at ON supplier_contacts (supplier_id, at DESC);

-- ═══ ٣.١ / ٣.٦ / ٣.٩ طلب المواد: الرقم من القاعدة ═══
CREATE TABLE material_counters (year integer PRIMARY KEY, last integer NOT NULL);

CREATE TABLE material_requests (
	id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code            text NOT NULL UNIQUE,
	kind            text NOT NULL CHECK (kind IN ('customer','internal')),
	booking_id      uuid REFERENCES bookings(id),
	requester_id    uuid NOT NULL REFERENCES accounts(id),
	note            text CHECK (note IS NULL OR length(note) <= 1000),
	source          text NOT NULL DEFAULT 'manual' CHECK (source IN ('manual','tools')),
	tool_request_id uuid,
	-- new = بانتظار التوفير (يتسعّر) · approval = بانتظار الموافقة · buying = جاري التوفير · done = تم التوفير
	status          text NOT NULL DEFAULT 'new' CHECK (status IN ('new','approval','buying','done','rejected','withdrawn')),
	round           integer NOT NULL DEFAULT 0, -- جولة التسعير
	priced_total    bigint CHECK (priced_total IS NULL OR priced_total >= 0),
	justification   text CHECK (justification IS NULL OR length(justification) <= 1000),
	priced_by       uuid REFERENCES accounts(id),
	priced_at       timestamptz,
	wf_id           uuid,
	reason          text,
	created_at      timestamptz NOT NULL DEFAULT now(),
	closed_at       timestamptz,
	CHECK ((kind = 'customer') = (booking_id IS NOT NULL)),
	CHECK ((source = 'tools') = (tool_request_id IS NOT NULL)),
	CHECK (status NOT IN ('rejected','withdrawn') OR length(btrim(reason)) >= 3),
	CHECK (status IN ('new','rejected','withdrawn') OR (priced_total IS NOT NULL AND priced_by IS NOT NULL))
);
CREATE INDEX material_requests_status ON material_requests (status, created_at);
CREATE UNIQUE INDEX material_requests_tool_once ON material_requests (tool_request_id) WHERE tool_request_id IS NOT NULL;

CREATE TABLE material_lines (
	id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	request_id        uuid NOT NULL REFERENCES material_requests(id),
	sort              integer NOT NULL,
	product_id        uuid REFERENCES stock_products(id), -- فاضي = نص حر (ما يدخل المخزن)
	description       text NOT NULL CHECK (length(btrim(description)) BETWEEN 2 AND 300),
	unit_label        text CHECK (unit_label IS NULL OR length(unit_label) <= 30),
	qty               numeric(12,2) NOT NULL CHECK (qty > 0),
	supplier_id       uuid REFERENCES suppliers(id),     -- التسعير
	unit_price        bigint CHECK (unit_price IS NULL OR unit_price >= 0),
	done              boolean NOT NULL DEFAULT false,    -- «تم» (٣.١)
	provided_qty      numeric(12,2) CHECK (provided_qty IS NULL OR provided_qty >= 0),
	provided_price    bigint CHECK (provided_price IS NULL OR provided_price >= 0),
	provided_supplier uuid REFERENCES suppliers(id),
	location_id       uuid REFERENCES stock_locations(id),
	done_by           uuid REFERENCES accounts(id),
	done_at           timestamptz,
	CHECK ((supplier_id IS NULL) = (unit_price IS NULL)),
	CHECK (NOT done OR (provided_qty IS NOT NULL AND provided_price IS NOT NULL AND provided_supplier IS NOT NULL AND done_by IS NOT NULL)),
	CHECK (NOT done OR product_id IS NULL OR provided_qty = 0 OR location_id IS NOT NULL),
	UNIQUE (request_id, sort)
);

-- العروض: كل جولة تسعير عروضها (المختار + الثانية). تنضاف بس.
CREATE TABLE material_quotes (
	id          bigserial PRIMARY KEY,
	request_id  uuid NOT NULL REFERENCES material_requests(id),
	round       integer NOT NULL,
	supplier_id uuid NOT NULL REFERENCES suppliers(id),
	total       bigint NOT NULL CHECK (total >= 0),
	chosen      boolean NOT NULL,
	note        text CHECK (note IS NULL OR length(note) <= 500),
	by_id       uuid NOT NULL REFERENCES accounts(id),
	at          timestamptz NOT NULL DEFAULT now(),
	UNIQUE (request_id, round, supplier_id)
);

-- ٣.١٤ تقييم المورد ويا «تم» — مرة لكل طلب ومورد
CREATE TABLE supplier_ratings (
	id          bigserial PRIMARY KEY,
	request_id  uuid NOT NULL REFERENCES material_requests(id),
	supplier_id uuid NOT NULL REFERENCES suppliers(id),
	price       smallint NOT NULL CHECK (price BETWEEN 1 AND 5),
	quality     smallint NOT NULL CHECK (quality BETWEEN 1 AND 5),
	speed       smallint NOT NULL CHECK (speed BETWEEN 1 AND 5),
	commitment  smallint NOT NULL CHECK (commitment BETWEEN 1 AND 5),
	dealing     smallint NOT NULL CHECK (dealing BETWEEN 1 AND 5),
	by_id       uuid NOT NULL REFERENCES accounts(id),
	at          timestamptz NOT NULL DEFAULT now(),
	UNIQUE (request_id, supplier_id)
);

CREATE TABLE material_events (
	id         bigserial PRIMARY KEY,
	request_id uuid NOT NULL REFERENCES material_requests(id),
	kind       text NOT NULL,
	from_st    text,
	to_st      text,
	note       text,
	by_id      uuid REFERENCES accounts(id),
	at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX material_events_req ON material_events (request_id, id);

-- ═══ الحمايات: ماكو حذف، السجلات تنضاف بس، والمادة اللي «تمّت» ما تتغير ═══
CREATE FUNCTION purchasing_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'purchasing: ماكو حذف'; END IF;
	IF TG_TABLE_NAME IN ('supplier_contacts','material_quotes','supplier_ratings','material_events') THEN
		RAISE EXCEPTION 'purchasing: السجل ينضاف بس';
	END IF;
	IF TG_TABLE_NAME = 'material_lines' THEN
		IF OLD.done THEN RAISE EXCEPTION 'purchasing: المادة اللي تمّت ما تتغير'; END IF;
	ELSIF TG_TABLE_NAME = 'material_requests' THEN
		IF OLD.status IN ('done','rejected','withdrawn') THEN RAISE EXCEPTION 'purchasing: الطلب المحسوم ما ينعاد'; END IF;
		IF NEW.code <> OLD.code OR NEW.kind <> OLD.kind OR NEW.requester_id <> OLD.requester_id THEN RAISE EXCEPTION 'purchasing: الرقم والنوع والطالب ثابتين'; END IF;
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER suppliers_guard BEFORE DELETE ON suppliers FOR EACH ROW EXECUTE FUNCTION purchasing_guard();
CREATE TRIGGER supplier_contacts_guard BEFORE UPDATE OR DELETE ON supplier_contacts FOR EACH ROW EXECUTE FUNCTION purchasing_guard();
CREATE TRIGGER material_requests_guard BEFORE UPDATE OR DELETE ON material_requests FOR EACH ROW EXECUTE FUNCTION purchasing_guard();
CREATE TRIGGER material_lines_guard BEFORE UPDATE OR DELETE ON material_lines FOR EACH ROW EXECUTE FUNCTION purchasing_guard();
CREATE TRIGGER material_quotes_guard BEFORE UPDATE OR DELETE ON material_quotes FOR EACH ROW EXECUTE FUNCTION purchasing_guard();
CREATE TRIGGER supplier_ratings_guard BEFORE UPDATE OR DELETE ON supplier_ratings FOR EACH ROW EXECUTE FUNCTION purchasing_guard();
CREATE TRIGGER material_events_guard BEFORE UPDATE OR DELETE ON material_events FOR EACH ROW EXECUTE FUNCTION purchasing_guard();

-- ═══ المسارات المرسومة (الأدمن يگدر يرسم غيرها) ═══
-- ٣.٨ لحد حد الموافقة: رئيس سلاسل التوريد · فوگه: هو وبعده الإدارة
INSERT INTO workflow_definitions (flow, code, version, name_ar, steps, status, published_at) VALUES
('purchasing.request', 'default', 1, 'طلب مواد — رئيس سلاسل التوريد',
	'[{"name": "موافقة سلاسل التوريد", "seat": "unit", "unit": "supply"}]', 'active', now()),
('purchasing.request', 'over_limit', 1, 'طلب مواد فوگ الحد — سلاسل التوريد ثم الإدارة',
	'[{"name": "موافقة سلاسل التوريد", "seat": "unit", "unit": "supply"}, {"name": "موافقة الإدارة", "seat": "unit", "unit": "admin"}]', 'active', now()),
-- ٣.١٢ المورد الجديد: المالك
('purchasing.supplier', 'default', 1, 'مورد جديد — المالك', '[{"name": "موافقة المالك", "seat": "owner"}]', 'active', now());
`})
}
