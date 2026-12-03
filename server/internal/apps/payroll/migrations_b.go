package payroll

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 42, App: "payroll", Name: "costs_targets", SQL: `
-- ═══ ٧.٥ / ٧.١٠–٧.١٤ التكاليف والأهداف وتوزيع الفلوس — المالك بس ═══

-- إعداد واحد: نسبة ربح الشركة (٧.١٠) ونسب «توزيع الفلوس» (٧.١١)
CREATE TABLE payroll_config (
	id           boolean PRIMARY KEY DEFAULT true CHECK (id),
	margin_pct   numeric(6,2) NOT NULL DEFAULT 0 CHECK (margin_pct BETWEEN 0 AND 500),
	leader_pct   numeric(5,2) NOT NULL DEFAULT 50 CHECK (leader_pct BETWEEN 0 AND 100),
	tech_pct     numeric(5,2) NOT NULL DEFAULT 50 CHECK (tech_pct BETWEEN 0 AND 100),
	noleader_pct numeric(5,2) NOT NULL DEFAULT 30 CHECK (noleader_pct BETWEEN 0 AND 100),
	updated_by   uuid REFERENCES accounts(id),
	updated_at   timestamptz NOT NULL DEFAULT now(),
	CHECK (leader_pct + tech_pct <= 100)
);
INSERT INTO payroll_config DEFAULT VALUES;

-- ٧.١٣ تصنيف الموظف بالهدف (المالك يحدده — الافتراضي من المنصب إذا ماكو صف)
CREATE TABLE payroll_profiles (
	account_id     uuid PRIMARY KEY REFERENCES accounts(id),
	kind           text NOT NULL CHECK (kind IN ('earner','admin','booking_admin')),
	shift          text CHECK (shift IN ('morning','evening')),
	hours_per_day  numeric(4,2) NOT NULL DEFAULT 8 CHECK (hours_per_day BETWEEN 1 AND 16),
	days_per_month numeric(4,1) NOT NULL DEFAULT 26 CHECK (days_per_month BETWEEN 1 AND 31),
	daily_target   bigint CHECK (daily_target IS NULL OR daily_target > 0),
	updated_by     uuid NOT NULL REFERENCES accounts(id),
	updated_at     timestamptz NOT NULL DEFAULT now()
);

-- ٧.١٠ أيام التوقف (ما يتحاسب عليها الموظف) — ما تنحذف، تتوقف بسبب
CREATE TABLE payroll_downtime (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	start_date  date NOT NULL,
	end_date    date NOT NULL,
	reason      text NOT NULL CHECK (length(btrim(reason)) >= 3),
	created_by  uuid NOT NULL REFERENCES accounts(id),
	created_at  timestamptz NOT NULL DEFAULT now(),
	stopped_at  timestamptz,
	stopped_by  uuid REFERENCES accounts(id),
	stop_reason text,
	CHECK (end_date >= start_date AND end_date - start_date <= 366),
	CHECK ((stopped_at IS NULL) = (stop_reason IS NULL))
);

-- ٧.١٢ / ٧.١٤ المصاريف الثابتة بالشهر (إيجار، اشتراكات…): من شهر، ما تتعدل — تتوقف بآخر شهر
CREATE TABLE payroll_fixed_costs (
	id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	name_ar    text NOT NULL CHECK (length(btrim(name_ar)) BETWEEN 2 AND 80),
	amount     bigint NOT NULL CHECK (amount > 0),
	valid_from date NOT NULL CHECK (extract(day FROM valid_from) = 1),
	valid_to   date CHECK (valid_to IS NULL OR extract(day FROM valid_to + 1) = 1),
	reason     text NOT NULL CHECK (length(btrim(reason)) >= 3),
	created_by uuid NOT NULL REFERENCES accounts(id),
	created_at timestamptz NOT NULL DEFAULT now(),
	CHECK (valid_to IS NULL OR valid_to >= valid_from)
);

CREATE FUNCTION payroll_b_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'payroll: ما ينحذف — وقّفه بسبب'; END IF;
	IF TG_TABLE_NAME = 'payroll_downtime' THEN
		IF OLD.stopped_at IS NOT NULL OR to_jsonb(NEW) - 'stopped_at' - 'stopped_by' - 'stop_reason' IS DISTINCT FROM to_jsonb(OLD) - 'stopped_at' - 'stopped_by' - 'stop_reason' THEN
			RAISE EXCEPTION 'payroll: فترة التوقف ما تتعدل — وقّفها وسجل جديدة';
		END IF;
	ELSIF to_jsonb(NEW) - 'valid_to' IS DISTINCT FROM to_jsonb(OLD) - 'valid_to' OR OLD.valid_to IS NOT NULL THEN
		RAISE EXCEPTION 'payroll: المصروف الثابت ما يتعدل — وقّفه وسجل جديد';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER payroll_downtime_guard BEFORE UPDATE OR DELETE ON payroll_downtime FOR EACH ROW EXECUTE FUNCTION payroll_b_guard();
CREATE TRIGGER payroll_fixed_costs_guard BEFORE UPDATE OR DELETE ON payroll_fixed_costs FOR EACH ROW EXECUTE FUNCTION payroll_b_guard();
`})
}
