package fleet

import "alamani/internal/platform/db"

// المرحلة ب (٢): القطع (٤.٢)، والغسل (٥.٣–٥.٤) — ت٥٦.
func init() {
	db.Register(db.Migration{Version: 57, App: "fleet", Name: "parts_wash", SQL: `
-- ═══ ٤.٢ القطع (تاير، بطارية…): عمرها بالكم و/أو بالأشهر — التبديل قطعة جديدة، والقديمة تبقى تاريخ ═══
CREATE TABLE fleet_parts (
	id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	vehicle_id   uuid NOT NULL REFERENCES fleet_vehicles(id),
	name         text NOT NULL CHECK (length(btrim(name)) BETWEEN 2 AND 60),
	installed_on date NOT NULL,
	installed_km integer NOT NULL CHECK (installed_km BETWEEN 0 AND 3000000),
	life_km      integer CHECK (life_km IS NULL OR life_km BETWEEN 100 AND 1000000),
	life_months  integer CHECK (life_months IS NULL OR life_months BETWEEN 1 AND 240),
	cost         bigint NOT NULL DEFAULT 0 CHECK (cost BETWEEN 0 AND 999000000000),
	note         text CHECK (note IS NULL OR length(note) <= 500),
	replaced_by  uuid REFERENCES fleet_parts(id),
	by_id        uuid NOT NULL REFERENCES accounts(id),
	at           timestamptz NOT NULL DEFAULT now(),
	CHECK (life_km IS NOT NULL OR life_months IS NOT NULL)
);
CREATE INDEX fleet_parts_current ON fleet_parts (vehicle_id) WHERE replaced_by IS NULL;

-- ═══ ٥.٤ «تم الغسل»: مرة باليوم لكل سيارة (بتوقيت بغداد)، والتراجع بنفس اليوم وبس مالته ═══
CREATE TABLE fleet_washes (
	vehicle_id uuid NOT NULL REFERENCES fleet_vehicles(id),
	day        date NOT NULL,
	by_id      uuid NOT NULL REFERENCES accounts(id),
	at         timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (vehicle_id, day)
);

CREATE FUNCTION fleet_parts_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'fleet: القطعة ما تنحذف — بدّلها'; END IF;
	IF OLD.replaced_by IS NOT NULL OR to_jsonb(NEW) - 'replaced_by' IS DISTINCT FROM to_jsonb(OLD) - 'replaced_by' THEN
		RAISE EXCEPTION 'fleet: القطعة ما تتعدل — سجّل التبديل';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER fleet_parts_guard BEFORE UPDATE OR DELETE ON fleet_parts FOR EACH ROW EXECUTE FUNCTION fleet_parts_guard();
`})
}
