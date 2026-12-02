package attendance

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 16, App: "attendance", Name: "schedules_holidays_checkins", SQL: `
-- ═══ جدول دوام الموظف (١.٢): ثابت (شفت + من ساعة لساعة + أيام) أو مرن. بتواريخ سريان، ما يتداخل، ما ينحذف ═══
CREATE TABLE attendance_schedules (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	account_id  uuid NOT NULL REFERENCES accounts(id),
	kind        text NOT NULL CHECK (kind IN ('fixed','flexible')),
	shift       text CHECK (shift IN ('morning','evening')),
	start_min   smallint CHECK (start_min BETWEEN 0 AND 1439),
	end_min     smallint CHECK (end_min BETWEEN 1 AND 1440),
	days        smallint NOT NULL DEFAULT 127 CHECK (days BETWEEN 1 AND 127),
	valid_from  date NOT NULL,
	valid_to    date,
	reason      text NOT NULL CHECK (length(btrim(reason)) >= 3),
	created_by  uuid REFERENCES accounts(id),
	created_at  timestamptz NOT NULL DEFAULT now(),
	CHECK (valid_to IS NULL OR valid_to >= valid_from),
	CHECK ((kind = 'fixed') = (shift IS NOT NULL AND start_min IS NOT NULL AND end_min IS NOT NULL)),
	CHECK (kind = 'fixed' OR (shift IS NULL AND start_min IS NULL AND end_min IS NULL)),
	CHECK (start_min IS NULL OR start_min <> end_min),
	CONSTRAINT attendance_schedule_no_overlap EXCLUDE USING gist (account_id WITH =, daterange(valid_from, valid_to, '[]') WITH &&)
);
-- الجدول للموظف بس، وما ينحذف، والتغيير الوحيد: يتسكّر (valid_to) لما ينحط جدول بعده
CREATE FUNCTION attendance_schedule_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'attendance: ماكو حذف للجدول — حط جدول جديد من تاريخ'; END IF;
	IF TG_OP = 'INSERT' THEN
		IF NOT EXISTS (SELECT 1 FROM accounts WHERE id = NEW.account_id AND kind = 'staff') THEN
			RAISE EXCEPTION 'attendance: الجدول للموظفين بس';
		END IF;
		RETURN NEW;
	END IF;
	IF (NEW.account_id, NEW.kind, NEW.shift, NEW.start_min, NEW.end_min, NEW.days, NEW.valid_from, NEW.reason, NEW.created_by, NEW.created_at)
		IS DISTINCT FROM (OLD.account_id, OLD.kind, OLD.shift, OLD.start_min, OLD.end_min, OLD.days, OLD.valid_from, OLD.reason, OLD.created_by, OLD.created_at) THEN
		RAISE EXCEPTION 'attendance: الجدول ما يتعدل — حط جدول جديد من تاريخ';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER attendance_schedule_guard BEFORE INSERT OR UPDATE OR DELETE ON attendance_schedules FOR EACH ROW EXECUTE FUNCTION attendance_schedule_guard();

-- ═══ العطل الرسمية (١.٥): يحددها المالك ═══
CREATE TABLE attendance_holidays (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	day         date NOT NULL,
	name_ar     text NOT NULL CHECK (length(btrim(name_ar)) BETWEEN 2 AND 80),
	active      boolean NOT NULL DEFAULT true,
	created_by  uuid REFERENCES accounts(id),
	created_at  timestamptz NOT NULL DEFAULT now(),
	deactivated_at timestamptz,
	deactivated_by uuid REFERENCES accounts(id),
	reason      text,
	CHECK (active OR (deactivated_at IS NOT NULL AND length(btrim(reason)) >= 3))
);
CREATE UNIQUE INDEX attendance_holiday_once ON attendance_holidays (day) WHERE active;

-- ═══ شبكة الشركة (٢.١): الحضور بالمكتب من هالعناوين ═══
CREATE TABLE attendance_networks (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	cidr        cidr NOT NULL,
	label       text NOT NULL CHECK (length(btrim(label)) BETWEEN 2 AND 80),
	active      boolean NOT NULL DEFAULT true,
	created_by  uuid REFERENCES accounts(id),
	created_at  timestamptz NOT NULL DEFAULT now(),
	deactivated_at timestamptz,
	deactivated_by uuid REFERENCES accounts(id),
	reason      text,
	CHECK (active OR (deactivated_at IS NOT NULL AND length(btrim(reason)) >= 3))
);
CREATE UNIQUE INDEX attendance_network_once ON attendance_networks (cidr) WHERE active;

-- العطلة والشبكة: ماكو حذف، والتغيير الوحيد الإيقاف (بسبب) — مرة وحدة
CREATE FUNCTION attendance_stop_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'attendance: ماكو حذف — أوقفه بسبب'; END IF;
	IF NOT OLD.active THEN RAISE EXCEPTION 'attendance: الموقوف يبقى موقوف — ضيف جديد'; END IF;
	IF NEW.active OR to_jsonb(NEW) - 'active' - 'deactivated_at' - 'deactivated_by' - 'reason' IS DISTINCT FROM to_jsonb(OLD) - 'active' - 'deactivated_at' - 'deactivated_by' - 'reason' THEN
		RAISE EXCEPTION 'attendance: ما يتعدل — أوقفه بسبب وضيف جديد';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER attendance_holidays_guard BEFORE UPDATE OR DELETE ON attendance_holidays FOR EACH ROW EXECUTE FUNCTION attendance_stop_only();
CREATE TRIGGER attendance_networks_guard BEFORE UPDATE OR DELETE ON attendance_networks FOR EACH ROW EXECUTE FUNCTION attendance_stop_only();

-- ═══ الحضور: أول تسجيل باليوم بس (٢.١)، ويُضاف بس ═══
-- network = من شبكة الشركة · field = أول شغلة بيومه (٢.٥، يسجلها تطبيق الشغل)
CREATE TABLE attendance_checkins (
	id          bigserial PRIMARY KEY,
	account_id  uuid NOT NULL REFERENCES accounts(id),
	day         date NOT NULL,
	at          timestamptz NOT NULL,
	source      text NOT NULL CHECK (source IN ('network','field')),
	ip          text,
	ref         text CHECK (ref IS NULL OR length(ref) <= 120),
	created_at  timestamptz NOT NULL DEFAULT now(),
	UNIQUE (account_id, day),
	CHECK ((source = 'network') = (ip IS NOT NULL))
);
CREATE FUNCTION attendance_checkins_append_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'attendance: الحضور ينضاف بس'; END $$;
CREATE TRIGGER attendance_checkins_append_only BEFORE UPDATE OR DELETE ON attendance_checkins FOR EACH ROW EXECUTE FUNCTION attendance_checkins_append_only();
`})
}
