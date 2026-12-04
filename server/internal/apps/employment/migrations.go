package employment

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 71, App: "employment", Name: "employment_contracts", SQL: `
-- EMPLOYMENT.md: عقد الموظف (تاريخ البداية والنهاية، أو مفتوح) — التجديد = عقد جديد، والغلط يلغى بسبب. ماكو حذف، وماكو تداخل.
-- الراتب مو هنا (للمالك بس — payroll).
CREATE TABLE employment_contracts (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	account_id  uuid NOT NULL REFERENCES accounts(id),
	kind        text NOT NULL CHECK (kind IN ('probation','fixed','open')),
	starts_on   date NOT NULL,
	ends_on     date,
	note        text CHECK (note IS NULL OR char_length(note) <= 500),
	created_by  uuid NOT NULL REFERENCES accounts(id),
	created_at  timestamptz NOT NULL DEFAULT now(),
	voided_at   timestamptz,
	voided_by   uuid REFERENCES accounts(id),
	void_reason text,
	CHECK ((kind = 'open') = (ends_on IS NULL)),
	CHECK (ends_on IS NULL OR ends_on >= starts_on),
	CHECK ((voided_at IS NULL) = (voided_by IS NULL) AND (voided_at IS NULL) = (void_reason IS NULL)),
	CHECK (void_reason IS NULL OR char_length(btrim(void_reason)) >= 5),
	CONSTRAINT employment_no_overlap EXCLUDE USING gist (account_id WITH =, daterange(starts_on, ends_on, '[]') WITH &&) WHERE (voided_at IS NULL)
);
CREATE INDEX employment_contracts_account ON employment_contracts (account_id, starts_on);

CREATE FUNCTION employment_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'employment: ماكو حذف'; END IF;
	IF OLD.voided_at IS NOT NULL THEN RAISE EXCEPTION 'employment: العقد الملغى ما يتعدل'; END IF;
	IF (NEW.account_id, NEW.kind, NEW.starts_on, NEW.ends_on, NEW.created_by, NEW.created_at) IS DISTINCT FROM (OLD.account_id, OLD.kind, OLD.starts_on, OLD.ends_on, OLD.created_by, OLD.created_at) THEN
		RAISE EXCEPTION 'employment: العقد ما يتعدل — ألغيه بسبب وسجّل غيره';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER employment_guard BEFORE UPDATE OR DELETE ON employment_contracts FOR EACH ROW EXECUTE FUNCTION employment_guard();

-- حالة كل موظف فعّال (بلا المالك) بيوم معيّن:
-- none = ما عنده عقد · upcoming = عقده يبدي بعدين · expired = آخر عقد خلص · expiring = ينتهي خلال 30 يوم وما اكو تجديد · active
CREATE FUNCTION employment_status(d date) RETURNS TABLE (account_id uuid, contract_id uuid, kind text, starts_on date, ends_on date, next_starts date, hired_on date, status text)
LANGUAGE sql STABLE AS $$
	SELECT a.id, cur.id, cur.kind, cur.starts_on, cur.ends_on, nxt.starts_on,
		(SELECT min(c.starts_on) FROM employment_contracts c WHERE c.account_id = a.id AND c.voided_at IS NULL),
		CASE
			WHEN cur.id IS NULL AND nxt.id IS NOT NULL THEN 'upcoming'
			WHEN cur.id IS NULL AND EXISTS (SELECT 1 FROM employment_contracts c WHERE c.account_id = a.id AND c.voided_at IS NULL) THEN 'expired'
			WHEN cur.id IS NULL THEN 'none'
			WHEN cur.ends_on IS NOT NULL AND cur.ends_on <= d + 30 AND NOT EXISTS (
				SELECT 1 FROM employment_contracts c WHERE c.account_id = a.id AND c.voided_at IS NULL AND c.starts_on = cur.ends_on + 1) THEN 'expiring'
			ELSE 'active'
		END
	FROM accounts a
	LEFT JOIN LATERAL (SELECT c.id, c.kind, c.starts_on, c.ends_on FROM employment_contracts c
		WHERE c.account_id = a.id AND c.voided_at IS NULL AND c.starts_on <= d AND (c.ends_on IS NULL OR c.ends_on >= d)) cur ON true
	LEFT JOIN LATERAL (SELECT c.id, c.starts_on FROM employment_contracts c
		WHERE c.account_id = a.id AND c.voided_at IS NULL AND c.starts_on > d ORDER BY c.starts_on LIMIT 1) nxt ON true
	WHERE a.kind = 'staff' AND a.active AND NOT a.is_owner
$$;
`})
	// مراجعة 12-04: عقد خلص وتجديده يبدي بعد فجوة = «خلص» (چان «يبدي بعدين» ويختفي من المتابعة)
	db.Register(db.Migration{Version: 74, App: "employment", Name: "employment_status_gap", SQL: `
CREATE OR REPLACE FUNCTION employment_status(d date) RETURNS TABLE (account_id uuid, contract_id uuid, kind text, starts_on date, ends_on date, next_starts date, hired_on date, status text)
LANGUAGE sql STABLE AS $$
	SELECT a.id, cur.id, cur.kind, cur.starts_on, cur.ends_on, nxt.starts_on,
		(SELECT min(c.starts_on) FROM employment_contracts c WHERE c.account_id = a.id AND c.voided_at IS NULL),
		CASE
			WHEN cur.id IS NULL AND EXISTS (SELECT 1 FROM employment_contracts c WHERE c.account_id = a.id AND c.voided_at IS NULL AND c.starts_on <= d) THEN 'expired'
			WHEN cur.id IS NULL AND nxt.id IS NOT NULL THEN 'upcoming'
			WHEN cur.id IS NULL THEN 'none'
			WHEN cur.ends_on IS NOT NULL AND cur.ends_on <= d + 30 AND NOT EXISTS (
				SELECT 1 FROM employment_contracts c WHERE c.account_id = a.id AND c.voided_at IS NULL AND c.starts_on = cur.ends_on + 1) THEN 'expiring'
			ELSE 'active'
		END
	FROM accounts a
	LEFT JOIN LATERAL (SELECT c.id, c.kind, c.starts_on, c.ends_on FROM employment_contracts c
		WHERE c.account_id = a.id AND c.voided_at IS NULL AND c.starts_on <= d AND (c.ends_on IS NULL OR c.ends_on >= d)) cur ON true
	LEFT JOIN LATERAL (SELECT c.id, c.starts_on FROM employment_contracts c
		WHERE c.account_id = a.id AND c.voided_at IS NULL AND c.starts_on > d ORDER BY c.starts_on LIMIT 1) nxt ON true
	WHERE a.kind = 'staff' AND a.active AND NOT a.is_owner
$$;
`})
}
