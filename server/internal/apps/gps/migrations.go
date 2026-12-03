package gps

import "alamani/internal/platform/db"

// قواعد الـGPS (`docs/rules/GPS.md` — مسودة، القرارات المفوّضة ت٣٣ بـDELEGATED.md).
func init() {
	db.Register(db.Migration{Version: 48, App: "gps", Name: "gps_subscriptions", SQL: `
-- ═══ ٣.١ سعر كل نوع اشتراك بتاريخ سريان — الجديد يسكّر القديم، وما يتعدل ═══
CREATE TABLE gps_prices (
	id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	plan       text NOT NULL CHECK (plan IN ('m3','m6','y1')),
	amount     bigint NOT NULL CHECK (amount > 0),
	valid_from date NOT NULL,
	valid_to   date,
	reason     text NOT NULL CHECK (length(btrim(reason)) >= 3),
	created_by uuid NOT NULL REFERENCES accounts(id),
	created_at timestamptz NOT NULL DEFAULT now(),
	CHECK (valid_to IS NULL OR valid_to >= valid_from)
);
CREATE UNIQUE INDEX gps_prices_open ON gps_prices (plan) WHERE valid_to IS NULL;

-- ═══ ٤.٣ الشريحة: متوفرة ← مستعملة ← تحتاج حرق ← محروقة (أو ترجع متوفرة) ═══
CREATE TABLE gps_sims (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	number      text NOT NULL UNIQUE CHECK (number ~ '^07[0-9]{9}$'),
	iccid       text CHECK (iccid IS NULL OR iccid ~ '^[0-9]{10,22}$'),
	operator    text NOT NULL CHECK (operator IN ('zain','asiacell','korek','other')),
	status      text NOT NULL DEFAULT 'available' CHECK (status IN ('available','in_use','needs_burn','burned')),
	assigned_at timestamptz,
	released_at timestamptz,
	burned_at   timestamptz,
	created_by  uuid NOT NULL REFERENCES accounts(id),
	created_at  timestamptz NOT NULL DEFAULT now(),
	CHECK (status <> 'burned' OR burned_at IS NOT NULL)
);

CREATE SEQUENCE gps_device_code_seq;

-- ═══ ٢ الجهاز والاشتراك: الطلب باسم اللي سجّله، ومسؤول الـGPS يكمّل فحص ← تفعيل ← تسليم ═══
CREATE TABLE gps_devices (
	id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code          text NOT NULL UNIQUE DEFAULT ('GPS-' || lpad(nextval('gps_device_code_seq')::text, 5, '0')),
	customer_id   uuid NOT NULL REFERENCES customers(id), -- ١.١ نفس الزبائن
	booking_id    uuid REFERENCES bookings(id),           -- حجز التنصيب (اختياري)
	kind          text NOT NULL CHECK (kind IN ('device_sim','device_only')),
	plan          text NOT NULL CHECK (plan IN ('m3','m6','y1')),
	sold_by       uuid NOT NULL REFERENCES accounts(id),  -- ٢.١ باسمه هو
	note          text CHECK (note IS NULL OR length(note) <= 1000),
	status        text NOT NULL DEFAULT 'new' CHECK (status IN ('new','checked','activated','delivered','cancelled')),
	device_no     text CHECK (device_no IS NULL OR length(btrim(device_no)) BETWEEN 3 AND 40),
	sim_id        uuid REFERENCES gps_sims(id),
	sub_start     date,
	sub_end       date,
	handled_by    uuid REFERENCES accounts(id),
	cancel_reason text,
	created_at    timestamptz NOT NULL DEFAULT now(),
	updated_at    timestamptz NOT NULL DEFAULT now(),
	CHECK (status IN ('new','checked','cancelled') OR device_no IS NOT NULL),
	CHECK (kind = 'device_only' OR status IN ('new','checked','cancelled') OR sim_id IS NOT NULL),
	CHECK ((status = 'delivered') = (sub_start IS NOT NULL AND sub_end IS NOT NULL AND sub_end > sub_start) OR status = 'cancelled'),
	CHECK (status <> 'cancelled' OR length(btrim(cancel_reason)) >= 3)
);
CREATE UNIQUE INDEX gps_devices_no_once ON gps_devices (lower(btrim(device_no))) WHERE device_no IS NOT NULL AND status <> 'cancelled';
CREATE UNIQUE INDEX gps_devices_sim_once ON gps_devices (sim_id) WHERE sim_id IS NOT NULL AND status <> 'cancelled'; -- ٢.٣
CREATE INDEX gps_devices_end ON gps_devices (sub_end) WHERE status = 'delivered';

-- ═══ ٣.٢ التجديد: طلب ← موافقة مسؤول الـGPS (السيرفر يمدد ويثبّت السعر) ═══
CREATE TABLE gps_renewals (
	id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	device_id    uuid NOT NULL REFERENCES gps_devices(id),
	plan         text NOT NULL CHECK (plan IN ('m3','m6','y1')),
	requested_by uuid NOT NULL REFERENCES accounts(id),
	note         text CHECK (note IS NULL OR length(note) <= 1000),
	status       text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected')),
	price        bigint CHECK (price IS NULL OR price > 0), -- ٣.٣ ينثبت وقت الموافقة
	new_end      date,
	decided_by   uuid REFERENCES accounts(id),
	decided_at   timestamptz,
	reason       text,
	created_at   timestamptz NOT NULL DEFAULT now(),
	CHECK ((status = 'approved') = (price IS NOT NULL AND new_end IS NOT NULL)),
	CHECK ((status = 'pending') = (decided_at IS NULL)),
	CHECK (status <> 'rejected' OR length(btrim(reason)) >= 3)
);
CREATE UNIQUE INDEX gps_renewals_one_open ON gps_renewals (device_id) WHERE status = 'pending';

-- ═══ ٤.١ اتصالات متابعة المنتهي (تنضاف بس) ═══
CREATE TABLE gps_followups (
	id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	device_id  uuid NOT NULL REFERENCES gps_devices(id),
	outcome    text NOT NULL CHECK (outcome IN ('will_renew','will_move','refused','no_answer')),
	note       text CHECK (note IS NULL OR length(note) <= 1000),
	sub_end    date NOT NULL, -- الاشتراك اللي انتهى وقت الاتصال (التجديد يبدي دورة جديدة)
	by_id      uuid NOT NULL REFERENCES accounts(id),
	at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX gps_followups_device ON gps_followups (device_id, at DESC);

-- ═══ ٥.١ الصيانة ═══
CREATE TABLE gps_maintenance (
	id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	device_id    uuid NOT NULL REFERENCES gps_devices(id),
	description  text NOT NULL CHECK (length(btrim(description)) BETWEEN 5 AND 2000),
	status       text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','in_progress','done')),
	note         text CHECK (note IS NULL OR length(note) <= 1000),
	requested_by uuid NOT NULL REFERENCES accounts(id),
	handled_by   uuid REFERENCES accounts(id),
	created_at   timestamptz NOT NULL DEFAULT now(),
	done_at      timestamptz,
	CHECK ((status = 'done') = (done_at IS NOT NULL))
);

-- ماكو حذف بأي جدول · السعر يتسكّر بس · الاتصال ما يتعدل · المسلّم ما يرجع ورا · المحروقة ما ترجع
CREATE FUNCTION gps_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'gps: ماكو حذف'; END IF;
	IF TG_TABLE_NAME = 'gps_followups' THEN RAISE EXCEPTION 'gps: الاتصال ما يتعدل'; END IF;
	IF TG_TABLE_NAME = 'gps_prices' THEN
		IF OLD.valid_to IS NOT NULL OR to_jsonb(NEW) - 'valid_to' IS DISTINCT FROM to_jsonb(OLD) - 'valid_to' THEN
			RAISE EXCEPTION 'gps: السعر ما يتعدل — حط سعر جديد من تاريخ';
		END IF;
	ELSIF TG_TABLE_NAME = 'gps_sims' THEN
		IF OLD.status = 'burned' THEN RAISE EXCEPTION 'gps: الشريحة المحروقة ما ترجع'; END IF;
		IF NEW.number <> OLD.number THEN RAISE EXCEPTION 'gps: رقم الشريحة ما يتغير'; END IF;
	ELSIF TG_TABLE_NAME = 'gps_devices' THEN
		IF OLD.status = 'cancelled' THEN RAISE EXCEPTION 'gps: الطلب الملغي ما يتغير'; END IF;
		IF OLD.status = 'delivered' AND NEW.status <> 'delivered' THEN RAISE EXCEPTION 'gps: المسلّم ما يرجع ورا'; END IF;
		IF (NEW.customer_id, NEW.sold_by, NEW.kind, NEW.created_at) IS DISTINCT FROM (OLD.customer_id, OLD.sold_by, OLD.kind, OLD.created_at) THEN
			RAISE EXCEPTION 'gps: الزبون والبايع ونوع الشراء ثابتين';
		END IF;
	ELSIF TG_TABLE_NAME = 'gps_renewals' THEN
		IF OLD.status <> 'pending' THEN RAISE EXCEPTION 'gps: التجديد المحسوم ما يتغير'; END IF;
	ELSIF TG_TABLE_NAME = 'gps_maintenance' THEN
		IF OLD.status = 'done' THEN RAISE EXCEPTION 'gps: الصيانة المنجزة ما تتغير'; END IF;
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER gps_prices_guard BEFORE UPDATE OR DELETE ON gps_prices FOR EACH ROW EXECUTE FUNCTION gps_guard();
CREATE TRIGGER gps_sims_guard BEFORE UPDATE OR DELETE ON gps_sims FOR EACH ROW EXECUTE FUNCTION gps_guard();
CREATE TRIGGER gps_devices_guard BEFORE UPDATE OR DELETE ON gps_devices FOR EACH ROW EXECUTE FUNCTION gps_guard();
CREATE TRIGGER gps_renewals_guard BEFORE UPDATE OR DELETE ON gps_renewals FOR EACH ROW EXECUTE FUNCTION gps_guard();
CREATE TRIGGER gps_followups_guard BEFORE UPDATE OR DELETE ON gps_followups FOR EACH ROW EXECUTE FUNCTION gps_guard();
CREATE TRIGGER gps_maintenance_guard BEFORE UPDATE OR DELETE ON gps_maintenance FOR EACH ROW EXECUTE FUNCTION gps_guard();
`})
}
