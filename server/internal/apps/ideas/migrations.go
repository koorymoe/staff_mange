package ideas

import (
	_ "alamani/internal/apps/evaluation" // الفكرة اللي تنطبق = شغل إضافي
	_ "alamani/internal/apps/org"
	"alamani/internal/platform/db"
)

// «عندي فكرة» (rules/IDEAS.md — مسودة ت٦٢ على قرار دازاي 11-21، كايزن).
func init() {
	db.Register(db.Migration{Version: 62, App: "ideas", Name: "employee_ideas", SQL: `
CREATE TABLE employee_ideas (
	id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	number       bigserial UNIQUE,
	account_id   uuid NOT NULL REFERENCES accounts(id),
	text         text NOT NULL CHECK (length(btrim(text)) BETWEEN 10 AND 3000),
	category     text NOT NULL CHECK (category IN ('time','money','quality','safety','other')),
	status       text NOT NULL DEFAULT 'new' CHECK (status IN ('new','trying','accepted','rejected')),
	reply        text CHECK (reply IS NULL OR length(reply) <= 2000),
	decided_by   uuid REFERENCES accounts(id),
	decided_at   timestamptz,
	escalated_at timestamptz,                                  -- ٢.٢ بلا رد 48 ساعة ← المالك
	created_at   timestamptz NOT NULL DEFAULT now(),
	CHECK (status <> 'rejected' OR length(btrim(reply)) >= 3),  -- ٢.١ «لا» لازم وليش
	CHECK ((status = 'new') = (decided_at IS NULL)),
	CHECK (decided_by IS NULL OR decided_by <> account_id)
);
CREATE INDEX employee_ideas_open ON employee_ideas (created_at) WHERE status = 'new';

CREATE FUNCTION ideas_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'ideas: ماكو حذف'; END IF;
	IF OLD.status IN ('accepted','rejected') AND NEW.status IS DISTINCT FROM OLD.status THEN RAISE EXCEPTION 'ideas: المحسومة ما تتغير'; END IF;
	IF (NEW.account_id, NEW.text, NEW.category, NEW.created_at) IS DISTINCT FROM (OLD.account_id, OLD.text, OLD.category, OLD.created_at) THEN
		RAISE EXCEPTION 'ideas: الفكرة ما تتعدل';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER employee_ideas_guard BEFORE UPDATE OR DELETE ON employee_ideas FOR EACH ROW EXECUTE FUNCTION ideas_guard();
`})
}
