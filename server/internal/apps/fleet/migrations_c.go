package fleet

import "alamani/internal/platform/db"

// المرحلة ب (FLEET.md ٢.١–٢.٢ الحجز المسبق، ٢.٧ تقييم المشوار، ٤.٣ الأعطال والحوادث) — ت٥٥.
func init() {
	db.Register(db.Migration{Version: 56, App: "fleet", Name: "reservations_trip_ratings_incidents", SQL: `
-- ═══ ٢.١ الحجز المسبق: يوافق أو يرفض بسبب، وما يتداخل ويا معلّق أو موافق ═══
CREATE SEQUENCE fleet_reservation_seq;
CREATE TABLE fleet_reservations (
	id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code         text NOT NULL UNIQUE DEFAULT ('RSV-' || lpad(nextval('fleet_reservation_seq')::text, 5, '0')),
	vehicle_id   uuid NOT NULL REFERENCES fleet_vehicles(id),
	requester_id uuid NOT NULL REFERENCES accounts(id),
	purpose      text NOT NULL CHECK (length(btrim(purpose)) BETWEEN 3 AND 200),
	from_at      timestamptz NOT NULL,
	to_at        timestamptz NOT NULL,
	status       text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected','cancelled')),
	reason       text,
	decided_by   uuid REFERENCES accounts(id),
	decided_at   timestamptz,
	created_at   timestamptz NOT NULL DEFAULT now(),
	CHECK (to_at > from_at AND to_at - from_at <= interval '14 days'),
	CHECK ((status IN ('rejected','cancelled')) = (reason IS NOT NULL AND length(btrim(reason)) >= 3)),
	CHECK ((status = 'pending') = (decided_at IS NULL)),
	CONSTRAINT fleet_reservations_no_overlap EXCLUDE USING gist (vehicle_id WITH =, tstzrange(from_at, to_at) WITH &&) WHERE (status IN ('pending','approved'))
);
CREATE INDEX fleet_reservations_requester ON fleet_reservations (requester_id, from_at DESC);
-- ٢.٦ المشوار يرتبط بالحجز الموافق تلقائياً (بلا حجز = يمشي، والمراقب يشوفه)
ALTER TABLE fleet_missions ADD COLUMN reservation_id uuid REFERENCES fleet_reservations(id);

-- ═══ ٢.٧ تقييم المشوار بعد ما يخلص: مرة وحدة، 1–5 بأربع بنود ═══
CREATE TABLE fleet_trip_ratings (
	mission_id  uuid PRIMARY KEY REFERENCES fleet_missions(id),
	commitment  smallint NOT NULL CHECK (commitment BETWEEN 1 AND 5),  -- الالتزام
	care        smallint NOT NULL CHECK (care BETWEEN 1 AND 5),        -- العناية بالسيارة
	driving     smallint NOT NULL CHECK (driving BETWEEN 1 AND 5),     -- السياقة
	cleanliness smallint NOT NULL CHECK (cleanliness BETWEEN 1 AND 5), -- النظافة
	note        text CHECK (note IS NULL OR length(note) <= 500),
	by_id       uuid NOT NULL REFERENCES accounts(id),
	at          timestamptz NOT NULL DEFAULT now()
);

-- ═══ ٤.٣ العطل / الضرر / الحادث: مفتوح ← محلول ويا كلفة التصليح ═══
CREATE SEQUENCE fleet_incident_seq;
CREATE TABLE fleet_incidents (
	id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code          text NOT NULL UNIQUE DEFAULT ('INC-' || lpad(nextval('fleet_incident_seq')::text, 5, '0')),
	vehicle_id    uuid NOT NULL REFERENCES fleet_vehicles(id),
	kind          text NOT NULL CHECK (kind IN ('fault','damage','accident')),
	description   text NOT NULL CHECK (length(btrim(description)) BETWEEN 5 AND 2000),
	place         text CHECK (place IS NULL OR length(btrim(place)) BETWEEN 2 AND 200),
	driver_id     uuid REFERENCES accounts(id),
	witnesses     text CHECK (witnesses IS NULL OR length(witnesses) <= 300),
	police_report text CHECK (police_report IS NULL OR length(police_report) <= 60),
	status        text NOT NULL DEFAULT 'open' CHECK (status IN ('open','resolved')),
	repair_cost   bigint CHECK (repair_cost IS NULL OR repair_cost BETWEEN 0 AND 999000000000),
	resolution    text CHECK (resolution IS NULL OR length(resolution) <= 1000),
	reported_by   uuid NOT NULL REFERENCES accounts(id),
	reported_at   timestamptz NOT NULL DEFAULT now(),
	resolved_by   uuid REFERENCES accounts(id),
	resolved_at   timestamptz,
	CHECK (kind <> 'accident' OR place IS NOT NULL),
	CHECK ((status = 'resolved') = (resolved_at IS NOT NULL AND repair_cost IS NOT NULL AND resolution IS NOT NULL))
);
CREATE INDEX fleet_incidents_open ON fleet_incidents (vehicle_id) WHERE status = 'open';
CREATE TABLE fleet_incident_photos (
	incident_id uuid NOT NULL REFERENCES fleet_incidents(id),
	file_id     uuid NOT NULL REFERENCES files(id),
	at          timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (incident_id, file_id)
);

CREATE FUNCTION fleet_b_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'fleet: ماكو حذف'; END IF;
	IF TG_TABLE_NAME = 'fleet_trip_ratings' THEN RAISE EXCEPTION 'fleet: تقييم المشوار مرة وحدة وما يتعدل'; END IF;
	IF TG_TABLE_NAME = 'fleet_reservations' AND OLD.status IN ('rejected','cancelled') THEN RAISE EXCEPTION 'fleet: الحجز المرفوض أو الملغي ما يتغير'; END IF;
	IF TG_TABLE_NAME = 'fleet_incidents' AND OLD.status = 'resolved' THEN RAISE EXCEPTION 'fleet: العطل المحلول ما يتغير'; END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER fleet_reservations_guard BEFORE UPDATE OR DELETE ON fleet_reservations FOR EACH ROW EXECUTE FUNCTION fleet_b_guard();
CREATE TRIGGER fleet_trip_ratings_guard BEFORE UPDATE OR DELETE ON fleet_trip_ratings FOR EACH ROW EXECUTE FUNCTION fleet_b_guard();
CREATE TRIGGER fleet_incidents_guard BEFORE UPDATE OR DELETE ON fleet_incidents FOR EACH ROW EXECUTE FUNCTION fleet_b_guard();
CREATE TRIGGER fleet_incident_photos_guard BEFORE UPDATE OR DELETE ON fleet_incident_photos FOR EACH ROW EXECUTE FUNCTION fleet_b_guard();
`})
}
