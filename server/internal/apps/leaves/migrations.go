package leaves

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 17, App: "leaves", Name: "types_rules_requests_balances", SQL: `
-- ═══ أنواع الإجازات (٦.٦): الأربعة المعتمدة + اللي يضيفها الأدمن. الرمز والوحدة ما يتغيرون ═══
CREATE TABLE leave_types (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code        text NOT NULL UNIQUE CHECK (code ~ '^[a-z][a-z0-9_]{1,40}$'),
	name_ar     text NOT NULL CHECK (length(btrim(name_ar)) BETWEEN 2 AND 80),
	unit        text NOT NULL CHECK (unit IN ('day','hour')),
	has_balance boolean NOT NULL DEFAULT false, -- ٦.٧ إله رصيد يندخل يدوياً
	unpaid      boolean NOT NULL DEFAULT false, -- بلا راتب (تطبيق الأموال يقرا منه)
	allows_past boolean NOT NULL DEFAULT false, -- يقبل طلب بأثر رجعي
	path_code   text CHECK (path_code IS NULL OR path_code ~ '^[a-z][a-z0-9_]{1,40}$'), -- مسار الموافقة (٦.٣أ)
	sort_order  integer NOT NULL DEFAULT 0,
	active      boolean NOT NULL DEFAULT true,
	created_by  uuid REFERENCES accounts(id),
	created_at  timestamptz NOT NULL DEFAULT now(),
	deactivated_at timestamptz,
	deactivated_by uuid REFERENCES accounts(id),
	reason      text,
	CHECK (active OR (deactivated_at IS NOT NULL AND length(btrim(reason)) >= 3))
);
CREATE UNIQUE INDEX leave_types_name_once ON leave_types (name_ar) WHERE active;
CREATE FUNCTION leave_types_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'leaves: ماكو حذف للنوع — أوقفه بسبب'; END IF;
	IF (NEW.code, NEW.unit, NEW.created_by, NEW.created_at) IS DISTINCT FROM (OLD.code, OLD.unit, OLD.created_by, OLD.created_at) THEN
		RAISE EXCEPTION 'leaves: رمز النوع ووحدته ما يتغيرون';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER leave_types_guard BEFORE UPDATE OR DELETE ON leave_types FOR EACH ROW EXECUTE FUNCTION leave_types_guard();

-- المسار الافتراضي (٦.٣): مدير إدارة الموظف يوافق. الأدمن يگدر يرسم غيره من «مسارات الموافقة».
INSERT INTO workflow_definitions (flow, code, version, name_ar, steps, status, published_at)
VALUES ('leaves.request', 'leave_default', 1, 'الإجازة — مدير إدارة الموظف',
	'[{"name": "موافقة مدير الإدارة", "seat": "division_head"}]', 'active', now());

INSERT INTO leave_types (code, name_ar, unit, unpaid, path_code, sort_order) VALUES
	('annual', 'اعتيادية', 'day', false, 'leave_default', 10),
	('sick', 'مرضية', 'day', false, 'leave_default', 20),
	('hourly', 'زمنية', 'hour', false, 'leave_default', 30),
	('unpaid', 'بلا راتب', 'day', true, 'leave_default', 40);

-- ═══ قواعد كل نوع: بتاريخ سريان، ما تتعدل — تنحط بدالها جديدة (مثل الجامعة) ═══
CREATE TABLE leave_rules (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	type_id     uuid NOT NULL REFERENCES leave_types(id),
	key         text NOT NULL CHECK (key IN ('min_per_request','max_per_request','max_per_year','notice_days','max_backdate_days')),
	value       numeric(7,2) NOT NULL CHECK (value >= 0),
	valid_from  date NOT NULL,
	valid_to    date,
	reason      text NOT NULL CHECK (length(btrim(reason)) >= 3),
	created_by  uuid REFERENCES accounts(id),
	created_at  timestamptz NOT NULL DEFAULT now(),
	CHECK (valid_to IS NULL OR valid_to >= valid_from),
	CONSTRAINT leave_rule_no_overlap EXCLUDE USING gist (type_id WITH =, key WITH =, daterange(valid_from, valid_to, '[]') WITH &&)
);
CREATE FUNCTION leave_rules_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'leaves: ماكو حذف للقاعدة — سكّرها بتاريخ'; END IF;
	IF to_jsonb(NEW) - 'valid_to' IS DISTINCT FROM to_jsonb(OLD) - 'valid_to' THEN
		RAISE EXCEPTION 'leaves: القاعدة ما تتعدل — حط قاعدة جديدة من تاريخ';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER leave_rules_guard BEFORE UPDATE OR DELETE ON leave_rules FOR EACH ROW EXECUTE FUNCTION leave_rules_guard();

-- ═══ طلب الإجازة: يمشي بمحرك الموافقات، والنتيجة ترجع هنا بنفس المعاملة ═══
CREATE TABLE leave_requests (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	account_id  uuid NOT NULL REFERENCES accounts(id),
	type_id     uuid NOT NULL REFERENCES leave_types(id),
	unit_id     uuid NOT NULL REFERENCES org_units(id),
	start_date  date NOT NULL,
	end_date    date NOT NULL,
	from_min    smallint CHECK (from_min BETWEEN 0 AND 1439),
	to_min      smallint CHECK (to_min BETWEEN 1 AND 1440),
	amount      numeric(7,2) NOT NULL CHECK (amount > 0),
	reason      text CHECK (reason IS NULL OR length(reason) <= 500),
	status      text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected','withdrawn')),
	workflow_id uuid REFERENCES workflow_requests(id),
	created_by  uuid NOT NULL REFERENCES accounts(id), -- ٦.٢ ممكن المسؤول بالنيابة
	created_at  timestamptz NOT NULL DEFAULT now(),
	decided_at  timestamptz,
	CHECK (end_date >= start_date),
	CHECK ((from_min IS NULL) = (to_min IS NULL)),
	CHECK (from_min IS NULL OR (start_date = end_date AND from_min < to_min)),
	CHECK ((status = 'pending') = (decided_at IS NULL)),
	CONSTRAINT leave_no_overlap EXCLUDE USING gist (account_id WITH =, daterange(start_date, end_date, '[]') WITH &&)
		WHERE (status IN ('pending','approved'))
);
CREATE INDEX leave_requests_account ON leave_requests (account_id, start_date DESC);
CREATE FUNCTION leave_requests_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'leaves: ماكو حذف للطلب — اسحبه'; END IF;
	IF OLD.status <> 'pending' THEN RAISE EXCEPTION 'leaves: الطلب مسكّر وما يتغير'; END IF;
	IF OLD.workflow_id IS NOT NULL AND NEW.workflow_id IS DISTINCT FROM OLD.workflow_id THEN
		RAISE EXCEPTION 'leaves: مسار الطلب ما يتغير';
	END IF;
	IF to_jsonb(NEW) - 'status' - 'decided_at' - 'workflow_id' IS DISTINCT FROM to_jsonb(OLD) - 'status' - 'decided_at' - 'workflow_id' THEN
		RAISE EXCEPTION 'leaves: تفاصيل الطلب ما تتعدل — اسحبه وقدّم غيره';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER leave_requests_guard BEFORE UPDATE OR DELETE ON leave_requests FOR EACH ROW EXECUTE FUNCTION leave_requests_guard();

-- ═══ الرصيد (٦.٧): دفتر حركات يُضاف بس. المتاح = مجموع الحركات ═══
-- opening رصيد السنة (مرة وحدة) · adjust تصحيح (+/−) بسبب · reserve حجز عند الطلب (−) · release رجوع عند الرفض/السحب (+)
CREATE TABLE leave_balance_entries (
	id          bigserial PRIMARY KEY,
	account_id  uuid NOT NULL REFERENCES accounts(id),
	type_id     uuid NOT NULL REFERENCES leave_types(id),
	year        integer NOT NULL CHECK (year BETWEEN 2000 AND 2100),
	kind        text NOT NULL CHECK (kind IN ('opening','adjust','reserve','release')),
	amount      numeric(7,2) NOT NULL CHECK (amount <> 0),
	request_id  uuid REFERENCES leave_requests(id),
	note        text,
	created_by  uuid REFERENCES accounts(id),
	created_at  timestamptz NOT NULL DEFAULT now(),
	CHECK ((kind IN ('reserve','release')) = (request_id IS NOT NULL)),
	CHECK (kind <> 'reserve' OR amount < 0),
	CHECK (kind <> 'release' OR amount > 0),
	CHECK (kind <> 'opening' OR amount > 0),
	CHECK (kind NOT IN ('opening','adjust') OR length(btrim(note)) >= 3)
);
CREATE UNIQUE INDEX leave_opening_once ON leave_balance_entries (account_id, type_id, year) WHERE kind = 'opening';
CREATE INDEX leave_balance_lookup ON leave_balance_entries (account_id, type_id, year);
CREATE FUNCTION leave_balance_append_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'leaves: الرصيد دفتر — ينضاف بس (صحّحه بحركة تعديل)'; END $$;
CREATE TRIGGER leave_balance_append_only BEFORE UPDATE OR DELETE ON leave_balance_entries FOR EACH ROW EXECUTE FUNCTION leave_balance_append_only();
`})
}
