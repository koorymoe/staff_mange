package customers

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 20, App: "customers", Name: "customers_merges_vip", SQL: `
CREATE SEQUENCE customer_code_seq;

-- ═══ الزبون (قواعد الزبائن ٢) ═══
CREATE TABLE customers (
	id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code             text NOT NULL UNIQUE DEFAULT ('CUST-' || lpad(nextval('customer_code_seq')::text, 5, '0')), -- ٢.٣ من القاعدة
	kind             text NOT NULL CHECK (kind IN ('person','org')),
	name             text NOT NULL CHECK (length(btrim(name)) BETWEEN 2 AND 160),
	contact_name     text CHECK (contact_name IS NULL OR length(btrim(contact_name)) BETWEEN 2 AND 120),
	phone            text NOT NULL CHECK (phone ~ '^07[0-9]{9}$'), -- ٢.٢ موحّد
	phone2           text CHECK (phone2 IS NULL OR phone2 ~ '^07[0-9]{9}$'),
	governorate_code text REFERENCES geo_divisions(code),
	district_code    text REFERENCES geo_divisions(code),
	subdistrict_code text REFERENCES geo_divisions(code),
	locality_id      uuid REFERENCES geo_localities(id),
	address_text     text CHECK (address_text IS NULL OR length(address_text) <= 300),
	notes            text CHECK (notes IS NULL OR length(notes) <= 1000),
	vip              boolean NOT NULL DEFAULT false,
	vip_title        text CHECK (vip_title IS NULL OR length(btrim(vip_title)) BETWEEN 2 AND 120),
	merged_into      uuid REFERENCES customers(id), -- ٣.٢ مدموج: ما ينحذف
	account_id       uuid UNIQUE REFERENCES accounts(id), -- ٨ حساب تطبيق الزبون (بعدين)
	active           boolean NOT NULL DEFAULT true,
	deactivated_at   timestamptz,
	deactivated_by   uuid REFERENCES accounts(id),
	reason           text,
	created_by       uuid REFERENCES accounts(id),
	created_at       timestamptz NOT NULL DEFAULT now(),
	updated_by       uuid REFERENCES accounts(id),
	updated_at       timestamptz NOT NULL DEFAULT now(),
	-- ٢.١ الشخص: اسم رباعي (4 كلمات أو أكثر). الشركة: الاسم + المسؤول
	CHECK (kind <> 'person' OR array_length(regexp_split_to_array(btrim(name), '\s+'), 1) >= 4),
	CHECK ((kind = 'org') = (contact_name IS NOT NULL)),
	CHECK (vip = (vip_title IS NOT NULL)),
	CHECK (merged_into IS NULL OR merged_into <> id),
	CHECK (phone2 IS NULL OR phone2 <> phone),
	CHECK (active OR (deactivated_at IS NOT NULL AND length(btrim(reason)) >= 3))
);
-- ٢.٢ الهاتف ما يتكرر بين زبونين (المدموج خارج الحساب — رقمه صار للأصلي)
CREATE UNIQUE INDEX customers_phone_once ON customers (phone) WHERE merged_into IS NULL;
CREATE INDEX customers_phone2 ON customers (phone2) WHERE phone2 IS NOT NULL;
CREATE INDEX customers_name ON customers (lower(name));
CREATE INDEX customers_merged ON customers (merged_into) WHERE merged_into IS NOT NULL;

CREATE FUNCTION customers_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'customers: ماكو حذف للزبون — أوقفه بسبب'; END IF;
	IF NOT geo_address_ok(NEW.governorate_code, NEW.district_code, NEW.subdistrict_code) THEN
		RAISE EXCEPTION 'customers: تسلسل العنوان غلط';
	END IF;
	IF TG_OP = 'UPDATE' AND (NEW.code, NEW.created_by, NEW.created_at) IS DISTINCT FROM (OLD.code, OLD.created_by, OLD.created_at) THEN
		RAISE EXCEPTION 'customers: كود الزبون ما يتغير';
	END IF;
	-- الدمج بطبقة وحدة: ما ينضم لمدموج، والمدموج بيه ما ينضم لغيره
	IF NEW.merged_into IS NOT NULL AND (
		EXISTS (SELECT 1 FROM customers WHERE id = NEW.merged_into AND merged_into IS NOT NULL) OR
		EXISTS (SELECT 1 FROM customers WHERE merged_into = NEW.id)) THEN
		RAISE EXCEPTION 'customers: الدمج بطبقة وحدة — ادمج بالأصلي';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER customers_guard BEFORE INSERT OR UPDATE OR DELETE ON customers FOR EACH ROW EXECUTE FUNCTION customers_guard();

-- ═══ طلبات الدمج (٣) و VIP (٤): تمشي بمحرك الموافقات، والنتيجة ترجع بنفس المعاملة ═══
CREATE TABLE customer_merges (
	id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	source_id    uuid NOT NULL REFERENCES customers(id), -- المكرر
	target_id    uuid NOT NULL REFERENCES customers(id), -- الأصلي
	reason       text NOT NULL CHECK (length(btrim(reason)) BETWEEN 3 AND 500),
	status       text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected','withdrawn')),
	workflow_id  uuid REFERENCES workflow_requests(id),
	requested_by uuid NOT NULL REFERENCES accounts(id),
	created_at   timestamptz NOT NULL DEFAULT now(),
	decided_at   timestamptz,
	undone_at    timestamptz, -- ٣.٣ فك الدمج
	undone_by    uuid REFERENCES accounts(id),
	undo_reason  text,
	CHECK (source_id <> target_id),
	CHECK ((status = 'pending') = (decided_at IS NULL)),
	CHECK (undone_at IS NULL OR (status = 'approved' AND length(btrim(undo_reason)) >= 3))
);
CREATE UNIQUE INDEX customer_merge_one_open ON customer_merges (source_id) WHERE status = 'pending';

CREATE TABLE customer_vip_requests (
	id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	customer_id  uuid NOT NULL REFERENCES customers(id),
	action       text NOT NULL CHECK (action IN ('add','remove')),
	title        text CHECK (title IS NULL OR length(btrim(title)) BETWEEN 2 AND 120),
	reason       text NOT NULL CHECK (length(btrim(reason)) BETWEEN 3 AND 500),
	status       text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected','withdrawn')),
	workflow_id  uuid REFERENCES workflow_requests(id),
	requested_by uuid NOT NULL REFERENCES accounts(id),
	created_at   timestamptz NOT NULL DEFAULT now(),
	decided_at   timestamptz,
	CHECK ((action = 'add') = (title IS NOT NULL)),
	CHECK ((status = 'pending') = (decided_at IS NULL))
);
CREATE UNIQUE INDEX customer_vip_one_open ON customer_vip_requests (customer_id) WHERE status = 'pending';

-- الطلب المسكّر ما يتغير (غير فك الدمج مرة وحدة)، ولا حذف
CREATE FUNCTION customer_requests_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE moving jsonb := '{}';
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'customers: ماكو حذف للطلب'; END IF;
	IF OLD.status = 'pending' THEN
		moving := to_jsonb(NEW) - 'status' - 'decided_at' - 'workflow_id';
		IF moving IS DISTINCT FROM to_jsonb(OLD) - 'status' - 'decided_at' - 'workflow_id' THEN RAISE EXCEPTION 'customers: تفاصيل الطلب ما تتعدل'; END IF;
		IF OLD.workflow_id IS NOT NULL AND NEW.workflow_id IS DISTINCT FROM OLD.workflow_id THEN RAISE EXCEPTION 'customers: مسار الطلب ما يتغير'; END IF;
		RETURN NEW;
	END IF;
	IF TG_TABLE_NAME = 'customer_merges' AND OLD.status = 'approved' AND OLD.undone_at IS NULL
		AND to_jsonb(NEW) - 'undone_at' - 'undone_by' - 'undo_reason' = to_jsonb(OLD) - 'undone_at' - 'undone_by' - 'undo_reason' THEN
		RETURN NEW;
	END IF;
	RAISE EXCEPTION 'customers: الطلب مسكّر وما يتغير';
END $$;
CREATE TRIGGER customer_merges_guard BEFORE UPDATE OR DELETE ON customer_merges FOR EACH ROW EXECUTE FUNCTION customer_requests_guard();
CREATE TRIGGER customer_vip_guard BEFORE UPDATE OR DELETE ON customer_vip_requests FOR EACH ROW EXECUTE FUNCTION customer_requests_guard();
`})
}
