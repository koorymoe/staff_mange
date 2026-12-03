package stock

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 32, App: "stock", Name: "stock", SQL: `
-- ═══ ٢.٣ المواقع: كل موقع إله وحدة (برمزها الثابت — يعبر نسخ الهيكل)، وصلاحية الحركة بنطاق الدور ═══
CREATE TABLE stock_locations (
	id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code       text NOT NULL UNIQUE CHECK (code ~ '^[a-z][a-z0-9_]{1,40}$'),
	name_ar    text NOT NULL CHECK (length(btrim(name_ar)) BETWEEN 2 AND 80),
	unit_code  text CHECK (unit_code IS NULL OR unit_code ~ '^[a-z0-9_]{2,60}$'), -- فاضي = بس اللي نطاقه الشركة كلها
	active     boolean NOT NULL DEFAULT true,
	reason     text,
	created_by uuid REFERENCES accounts(id),
	created_at timestamptz NOT NULL DEFAULT now(),
	CHECK (active OR length(btrim(reason)) >= 3)
);
CREATE UNIQUE INDEX stock_locations_name_once ON stock_locations (name_ar) WHERE active;

-- ═══ ٢.١ المنتجات والمواد ═══
CREATE TABLE stock_products (
	id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code          text NOT NULL UNIQUE CHECK (code ~ '^[A-Za-z0-9][A-Za-z0-9_.-]{1,40}$'),
	name_ar       text NOT NULL CHECK (length(btrim(name_ar)) BETWEEN 2 AND 160),
	model         text CHECK (model IS NULL OR length(model) <= 80),
	unit_label    text NOT NULL DEFAULT 'قطعة' CHECK (length(btrim(unit_label)) BETWEEN 1 AND 30),
	category_id   uuid REFERENCES settings_items(id),
	specs         text CHECK (specs IS NULL OR length(specs) <= 4000),
	image_id      uuid REFERENCES files(id),
	default_price bigint NOT NULL DEFAULT 0 CHECK (default_price >= 0),
	min_qty       numeric(14,2) NOT NULL DEFAULT 0 CHECK (min_qty >= 0), -- ٢.٤
	active        boolean NOT NULL DEFAULT true,
	reason        text,
	created_by    uuid REFERENCES accounts(id),
	created_at    timestamptz NOT NULL DEFAULT now(),
	updated_at    timestamptz NOT NULL DEFAULT now(),
	CHECK (active OR length(btrim(reason)) >= 3)
);
CREATE INDEX stock_products_name ON stock_products (lower(name_ar));

-- ═══ ٢.٢ الحركات — الرصيد منها بس، ما تتعدل، وما ينزل تحت الصفر بأي موقع ═══
CREATE TABLE stock_moves (
	id          bigserial PRIMARY KEY,
	product_id  uuid NOT NULL REFERENCES stock_products(id),
	location_id uuid NOT NULL REFERENCES stock_locations(id),
	qty         numeric(14,2) NOT NULL CHECK (qty <> 0),
	kind        text NOT NULL CHECK (kind IN ('receive','issue','return','transfer_out','transfer_in','adjust')),
	target      text CHECK (target IN ('booking','project','employee','other')),
	booking_id  uuid REFERENCES bookings(id),
	account_id  uuid REFERENCES accounts(id),
	ref         text CHECK (ref IS NULL OR length(ref) <= 120),
	transfer_id uuid,
	unit_cost   bigint CHECK (unit_cost IS NULL OR unit_cost >= 0),
	reason      text CHECK (reason IS NULL OR length(reason) <= 500),
	by_id       uuid NOT NULL REFERENCES accounts(id),
	at          timestamptz NOT NULL DEFAULT now(),
	CHECK ((kind IN ('receive','return','transfer_in') AND qty > 0) OR (kind IN ('issue','transfer_out') AND qty < 0) OR kind = 'adjust'),
	CHECK (kind <> 'adjust' OR length(btrim(reason)) >= 3),
	CHECK ((kind IN ('transfer_out','transfer_in')) = (transfer_id IS NOT NULL)),
	CHECK ((kind = 'issue') = (target IS NOT NULL)),
	CHECK (target <> 'booking' OR booking_id IS NOT NULL),
	CHECK (target <> 'employee' OR account_id IS NOT NULL),
	CHECK (target NOT IN ('project','other') OR length(btrim(ref)) >= 2)
);
CREATE INDEX stock_moves_balance ON stock_moves (product_id, location_id);
CREATE INDEX stock_moves_at ON stock_moves (at DESC);

CREATE FUNCTION stock_moves_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE bal numeric;
BEGIN
	IF TG_OP <> 'INSERT' THEN RAISE EXCEPTION 'stock: الحركة ما تتعدل ولا تنحذف — سوّي تسوية بسبب'; END IF;
	-- قفل المنتج: حركتين بنفس اللحظة ما يعبرون فحص الرصيد سوا
	PERFORM 1 FROM stock_products WHERE id = NEW.product_id FOR UPDATE;
	SELECT COALESCE(sum(qty), 0) + NEW.qty INTO bal FROM stock_moves WHERE product_id = NEW.product_id AND location_id = NEW.location_id;
	IF bal < 0 THEN RAISE EXCEPTION 'stock: الرصيد بهالموقع ما يكفي'; END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER stock_moves_guard BEFORE INSERT OR UPDATE OR DELETE ON stock_moves FOR EACH ROW EXECUTE FUNCTION stock_moves_guard();

CREATE FUNCTION stock_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'stock: ماكو حذف — أوقفه بسبب'; END IF;
	IF NEW.code <> OLD.code THEN RAISE EXCEPTION 'stock: الرمز ما يتغير'; END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER stock_products_guard BEFORE UPDATE OR DELETE ON stock_products FOR EACH ROW EXECUTE FUNCTION stock_guard();
CREATE TRIGGER stock_locations_guard BEFORE UPDATE OR DELETE ON stock_locations FOR EACH ROW EXECUTE FUNCTION stock_guard();

INSERT INTO stock_locations (code, name_ar) VALUES ('main', 'المخزن الرئيسي');
`})
}
