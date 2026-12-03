package tools

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 31, App: "tools", Name: "tools", SQL: `
-- ═══ الأدوات (كتالوج) ═══
CREATE TABLE tool_items (
	id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code       text NOT NULL UNIQUE CHECK (code ~ '^[a-z][a-z0-9_]{1,40}$'),
	name_ar    text NOT NULL CHECK (length(btrim(name_ar)) BETWEEN 2 AND 120),
	active     boolean NOT NULL DEFAULT true,
	reason     text,
	created_by uuid REFERENCES accounts(id),
	created_at timestamptz NOT NULL DEFAULT now(),
	CHECK (active OR length(btrim(reason)) >= 3)
);
CREATE UNIQUE INDEX tool_items_name_once ON tool_items (name_ar) WHERE active;

-- ═══ ١.١ العدة القياسية لكل نوع منصب، والأدوات الخاصة للموظف ═══
CREATE TABLE tool_standard (
	kind_code  text NOT NULL REFERENCES org_position_kinds(code),
	tool_id    uuid NOT NULL REFERENCES tool_items(id),
	qty        integer NOT NULL DEFAULT 1 CHECK (qty BETWEEN 1 AND 100),
	added_by   uuid REFERENCES accounts(id),
	added_at   timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (kind_code, tool_id)
);
CREATE TABLE tool_personal (
	account_id uuid NOT NULL REFERENCES accounts(id),
	tool_id    uuid NOT NULL REFERENCES tool_items(id),
	qty        integer NOT NULL DEFAULT 1 CHECK (qty BETWEEN 1 AND 100),
	added_at   timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (account_id, tool_id)
);

-- ═══ ١.٢ الجرد اليومي ═══
CREATE TABLE tool_checks (
	id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	account_id uuid NOT NULL REFERENCES accounts(id),
	day        date NOT NULL,
	at         timestamptz NOT NULL DEFAULT now(),
	UNIQUE (account_id, day)
);
CREATE TABLE tool_check_lines (
	check_id uuid NOT NULL REFERENCES tool_checks(id),
	tool_id  uuid NOT NULL REFERENCES tool_items(id),
	expected integer NOT NULL CHECK (expected >= 1),
	present  integer NOT NULL CHECK (present >= 0),
	PRIMARY KEY (check_id, tool_id)
);

-- ═══ ١.٣ النواقص: نقص مفتوح واحد لكل موظف وأداة ═══
CREATE TABLE tool_shortages (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	account_id  uuid NOT NULL REFERENCES accounts(id),
	tool_id     uuid NOT NULL REFERENCES tool_items(id),
	missing     integer NOT NULL CHECK (missing >= 1),
	check_id    uuid NOT NULL REFERENCES tool_checks(id),
	priority    text CHECK (priority IN ('urgent','important','normal')), -- فاضي = تنحسب (الإداري يغيّرها)
	status      text NOT NULL DEFAULT 'open' CHECK (status IN ('open','resolved')),
	resolution  text CHECK (resolution IN ('manual','found')),
	resolved_by uuid REFERENCES accounts(id),
	resolved_at timestamptz,
	note        text,
	created_at  timestamptz NOT NULL DEFAULT now(),
	CHECK ((status = 'resolved') = (resolution IS NOT NULL AND resolved_at IS NOT NULL))
);
CREATE UNIQUE INDEX tool_shortage_one_open ON tool_shortages (account_id, tool_id) WHERE status = 'open';

-- ═══ رصيد أدوات المخزن من الحركات بس (١.٦) ═══
CREATE TABLE tool_moves (
	id        bigserial PRIMARY KEY,
	tool_id   uuid NOT NULL REFERENCES tool_items(id),
	delta     integer NOT NULL CHECK (delta <> 0),
	kind      text NOT NULL CHECK (kind IN ('receive','issue','custody_out','custody_in','adjust')),
	ref       uuid,
	reason    text,
	by_id     uuid REFERENCES accounts(id),
	at        timestamptz NOT NULL DEFAULT now(),
	CHECK (kind <> 'adjust' OR length(btrim(reason)) >= 3)
);
CREATE INDEX tool_moves_tool ON tool_moves (tool_id);

-- الرصيد ما ينزل تحت الصفر: القفل على الأداة يمنع حركتين بنفس اللحظة
CREATE FUNCTION tool_moves_guard() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE bal integer;
BEGIN
	IF TG_OP <> 'INSERT' THEN RAISE EXCEPTION 'tools: الحركة ما تتعدل ولا تنحذف — سوّي تسوية بسبب'; END IF;
	PERFORM 1 FROM tool_items WHERE id = NEW.tool_id FOR UPDATE;
	SELECT COALESCE(sum(delta), 0) + NEW.delta INTO bal FROM tool_moves WHERE tool_id = NEW.tool_id;
	IF bal < 0 THEN RAISE EXCEPTION 'tools: الموجود بالمخزن ما يكفي'; END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER tool_moves_guard BEFORE INSERT OR UPDATE OR DELETE ON tool_moves FOR EACH ROW EXECUTE FUNCTION tool_moves_guard();

-- ═══ ١.٤ طلب الأداة ═══
CREATE TABLE tool_requests (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	account_id  uuid NOT NULL REFERENCES accounts(id),
	tool_id     uuid NOT NULL REFERENCES tool_items(id),
	qty         integer NOT NULL DEFAULT 1 CHECK (qty BETWEEN 1 AND 20),
	reason_code text NOT NULL CHECK (reason_code IN ('damaged','lost','consumed','stolen','none','extra','other')),
	reason_text text,
	status      text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected','issued','to_purchase','withdrawn')),
	workflow_id uuid REFERENCES workflow_requests(id),
	done_by     uuid REFERENCES accounts(id),
	done_at     timestamptz,
	created_at  timestamptz NOT NULL DEFAULT now(),
	CHECK (reason_code <> 'other' OR length(btrim(reason_text)) >= 3)
);
CREATE INDEX tool_requests_account ON tool_requests (account_id, created_at DESC);

-- ═══ ١.٥ العهدة ═══
CREATE TABLE tool_custody (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	tool_id     uuid NOT NULL REFERENCES tool_items(id),
	account_id  uuid NOT NULL REFERENCES accounts(id),
	taken_at    timestamptz NOT NULL DEFAULT now(),
	due_at      timestamptz NOT NULL,
	status      text NOT NULL DEFAULT 'out' CHECK (status IN ('out','returning','returned')),
	photo_id    uuid REFERENCES files(id),
	returned_at timestamptz,
	verified_by uuid REFERENCES accounts(id),
	verified_at timestamptz,
	CHECK (due_at > taken_at),
	CHECK ((status = 'returning') <= (photo_id IS NOT NULL)),
	CHECK ((status = 'returned') = (verified_by IS NOT NULL)),
	CHECK (verified_by IS NULL OR verified_by <> account_id) -- ما يدقق إرجاع نفسه
);
CREATE INDEX tool_custody_open ON tool_custody (account_id) WHERE status <> 'returned';

CREATE TABLE tool_events (
	id        bigserial PRIMARY KEY,
	subject   text NOT NULL CHECK (subject IN ('request','custody','shortage')),
	ref       uuid NOT NULL,
	kind      text NOT NULL,
	reason    text,
	by_id     uuid REFERENCES accounts(id),
	at        timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX tool_events_ref ON tool_events (ref, id);

CREATE FUNCTION tools_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'tools: ماكو حذف من %', TG_TABLE_NAME; END IF;
	-- كل جدول بفرعه: plpgsql يقرا حقول NEW حتى لو الشرط الأول كذب
	IF TG_TABLE_NAME = 'tool_items' THEN
		IF NEW.code <> OLD.code THEN RAISE EXCEPTION 'tools: رمز الأداة ما يتغير'; END IF;
	ELSIF TG_TABLE_NAME = 'tool_requests' THEN
		IF OLD.status NOT IN ('pending','approved') THEN RAISE EXCEPTION 'tools: الطلب المحسوم ما ينعاد'; END IF;
		IF (NEW.account_id, NEW.tool_id, NEW.qty, NEW.reason_code, NEW.created_at) IS DISTINCT FROM (OLD.account_id, OLD.tool_id, OLD.qty, OLD.reason_code, OLD.created_at) THEN
			RAISE EXCEPTION 'tools: الطلب ما يتعدل';
		END IF;
	ELSIF TG_TABLE_NAME IN ('tool_check_lines','tool_events') THEN
		RAISE EXCEPTION 'tools: السجل ما يتعدل';
	ELSIF TG_TABLE_NAME = 'tool_custody' THEN
		IF OLD.status = 'returned' THEN RAISE EXCEPTION 'tools: العهدة المرجعة ما تتعدل'; END IF;
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER tool_items_guard BEFORE UPDATE OR DELETE ON tool_items FOR EACH ROW EXECUTE FUNCTION tools_guard();
CREATE TRIGGER tool_requests_guard BEFORE UPDATE OR DELETE ON tool_requests FOR EACH ROW EXECUTE FUNCTION tools_guard();
CREATE TRIGGER tool_check_lines_guard BEFORE UPDATE OR DELETE ON tool_check_lines FOR EACH ROW EXECUTE FUNCTION tools_guard();
CREATE TRIGGER tool_events_guard BEFORE UPDATE OR DELETE ON tool_events FOR EACH ROW EXECUTE FUNCTION tools_guard();
CREATE TRIGGER tool_custody_guard BEFORE UPDATE OR DELETE ON tool_custody FOR EACH ROW EXECUTE FUNCTION tools_guard();
CREATE TRIGGER tool_shortages_guard BEFORE DELETE ON tool_shortages FOR EACH ROW EXECUTE FUNCTION tools_guard();
CREATE TRIGGER tool_checks_guard BEFORE DELETE ON tool_checks FOR EACH ROW EXECUTE FUNCTION tools_guard();

-- ١.٤ مسار الطلب المرسوم: رئيس العُدد والمركبات (برمز الوحدة الثابت). الأدمن يگدر يرسم غيره
INSERT INTO workflow_definitions (flow, code, version, name_ar, steps, status, published_at)
VALUES ('tools.request', 'default', 1, 'طلب أداة — رئيس العُدد والمركبات',
	'[{"name": "موافقة العُدد والمركبات", "seat": "unit", "unit": "ops_fleet"}]', 'active', now());
`})
}
