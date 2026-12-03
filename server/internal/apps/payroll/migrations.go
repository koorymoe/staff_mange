package payroll

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 41, App: "payroll", Name: "salaries_advances_runs", SQL: `
-- ═══ ٧ الرواتب — جداول منفصلة عن الأموال (٠.١)، والمالك بس يكتب ═══

-- ٧.٢ الراتب الثابت: من شهر، ما يتداخل، ما يتعدل (راتب جديد من شهر)
CREATE TABLE payroll_salaries (
	id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	account_id uuid NOT NULL REFERENCES accounts(id),
	amount     bigint NOT NULL CHECK (amount > 0),
	valid_from date NOT NULL CHECK (extract(day FROM valid_from) = 1),
	valid_to   date,
	reason     text NOT NULL CHECK (length(btrim(reason)) >= 3),
	created_by uuid NOT NULL REFERENCES accounts(id),
	created_at timestamptz NOT NULL DEFAULT now(),
	CHECK (valid_to IS NULL OR valid_to >= valid_from),
	CONSTRAINT payroll_salary_no_overlap EXCLUDE USING gist (account_id WITH =, daterange(valid_from, valid_to, '[]') WITH &&)
);

-- ٧.٤ / ٧.٨ السلف: طلب ← موافقة المالك (أو رفض) ← أقساط بالكشف ← مسددة. سلفة مفتوحة وحدة
CREATE TABLE payroll_advances (
	id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	account_id   uuid NOT NULL REFERENCES accounts(id),
	amount       bigint NOT NULL CHECK (amount > 0),
	installments smallint NOT NULL CHECK (installments BETWEEN 1 AND 12),
	installment  bigint NOT NULL CHECK (installment > 0),
	note         text CHECK (note IS NULL OR length(note) <= 500),
	status       text NOT NULL DEFAULT 'requested' CHECK (status IN ('requested','active','rejected','withdrawn','settled')),
	start_month  date CHECK (start_month IS NULL OR extract(day FROM start_month) = 1),
	reason       text,
	decided_by   uuid REFERENCES accounts(id),
	decided_at   timestamptz,
	created_at   timestamptz NOT NULL DEFAULT now(),
	CHECK (installment * installments >= amount),
	CHECK ((status IN ('active','settled')) = (start_month IS NOT NULL)),
	CHECK ((status IN ('requested','withdrawn')) = (decided_at IS NULL)),
	CHECK (status <> 'rejected' OR length(btrim(reason)) >= 3),
	CHECK (decided_by IS NULL OR decided_by <> account_id)
);
CREATE UNIQUE INDEX payroll_one_open_advance ON payroll_advances (account_id) WHERE status IN ('requested','active');

-- ٧.٣ الكشف الشهري: مسودة ← مقفول. واحد لكل شهر
CREATE TABLE payroll_runs (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	month       date NOT NULL UNIQUE CHECK (extract(day FROM month) = 1),
	status      text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','locked')),
	computed_at timestamptz NOT NULL DEFAULT now(),
	created_by  uuid REFERENCES accounts(id),
	created_at  timestamptz NOT NULL DEFAULT now(),
	locked_by   uuid REFERENCES accounts(id),
	locked_at   timestamptz,
	CHECK ((status = 'locked') = (locked_at IS NOT NULL AND locked_by IS NOT NULL))
);

CREATE TABLE payroll_slips (
	id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	run_id       uuid NOT NULL REFERENCES payroll_runs(id),
	account_id   uuid NOT NULL REFERENCES accounts(id),
	salary       bigint NOT NULL CHECK (salary >= 0),
	unpaid_days  numeric(6,2) NOT NULL DEFAULT 0 CHECK (unpaid_days >= 0),
	unpaid       bigint NOT NULL DEFAULT 0 CHECK (unpaid >= 0 AND unpaid <= salary),
	remote_hours numeric(7,2) NOT NULL DEFAULT 0 CHECK (remote_hours >= 0),
	remote_rate  bigint NOT NULL DEFAULT 0 CHECK (remote_rate >= 0),
	remote       bigint NOT NULL DEFAULT 0 CHECK (remote >= 0),
	additions    bigint NOT NULL DEFAULT 0,
	advance_id   uuid REFERENCES payroll_advances(id),
	advance      bigint NOT NULL DEFAULT 0 CHECK (advance >= 0),
	net          bigint NOT NULL,
	UNIQUE (run_id, account_id),
	CHECK ((advance > 0) <= (advance_id IS NOT NULL)),
	CHECK (net = salary - unpaid + remote + additions - advance)
);

-- ٧.٣ الإضافات اليدوية بسبب (مكافأة، إضافي ٧.٩، ساعات بيت فوگ الخطة ٧.٦) والتصحيح بعد القفل (بالشهر الجاي).
-- ماكو غرامات: السالب بس «تصحيح» لشهر مقفول قبله.
CREATE TABLE payroll_adjustments (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	account_id  uuid NOT NULL REFERENCES accounts(id),
	month       date NOT NULL CHECK (extract(day FROM month) = 1),
	kind        text NOT NULL CHECK (kind IN ('bonus','overtime','remote_extra','correction')),
	amount      bigint NOT NULL CHECK (amount <> 0),
	ref_month   date CHECK (ref_month IS NULL OR extract(day FROM ref_month) = 1),
	reason      text NOT NULL CHECK (length(btrim(reason)) >= 3),
	created_by  uuid NOT NULL REFERENCES accounts(id),
	created_at  timestamptz NOT NULL DEFAULT now(),
	voided_at   timestamptz,
	voided_by   uuid REFERENCES accounts(id),
	void_reason text,
	CHECK (kind = 'correction' OR amount > 0),
	CHECK ((kind = 'correction') = (ref_month IS NOT NULL)),
	CHECK (ref_month IS NULL OR ref_month < month),
	CHECK ((voided_at IS NULL) = (void_reason IS NULL)),
	CHECK (void_reason IS NULL OR length(btrim(void_reason)) >= 3)
);
CREATE INDEX payroll_adjustments_month ON payroll_adjustments (month, account_id);

CREATE FUNCTION payroll_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE m date; r uuid;
BEGIN
	IF TG_TABLE_NAME = 'payroll_salaries' THEN
		IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'payroll: الراتب ما ينحذف — حط راتب جديد من شهر'; END IF;
		IF to_jsonb(NEW) - 'valid_to' IS DISTINCT FROM to_jsonb(OLD) - 'valid_to' THEN RAISE EXCEPTION 'payroll: الراتب ما يتعدل — حط راتب جديد من شهر'; END IF;
		RETURN NEW;
	END IF;
	IF TG_TABLE_NAME = 'payroll_advances' THEN
		IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'payroll: السلفة ما تنحذف'; END IF;
		IF (NEW.account_id, NEW.amount, NEW.note, NEW.created_at) IS DISTINCT FROM (OLD.account_id, OLD.amount, OLD.note, OLD.created_at) THEN
			RAISE EXCEPTION 'payroll: السلفة ما تتعدل';
		END IF;
		IF OLD.status IN ('rejected','withdrawn','settled') THEN RAISE EXCEPTION 'payroll: السلفة مسكّرة'; END IF;
		IF OLD.status = 'active' AND (NEW.status <> 'settled' OR (NEW.installments, NEW.installment, NEW.start_month) IS DISTINCT FROM (OLD.installments, OLD.installment, OLD.start_month)) THEN
			RAISE EXCEPTION 'payroll: السلفة الفعّالة بس تتسدد';
		END IF;
		RETURN NEW;
	END IF;
	IF TG_TABLE_NAME = 'payroll_runs' THEN
		IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'payroll: الكشف ما ينحذف'; END IF;
		IF OLD.status = 'locked' THEN RAISE EXCEPTION 'payroll: الكشف مقفول — التصحيح بكشف الشهر الجاي'; END IF;
		IF NEW.month <> OLD.month THEN RAISE EXCEPTION 'payroll: شهر الكشف ما يتغير'; END IF;
		RETURN NEW;
	END IF;
	IF TG_TABLE_NAME = 'payroll_slips' THEN
		r := CASE WHEN TG_OP = 'INSERT' THEN NEW.run_id ELSE OLD.run_id END;
		IF EXISTS (SELECT 1 FROM payroll_runs WHERE id = r AND status = 'locked') THEN
			RAISE EXCEPTION 'payroll: الكشف مقفول — التصحيح بكشف الشهر الجاي';
		END IF;
		IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
		RETURN NEW;
	END IF;
	-- payroll_adjustments
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'payroll: الإضافة ما تنحذف — تتلغى بسبب'; END IF;
	m := NEW.month;
	IF EXISTS (SELECT 1 FROM payroll_runs WHERE month = m AND status = 'locked') THEN
		RAISE EXCEPTION 'payroll: كشف هالشهر مقفول — التصحيح بكشف الشهر الجاي';
	END IF;
	IF NEW.ref_month IS NOT NULL AND NOT EXISTS (SELECT 1 FROM payroll_runs WHERE month = NEW.ref_month AND status = 'locked') THEN
		RAISE EXCEPTION 'payroll: التصحيح لشهر كشفه مقفول بس';
	END IF;
	IF TG_OP = 'UPDATE' AND (OLD.voided_at IS NOT NULL OR to_jsonb(NEW) - 'voided_at' - 'voided_by' - 'void_reason' IS DISTINCT FROM to_jsonb(OLD) - 'voided_at' - 'voided_by' - 'void_reason') THEN
		RAISE EXCEPTION 'payroll: الإضافة ما تتعدل — تتلغى بسبب';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER payroll_salaries_guard BEFORE UPDATE OR DELETE ON payroll_salaries FOR EACH ROW EXECUTE FUNCTION payroll_guard();
CREATE TRIGGER payroll_advances_guard BEFORE UPDATE OR DELETE ON payroll_advances FOR EACH ROW EXECUTE FUNCTION payroll_guard();
CREATE TRIGGER payroll_runs_guard BEFORE UPDATE OR DELETE ON payroll_runs FOR EACH ROW EXECUTE FUNCTION payroll_guard();
CREATE TRIGGER payroll_slips_guard BEFORE INSERT OR UPDATE OR DELETE ON payroll_slips FOR EACH ROW EXECUTE FUNCTION payroll_guard();
CREATE TRIGGER payroll_adjustments_guard BEFORE INSERT OR UPDATE OR DELETE ON payroll_adjustments FOR EACH ROW EXECUTE FUNCTION payroll_guard();
`})
}
