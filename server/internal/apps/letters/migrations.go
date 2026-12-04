package letters

import (
	_ "alamani/internal/apps/org"
	"alamani/internal/platform/db"
)

// الكتب الرسمية (rules/LETTERS.md — مسودة ت٦٣ على القديم EmployeeLetter).
func init() {
	db.Register(db.Migration{Version: 63, App: "letters", Name: "employee_letters", SQL: `
CREATE SEQUENCE employee_letter_seq;
CREATE TABLE employee_letters (
	id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code          text NOT NULL UNIQUE DEFAULT ('KT-' || lpad(nextval('employee_letter_seq')::text, 5, '0')),
	account_id    uuid NOT NULL REFERENCES accounts(id),
	addressed_to  text NOT NULL CHECK (length(btrim(addressed_to)) BETWEEN 3 AND 100),
	subject       text NOT NULL CHECK (length(btrim(subject)) BETWEEN 3 AND 200),
	body          text NOT NULL CHECK (length(btrim(body)) BETWEEN 10 AND 5000),
	job_title     text,                                        -- ١.٣ المنصب يوم التقديم (للترويسة)
	status        text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected','withdrawn')),
	decision_note text CHECK (decision_note IS NULL OR length(decision_note) <= 2000),
	decided_by    uuid REFERENCES accounts(id),
	decided_at    timestamptz,
	created_at    timestamptz NOT NULL DEFAULT now(),
	CHECK (status <> 'rejected' OR length(btrim(decision_note)) >= 5),   -- ٢.١ الرفض بسبب
	CHECK ((status = 'pending') = (decided_at IS NULL)),
	CHECK (decided_by IS NULL OR status = 'withdrawn' OR decided_by <> account_id)
);
CREATE INDEX employee_letters_pending ON employee_letters (created_at) WHERE status = 'pending';

CREATE FUNCTION letters_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'letters: ماكو حذف'; END IF;
	IF OLD.status <> 'pending' THEN RAISE EXCEPTION 'letters: المحسوم ما يتغير'; END IF;
	IF (NEW.code, NEW.account_id, NEW.addressed_to, NEW.subject, NEW.body, NEW.job_title, NEW.created_at) IS DISTINCT FROM
	   (OLD.code, OLD.account_id, OLD.addressed_to, OLD.subject, OLD.body, OLD.job_title, OLD.created_at) THEN
		RAISE EXCEPTION 'letters: الكتاب ما يتعدل — اسحبه وقدّم غيره';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER employee_letters_guard BEFORE UPDATE OR DELETE ON employee_letters FOR EACH ROW EXECUTE FUNCTION letters_guard();
`})
}
