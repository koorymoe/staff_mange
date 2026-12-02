package workflow

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 12, App: "workflow", Name: "approvals", SQL: `
-- ═══ طلب موافقة: تطبيق يفتحه على سجل عنده (subject)، ويمشي بسلسلة المناصب ═══
CREATE TABLE workflow_requests (
	id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	flow          text NOT NULL CHECK (flow ~ '^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$'),
	subject_type  text NOT NULL CHECK (subject_type ~ '^[a-z][a-z0-9_]{1,40}$'),
	subject_id    text NOT NULL CHECK (length(subject_id) BETWEEN 1 AND 80),
	unit_id       uuid NOT NULL REFERENCES org_units(id),
	title         text NOT NULL CHECK (length(btrim(title)) BETWEEN 2 AND 160),
	link          text CHECK (link IS NULL OR (link ~ '^/' AND length(link) <= 300)),
	amount        bigint CHECK (amount IS NULL OR amount >= 0),
	requested_by  uuid NOT NULL REFERENCES accounts(id),
	status        text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected','withdrawn')),
	step_no       integer NOT NULL DEFAULT 1 CHECK (step_no >= 1),
	step_position uuid REFERENCES org_positions(id), -- NULL = عند المالك
	created_at    timestamptz NOT NULL DEFAULT now(),
	decided_at    timestamptz,
	decided_by    uuid REFERENCES accounts(id),
	CHECK ((status = 'pending') = (decided_at IS NULL)),
	CHECK (status IN ('pending','withdrawn') OR decided_by IS NOT NULL)
);
-- طلب مفتوح واحد لنفس السجل بنفس المسار
CREATE UNIQUE INDEX workflow_one_open ON workflow_requests (flow, subject_type, subject_id) WHERE status = 'pending';
CREATE INDEX workflow_pending_step ON workflow_requests (step_position) WHERE status = 'pending';
CREATE INDEX workflow_by_requester ON workflow_requests (requested_by, created_at DESC);
CREATE INDEX workflow_by_unit ON workflow_requests (unit_id, created_at DESC);

-- ماكو حذف. الطلب المسكّر ما يتغير، والمفتوح يتغير بس بخطوته وحالته.
CREATE FUNCTION workflow_requests_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'workflow: ماكو حذف للطلب — اسحبه أو ارفضه'; END IF;
	IF OLD.status <> 'pending' THEN RAISE EXCEPTION 'workflow: الطلب مسكّر وما يتغير'; END IF;
	IF (NEW.flow, NEW.subject_type, NEW.subject_id, NEW.unit_id, NEW.title, NEW.link, NEW.amount, NEW.requested_by, NEW.created_at)
		IS DISTINCT FROM (OLD.flow, OLD.subject_type, OLD.subject_id, OLD.unit_id, OLD.title, OLD.link, OLD.amount, OLD.requested_by, OLD.created_at) THEN
		RAISE EXCEPTION 'workflow: تفاصيل الطلب ما تتعدل — اسحبه وافتح غيره';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER workflow_requests_guard BEFORE UPDATE OR DELETE ON workflow_requests FOR EACH ROW EXECUTE FUNCTION workflow_requests_guard();

-- ═══ خطوات الطلب: تنضاف بس (منو سوّى شنو ووين) ═══
CREATE TABLE workflow_steps (
	id          bigserial PRIMARY KEY,
	request_id  uuid NOT NULL REFERENCES workflow_requests(id),
	step_no     integer NOT NULL,
	position_id uuid REFERENCES org_positions(id), -- NULL = المالك
	event       text NOT NULL CHECK (event IN ('opened','assigned','skipped','raised','approved','rejected','withdrawn')),
	actor_id    uuid REFERENCES accounts(id), -- NULL = النظام
	note        text CHECK (note IS NULL OR length(note) <= 1000),
	over_limit  boolean NOT NULL DEFAULT false,
	at          timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX workflow_steps_request ON workflow_steps (request_id, id);
CREATE INDEX workflow_steps_actor ON workflow_steps (actor_id) WHERE actor_id IS NOT NULL;
CREATE FUNCTION workflow_steps_append_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'workflow: الخطوات تنضاف بس'; END $$;
CREATE TRIGGER workflow_steps_append_only BEFORE UPDATE OR DELETE ON workflow_steps FOR EACH ROW EXECUTE FUNCTION workflow_steps_append_only();

-- ═══ حدود القرار (DOA): كرسي برتبة min_rank أو أعلى يقرر لحد max_amount ═══
-- enforced=false = «مرجع مكتوب» (قرار 11-01): يقرر فوگه بس ينسجل «فوگ الحد». true = يصعد تلقائياً.
CREATE TABLE workflow_limits (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	flow        text NOT NULL CHECK (flow ~ '^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$'),
	min_rank    integer NOT NULL CHECK (min_rank BETWEEN 1 AND 100),
	max_amount  bigint NOT NULL CHECK (max_amount >= 0),
	enforced    boolean NOT NULL DEFAULT false,
	active      boolean NOT NULL DEFAULT true,
	created_by  uuid NOT NULL REFERENCES accounts(id),
	created_at  timestamptz NOT NULL DEFAULT now(),
	deactivated_at timestamptz,
	deactivated_by uuid REFERENCES accounts(id),
	reason      text,
	CHECK (active OR (deactivated_at IS NOT NULL AND length(btrim(reason)) >= 3))
);
CREATE UNIQUE INDEX workflow_limits_one ON workflow_limits (flow, min_rank) WHERE active;
CREATE FUNCTION workflow_limits_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'workflow: ماكو حذف للحد — أوقفه بسبب'; END IF;
	IF NOT OLD.active THEN RAISE EXCEPTION 'workflow: الحد الموقوف يبقى موقوف — سوّي واحد جديد'; END IF;
	IF (NEW.flow, NEW.min_rank, NEW.max_amount, NEW.enforced, NEW.created_by, NEW.created_at)
		IS DISTINCT FROM (OLD.flow, OLD.min_rank, OLD.max_amount, OLD.enforced, OLD.created_by, OLD.created_at) THEN
		RAISE EXCEPTION 'workflow: الحد ما يتعدل — أوقفه وسوّي غيره';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER workflow_limits_guard BEFORE UPDATE OR DELETE ON workflow_limits FOR EACH ROW EXECUTE FUNCTION workflow_limits_guard();
`})
}
