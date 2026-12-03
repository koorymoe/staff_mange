package fleet

import "alamani/internal/platform/db"

// قواعد السيارات (`docs/rules/FLEET.md` — مسودة، القرارات المفوّضة ت٣٤ بـDELEGATED.md).
func init() {
	db.Register(db.Migration{Version: 49, App: "fleet", Name: "fleet_vehicles_missions_logs", SQL: `
-- ═══ ١.١ السيارة — ما تنحذف، تتوقف بسبب (١.٢) ═══
CREATE TABLE fleet_vehicles (
	id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	name           text NOT NULL CHECK (length(btrim(name)) BETWEEN 2 AND 80),
	plate          text NOT NULL CHECK (length(btrim(plate)) BETWEEN 2 AND 20),
	model          text CHECK (model IS NULL OR length(model) <= 80),
	year           integer CHECK (year IS NULL OR year BETWEEN 1980 AND 2100),
	fuel           text CHECK (fuel IS NULL OR fuel IN ('petrol','diesel','hybrid','electric','gas')),
	odometer       integer NOT NULL DEFAULT 0 CHECK (odometer BETWEEN 0 AND 3000000), -- ٣.١
	active         boolean NOT NULL DEFAULT true,
	deactivated_at timestamptz,
	reason         text,
	created_by     uuid NOT NULL REFERENCES accounts(id),
	created_at     timestamptz NOT NULL DEFAULT now(),
	CHECK (active OR (deactivated_at IS NOT NULL AND length(btrim(reason)) >= 3))
);
CREATE UNIQUE INDEX fleet_vehicles_plate ON fleet_vehicles (upper(replace(plate, ' ', '')));

-- ═══ ١.٣ الورق: آخر ورقة من كل نوع هي الحالية (القديمة تبقى تاريخ) ═══
CREATE TABLE fleet_documents (
	id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	vehicle_id uuid NOT NULL REFERENCES fleet_vehicles(id),
	kind       text NOT NULL CHECK (kind IN ('insurance','registration','inspection','other')),
	label      text CHECK (label IS NULL OR length(label) <= 80),
	expires_on date NOT NULL,
	note       text CHECK (note IS NULL OR length(note) <= 500),
	by_id      uuid NOT NULL REFERENCES accounts(id),
	at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX fleet_documents_vehicle ON fleet_documents (vehicle_id, kind, at DESC);

-- ═══ ٢.٣–٢.٥ المشوار: مفتوح واحد لكل سيارة ولكل سوّاق، والعداد ما يرجع ═══
CREATE SEQUENCE fleet_mission_seq;
CREATE TABLE fleet_missions (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code        text NOT NULL UNIQUE DEFAULT ('TRIP-' || lpad(nextval('fleet_mission_seq')::text, 5, '0')),
	vehicle_id  uuid NOT NULL REFERENCES fleet_vehicles(id),
	driver_id   uuid NOT NULL REFERENCES accounts(id),
	purpose     text NOT NULL CHECK (length(btrim(purpose)) BETWEEN 3 AND 200),
	destination text NOT NULL CHECK (length(btrim(destination)) BETWEEN 2 AND 200),
	start_km    integer NOT NULL CHECK (start_km BETWEEN 0 AND 3000000),
	end_km      integer CHECK (end_km IS NULL OR end_km BETWEEN 0 AND 3000000),
	status      text NOT NULL DEFAULT 'open' CHECK (status IN ('open','done')),
	override    text CHECK (override IS NULL OR length(btrim(override)) >= 3), -- ٤.٤ صيانة فايتة وبدا بموافقة المسؤول
	started_by  uuid NOT NULL REFERENCES accounts(id),
	started_at  timestamptz NOT NULL DEFAULT now(),
	ended_by    uuid REFERENCES accounts(id),
	ended_at    timestamptz,
	CHECK ((status = 'done') = (ended_at IS NOT NULL AND end_km IS NOT NULL)),
	CHECK (end_km IS NULL OR (end_km >= start_km AND end_km - start_km <= 2000))
);
CREATE UNIQUE INDEX fleet_missions_open_vehicle ON fleet_missions (vehicle_id) WHERE status = 'open';
CREATE UNIQUE INDEX fleet_missions_open_driver ON fleet_missions (driver_id) WHERE status = 'open';

-- ═══ ٣ السجل: وقود (بوصل إلزامي — ٣.٢)، زيت، صيانة، تنظيف. الغلط ينلغي بسبب، ما ينحذف ═══
CREATE TABLE fleet_logs (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	vehicle_id  uuid NOT NULL REFERENCES fleet_vehicles(id),
	kind        text NOT NULL CHECK (kind IN ('fuel','oil','maintenance','cleaning')),
	cost        bigint NOT NULL CHECK (cost >= 0),
	odometer    integer CHECK (odometer IS NULL OR odometer BETWEEN 0 AND 3000000),
	liters      numeric(7,2) CHECK (liters IS NULL OR liters > 0),
	station     text CHECK (station IS NULL OR length(station) <= 120),
	receipt_no  text CHECK (receipt_no IS NULL OR length(receipt_no) <= 60),
	receipt_id  uuid REFERENCES files(id),
	next_on     date,
	next_km     integer CHECK (next_km IS NULL OR next_km BETWEEN 0 AND 3000000),
	note        text CHECK (note IS NULL OR length(note) <= 1000),
	anomaly     boolean NOT NULL DEFAULT false, -- ٣.٣ أعلى من معدل آخر 5 تعبئات بـ40٪
	by_id       uuid NOT NULL REFERENCES accounts(id),
	at          timestamptz NOT NULL DEFAULT now(),
	voided_at   timestamptz,
	void_reason text,
	CHECK (kind <> 'fuel' OR (liters IS NOT NULL AND receipt_id IS NOT NULL)),
	CHECK (kind IN ('oil','maintenance') OR (next_on IS NULL AND next_km IS NULL)),
	CHECK ((voided_at IS NULL) = (void_reason IS NULL))
);
CREATE INDEX fleet_logs_vehicle ON fleet_logs (vehicle_id, kind, at DESC) WHERE voided_at IS NULL;

-- ═══ ٥.١ التقييم اليومي (0–4 بعشر بنود) — واحد لكل سيارة باليوم، يتعدل بنفس اليوم بس ═══
CREATE TABLE fleet_ratings (
	id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	vehicle_id uuid NOT NULL REFERENCES fleet_vehicles(id),
	day        date NOT NULL,
	scores     jsonb NOT NULL CHECK (jsonb_typeof(scores) = 'object'),
	score      numeric(5,1) CHECK (score IS NULL OR score BETWEEN 0 AND 100),
	fault      text CHECK (fault IS NULL OR length(fault) <= 1000),
	by_id      uuid NOT NULL REFERENCES accounts(id),
	at         timestamptz NOT NULL DEFAULT now(),
	UNIQUE (vehicle_id, day)
);

CREATE FUNCTION fleet_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'fleet: ماكو حذف'; END IF;
	IF TG_TABLE_NAME = 'fleet_documents' THEN RAISE EXCEPTION 'fleet: الورقة ما تتعدل — سجّل ورقة جديدة'; END IF;
	IF TG_TABLE_NAME = 'fleet_missions' THEN
		IF OLD.status = 'done' THEN RAISE EXCEPTION 'fleet: المشوار المنتهي ما يتغير'; END IF;
	ELSIF TG_TABLE_NAME = 'fleet_logs' THEN
		IF OLD.voided_at IS NOT NULL OR to_jsonb(NEW) - '{voided_at,void_reason}'::text[] IS DISTINCT FROM to_jsonb(OLD) - '{voided_at,void_reason}'::text[] THEN
			RAISE EXCEPTION 'fleet: السجل ما يتعدل — ألغه بسبب وسجّل من جديد';
		END IF;
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER fleet_vehicles_guard BEFORE DELETE ON fleet_vehicles FOR EACH ROW EXECUTE FUNCTION fleet_guard();
CREATE TRIGGER fleet_documents_guard BEFORE UPDATE OR DELETE ON fleet_documents FOR EACH ROW EXECUTE FUNCTION fleet_guard();
CREATE TRIGGER fleet_missions_guard BEFORE UPDATE OR DELETE ON fleet_missions FOR EACH ROW EXECUTE FUNCTION fleet_guard();
CREATE TRIGGER fleet_logs_guard BEFORE UPDATE OR DELETE ON fleet_logs FOR EACH ROW EXECUTE FUNCTION fleet_guard();
CREATE TRIGGER fleet_ratings_guard BEFORE DELETE ON fleet_ratings FOR EACH ROW EXECUTE FUNCTION fleet_guard();
`})
}
