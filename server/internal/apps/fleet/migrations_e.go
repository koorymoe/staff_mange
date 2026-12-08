package fleet

import "alamani/internal/platform/db"

// قبول النظام (assets) — FLEET.md ١.٤ السوّاق المخوّل: رقم الإجازة وانتهاؤها والتعهد والسيارات المسموحة.
// كل تعديل نسخة جديدة (الأحدث لكل موظف = الحالي)، وما يتعدل ولا ينحذف شي.
func init() {
	db.Register(db.Migration{Version: 99, App: "fleet", Name: "fleet_drivers", SQL: `
CREATE TABLE fleet_drivers (
	id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	account_id     uuid NOT NULL REFERENCES accounts(id),
	license_no     text NOT NULL CHECK (length(btrim(license_no)) BETWEEN 3 AND 40),
	license_expiry date NOT NULL,
	pledge_on      date,                               -- يوم توقيع التعهد (فاضي = ما وقّع)
	all_vehicles   boolean NOT NULL DEFAULT false,
	vehicles       uuid[] NOT NULL DEFAULT '{}',
	active         boolean NOT NULL DEFAULT true,      -- false = التخويل انسحب
	reason         text CHECK (reason IS NULL OR length(reason) <= 300),
	by_id          uuid NOT NULL REFERENCES accounts(id),
	at             timestamptz NOT NULL DEFAULT now(),
	CHECK (active OR length(btrim(reason)) >= 3),
	CHECK (NOT active OR all_vehicles OR cardinality(vehicles) > 0)
);
CREATE INDEX fleet_drivers_cur ON fleet_drivers (account_id, at DESC);
CREATE FUNCTION fleet_drivers_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	RAISE EXCEPTION 'fleet: التخويل ما يتعدل ولا ينحذف — سجّل نسخة جديدة';
END $$;
CREATE TRIGGER fleet_drivers_guard BEFORE UPDATE OR DELETE ON fleet_drivers FOR EACH ROW EXECUTE FUNCTION fleet_drivers_guard();
`})
}
