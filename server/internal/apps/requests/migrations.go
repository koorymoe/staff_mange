package requests

import "alamani/internal/platform/db"

// «رفع طلب للمدير» (rules/REQUESTS.md — مسودة ت٥٨؛ القديم: ManagerRequest، طلب الوكيل اللي وافق عليه المالك 11-04 و11-10).
func init() {
	db.Register(db.Migration{Version: 59, App: "requests", Name: "manager_requests", SQL: `
CREATE SEQUENCE manager_request_seq;
CREATE TABLE manager_requests (
	id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	number       integer NOT NULL UNIQUE DEFAULT nextval('manager_request_seq'),
	requester_id uuid NOT NULL REFERENCES accounts(id),
	title        text NOT NULL CHECK (length(btrim(title)) BETWEEN 3 AND 200),
	details      text CHECK (details IS NULL OR length(details) <= 4000),
	priority     text NOT NULL DEFAULT 'normal' CHECK (priority IN ('normal','high','urgent')),
	status       text NOT NULL DEFAULT 'open' CHECK (status IN ('open','done','rejected','withdrawn')),
	reply        text CHECK (reply IS NULL OR length(reply) <= 2000),
	handled_by   uuid REFERENCES accounts(id),
	handled_at   timestamptz,
	reminded_at  timestamptz,
	created_at   timestamptz NOT NULL DEFAULT now(),
	CHECK ((status = 'open') = (handled_at IS NULL)),
	CHECK (status <> 'rejected' OR length(btrim(reply)) >= 3)
);
CREATE INDEX manager_requests_open ON manager_requests (created_at) WHERE status = 'open';
CREATE INDEX manager_requests_requester ON manager_requests (requester_id, created_at DESC);
CREATE FUNCTION manager_requests_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'requests: ماكو حذف — اسحبه'; END IF;
	IF OLD.status <> 'open' THEN RAISE EXCEPTION 'requests: الطلب المحسوم ما يتغير'; END IF;
	IF (NEW.number, NEW.requester_id, NEW.title, NEW.details, NEW.priority, NEW.created_at) IS DISTINCT FROM (OLD.number, OLD.requester_id, OLD.title, OLD.details, OLD.priority, OLD.created_at) THEN
		RAISE EXCEPTION 'requests: الطلب ما يتعدل — اسحبه وارفع غيره';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER manager_requests_guard BEFORE UPDATE OR DELETE ON manager_requests FOR EACH ROW EXECUTE FUNCTION manager_requests_guard();
`})
}
