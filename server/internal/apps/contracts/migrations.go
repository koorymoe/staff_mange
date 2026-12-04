package contracts

import "alamani/internal/platform/db"

// عقود الصيانة الدورية (rules/MAINTENANCE.md — مسودة 12-04 بالنيابة، ت٥٤): زبون عنده زيارة كل كم شهر،
// وقبل الموعد بأسبوع النظام يفتح حجز الزيارة لحاله ويوصل للمنسّقين مثل أي حجز.
func init() {
	db.Register(db.Migration{Version: 55, App: "contracts", Name: "maintenance_contracts", SQL: `
CREATE SEQUENCE contract_code_seq;

CREATE TABLE maintenance_contracts (
	id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code            text NOT NULL UNIQUE DEFAULT ('CON-' || lpad(nextval('contract_code_seq')::text, 5, '0')),
	customer_id     uuid NOT NULL REFERENCES customers(id),
	kind_id         uuid NOT NULL REFERENCES settings_items(id), -- نوع الحجز اللي ينفتح (booking_kinds)
	services        jsonb NOT NULL CHECK (jsonb_typeof(services) = 'array' AND jsonb_array_length(services) BETWEEN 1 AND 5), -- ١.١ قالب الزيارة: الخدمات وبنودها
	address         jsonb, -- فاضي = عنوان الزبون يوم الزيارة
	device_count    integer CHECK (device_count IS NULL OR device_count BETWEEN 1 AND 1000),
	vehicle_type    text CHECK (vehicle_type IS NULL OR length(btrim(vehicle_type)) BETWEEN 2 AND 60),
	interval_months integer NOT NULL CHECK (interval_months BETWEEN 1 AND 24), -- ١.٢
	next_visit      date NOT NULL,
	notes           text CHECK (notes IS NULL OR length(notes) <= 1000),
	active          boolean NOT NULL DEFAULT true,
	stop_reason     text,
	stopped_at      timestamptz,
	stopped_by      uuid REFERENCES accounts(id),
	created_by      uuid NOT NULL REFERENCES accounts(id),
	created_at      timestamptz NOT NULL DEFAULT now(),
	updated_at      timestamptz NOT NULL DEFAULT now(),
	CHECK ((device_count IS NULL) = (vehicle_type IS NULL)),
	-- ٣.١ الإيقاف بدل الحذف — بسبب
	CHECK (active OR (stop_reason IS NOT NULL AND length(btrim(stop_reason)) >= 3 AND stopped_at IS NOT NULL))
);
CREATE INDEX maintenance_contracts_due ON maintenance_contracts (next_visit) WHERE active;
CREATE INDEX maintenance_contracts_customer ON maintenance_contracts (customer_id);
CREATE FUNCTION maintenance_contracts_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'contracts: العقد ما ينحذف — وقّفه بسبب'; END IF;
	IF (NEW.code, NEW.customer_id, NEW.created_by, NEW.created_at) IS DISTINCT FROM (OLD.code, OLD.customer_id, OLD.created_by, OLD.created_at) THEN
		RAISE EXCEPTION 'contracts: رقم العقد وزبونه ما يتغيرون';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER maintenance_contracts_guard BEFORE UPDATE OR DELETE ON maintenance_contracts FOR EACH ROW EXECUTE FUNCTION maintenance_contracts_guard();

-- ٢ زيارات العقد: وحدة لكل موعد (ما تنفتح مرتين)، وشنو صار بيها
CREATE TABLE contract_visits (
	id          bigserial PRIMARY KEY,
	contract_id uuid NOT NULL REFERENCES maintenance_contracts(id),
	due_date    date NOT NULL,
	status      text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','booked','failed')),
	booking_id  uuid REFERENCES bookings(id),
	error       text CHECK (error IS NULL OR length(error) <= 500),
	created_at  timestamptz NOT NULL DEFAULT now(),
	settled_at  timestamptz,
	UNIQUE (contract_id, due_date),
	CHECK ((status = 'booked') = (booking_id IS NOT NULL)),
	CHECK ((status = 'failed') = (error IS NOT NULL)),
	CHECK ((status = 'pending') = (settled_at IS NULL))
);
CREATE INDEX contract_visits_pending ON contract_visits (created_at) WHERE status = 'pending';
CREATE FUNCTION contract_visits_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'contracts: سجل الزيارات ما ينحذف'; END IF;
	IF OLD.status <> 'pending' OR (NEW.contract_id, NEW.due_date) IS DISTINCT FROM (OLD.contract_id, OLD.due_date) THEN
		RAISE EXCEPTION 'contracts: الزيارة المحسومة ما تتغير';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER contract_visits_guard BEFORE UPDATE OR DELETE ON contract_visits FOR EACH ROW EXECUTE FUNCTION contract_visits_guard();
`})
}
