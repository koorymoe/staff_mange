package evaluation

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 45, App: "evaluation", Name: "months_objections", SQL: `
-- ═══ قواعد التقييم ٠.٦ — الشهر: اعتراض 3 أيام ← قفل (ت٢٤ ت٢٥) ═══
CREATE TABLE eval_months (
	month      date PRIMARY KEY CHECK (extract(day FROM month) = 1),
	status     text NOT NULL DEFAULT 'objections' CHECK (status IN ('objections','locked')),
	deadline   timestamptz NOT NULL,
	opened_at  timestamptz NOT NULL DEFAULT now(),
	locked_at  timestamptz,
	CHECK ((status = 'locked') = (locked_at IS NOT NULL))
);

-- المقفول: الحسبة كاملة تتخزن وما تتغير
CREATE TABLE eval_snapshots (
	month      date NOT NULL REFERENCES eval_months(month),
	account_id uuid NOT NULL REFERENCES accounts(id),
	result     jsonb NOT NULL,
	final      numeric(5,1),
	PRIMARY KEY (month, account_id)
);

CREATE TABLE eval_objections (
	id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	month      date NOT NULL REFERENCES eval_months(month),
	account_id uuid NOT NULL REFERENCES accounts(id),
	item       text NOT NULL CHECK (item ~ '^[a-z][a-z_]{1,30}$'),
	reason     text NOT NULL CHECK (length(btrim(reason)) BETWEEN 3 AND 1000),
	status     text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','accepted','rejected')),
	decided_by uuid REFERENCES accounts(id),
	decided_at timestamptz,
	note       text,
	created_at timestamptz NOT NULL DEFAULT now(),
	UNIQUE (month, account_id, item),
	CHECK ((status = 'pending') = (decided_at IS NULL)),
	CHECK (decided_by IS NULL OR decided_by <> account_id),
	CHECK (status <> 'rejected' OR length(btrim(note)) >= 3)
);

CREATE FUNCTION eval_month_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE st text;
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'evaluation: ماكو حذف'; END IF;
	IF TG_TABLE_NAME = 'eval_months' THEN
		IF OLD.status = 'locked' THEN RAISE EXCEPTION 'evaluation: الشهر مقفول'; END IF;
		RETURN NEW;
	END IF;
	SELECT status INTO st FROM eval_months WHERE month = CASE WHEN TG_OP = 'INSERT' THEN NEW.month ELSE OLD.month END;
	IF TG_TABLE_NAME = 'eval_snapshots' THEN
		IF TG_OP = 'UPDATE' OR st = 'locked' THEN RAISE EXCEPTION 'evaluation: الشهر مقفول'; END IF;
		RETURN NEW;
	END IF;
	-- eval_objections
	IF st = 'locked' THEN RAISE EXCEPTION 'evaluation: الشهر مقفول — ماكو اعتراض'; END IF;
	IF TG_OP = 'UPDATE' AND OLD.status <> 'pending' THEN RAISE EXCEPTION 'evaluation: الاعتراض انحسم'; END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER eval_months_guard BEFORE UPDATE OR DELETE ON eval_months FOR EACH ROW EXECUTE FUNCTION eval_month_guard();
CREATE TRIGGER eval_snapshots_guard BEFORE INSERT OR UPDATE OR DELETE ON eval_snapshots FOR EACH ROW EXECUTE FUNCTION eval_month_guard();
CREATE TRIGGER eval_objections_guard BEFORE INSERT OR UPDATE OR DELETE ON eval_objections FOR EACH ROW EXECUTE FUNCTION eval_month_guard();
`})
}
