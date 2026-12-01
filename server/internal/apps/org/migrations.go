package org

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 3, App: "org", Name: "structure_units_positions", SQL: `
CREATE EXTENSION IF NOT EXISTS btree_gist;

-- ═══ نسخ الهيكل: مسودة ← فعالة ← مؤرشفة. وحدة فعالة بس بأي وقت. ═══
CREATE TABLE org_structure_versions (
	id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	name           text NOT NULL CHECK (length(btrim(name)) BETWEEN 2 AND 120),
	status         text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','active','archived')),
	effective_from date,
	effective_to   date,
	cloned_from    uuid REFERENCES org_structure_versions(id),
	created_by     uuid REFERENCES accounts(id),
	created_at     timestamptz NOT NULL DEFAULT now(),
	activated_by   uuid REFERENCES accounts(id),
	activated_at   timestamptz,
	CHECK (status = 'draft' OR effective_from IS NOT NULL),
	CHECK ((status = 'archived') = (effective_to IS NOT NULL)),
	CHECK (effective_to IS NULL OR effective_to >= effective_from - 1)
);
CREATE UNIQUE INDEX org_single_active_version ON org_structure_versions ((true)) WHERE status = 'active';

-- ═══ أنواع الوحدات (ثابتة) ═══
CREATE TABLE org_unit_types (
	code    text PRIMARY KEY CHECK (code ~ '^[a-z_]{2,30}$'),
	name_ar text NOT NULL,
	sort    integer NOT NULL
);
INSERT INTO org_unit_types (code, name_ar, sort) VALUES
	('company','الشركة',1), ('division','إدارة',2), ('department','قسم',3),
	('unit','وحدة',4), ('branch','فرع',5), ('team','فريق',6);

-- ═══ الوحدات: شجرة داخل نسخة وحدة ═══
CREATE TABLE org_units (
	id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	version_id     uuid NOT NULL REFERENCES org_structure_versions(id),
	parent_id      uuid,
	type_code      text NOT NULL REFERENCES org_unit_types(code),
	code           text NOT NULL CHECK (code ~ '^[a-z0-9_]{2,40}$'),
	name_ar        text NOT NULL CHECK (length(btrim(name_ar)) BETWEEN 2 AND 120),
	sort_order     integer NOT NULL DEFAULT 0,
	predecessor_id uuid REFERENCES org_units(id),
	active         boolean NOT NULL DEFAULT true,
	deactivated_at timestamptz,
	deactivated_by uuid REFERENCES accounts(id),
	deactivation_reason text,
	created_at     timestamptz NOT NULL DEFAULT now(),
	UNIQUE (id, version_id),
	UNIQUE (version_id, code),
	-- الأب لازم بنفس النسخة
	FOREIGN KEY (parent_id, version_id) REFERENCES org_units(id, version_id),
	CHECK (parent_id IS NULL OR parent_id <> id),
	-- الجذر هو الشركة، والشركة هي الجذر
	CHECK ((parent_id IS NULL) = (type_code = 'company')),
	CHECK (active OR (deactivated_at IS NOT NULL AND length(btrim(deactivation_reason)) >= 3))
);
CREATE UNIQUE INDEX org_units_single_root ON org_units (version_id) WHERE parent_id IS NULL;
CREATE INDEX org_units_parent ON org_units (parent_id);

-- ماكو دوائر بالشجرة (وحدة تحت حفيدها)
CREATE FUNCTION org_units_no_cycle() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE cur uuid := NEW.parent_id; depth int := 0;
BEGIN
	WHILE cur IS NOT NULL LOOP
		IF cur = NEW.id THEN RAISE EXCEPTION 'org_units: دائرة بالشجرة'; END IF;
		depth := depth + 1;
		IF depth > 50 THEN RAISE EXCEPTION 'org_units: الشجرة أعمق من 50'; END IF;
		SELECT parent_id INTO cur FROM org_units WHERE id = cur;
	END LOOP;
	RETURN NEW;
END $$;
CREATE TRIGGER org_units_no_cycle BEFORE INSERT OR UPDATE OF parent_id ON org_units
	FOR EACH ROW EXECUTE FUNCTION org_units_no_cycle();

-- ═══ أنواع المناصب (المالك يضيف) ═══
CREATE TABLE org_position_kinds (
	code          text PRIMARY KEY CHECK (code ~ '^[a-z_]{2,40}$'),
	name_ar       text NOT NULL CHECK (length(btrim(name_ar)) BETWEEN 2 AND 80),
	is_leadership boolean NOT NULL DEFAULT false,
	active        boolean NOT NULL DEFAULT true,
	created_at    timestamptz NOT NULL DEFAULT now()
);
INSERT INTO org_position_kinds (code, name_ar, is_leadership) VALUES
	('general_manager','مدير عام',true), ('division_manager','مدير إدارة',true),
	('department_head','رئيس قسم',true), ('unit_manager','مدير وحدة',true),
	('branch_manager','مدير فرع',true), ('team_leader','ليدر',true),
	('coordinator','منسق',false), ('technician','فني',false),
	('accountant','محاسب',false), ('employee','موظف',false);

-- ═══ المناصب: كرسي بوحدة ═══
CREATE TABLE org_positions (
	id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	version_id      uuid NOT NULL,
	unit_id         uuid NOT NULL,
	kind_code       text NOT NULL REFERENCES org_position_kinds(code),
	code            text NOT NULL CHECK (code ~ '^[a-z0-9_]{2,60}$'),
	name_ar         text NOT NULL CHECK (length(btrim(name_ar)) BETWEEN 2 AND 120),
	authority_rank  integer NOT NULL CHECK (authority_rank BETWEEN 1 AND 100),
	allows_multiple boolean NOT NULL DEFAULT false,
	reports_to      uuid,
	predecessor_id  uuid REFERENCES org_positions(id),
	sort_order      integer NOT NULL DEFAULT 0,
	active          boolean NOT NULL DEFAULT true,
	deactivated_at  timestamptz,
	deactivated_by  uuid REFERENCES accounts(id),
	deactivation_reason text,
	created_at      timestamptz NOT NULL DEFAULT now(),
	UNIQUE (id, version_id),
	UNIQUE (version_id, code),
	FOREIGN KEY (unit_id, version_id) REFERENCES org_units(id, version_id),
	FOREIGN KEY (reports_to, version_id) REFERENCES org_positions(id, version_id),
	CHECK (reports_to IS NULL OR reports_to <> id),
	CHECK (active OR (deactivated_at IS NOT NULL AND length(btrim(deactivation_reason)) >= 3))
);
CREATE INDEX org_positions_unit ON org_positions (unit_id);

-- النسخة المؤرشفة ما تتعدل (لا وحدات ولا مناصب)
CREATE FUNCTION org_archived_frozen() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF EXISTS (SELECT 1 FROM org_structure_versions WHERE id = COALESCE(NEW.version_id, OLD.version_id) AND status = 'archived') THEN
		RAISE EXCEPTION 'org: النسخة المؤرشفة ما تتعدل';
	END IF;
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'org: ماكو حذف — أوقفه بسبب'; END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER org_units_frozen BEFORE INSERT OR UPDATE OR DELETE ON org_units FOR EACH ROW EXECUTE FUNCTION org_archived_frozen();
CREATE TRIGGER org_positions_frozen BEFORE INSERT OR UPDATE OR DELETE ON org_positions FOR EACH ROW EXECUTE FUNCTION org_archived_frozen();

-- ═══ التعيينات: فلان بالكرسي من تاريخ لتاريخ (النهاية داخلة) ═══
CREATE TABLE org_position_assignments (
	id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	account_id    uuid NOT NULL REFERENCES accounts(id),
	position_id   uuid NOT NULL REFERENCES org_positions(id),
	type          text NOT NULL DEFAULT 'regular' CHECK (type IN ('regular','acting')),
	start_date    date NOT NULL,
	end_date      date,
	single_holder boolean NOT NULL,
	note          text,
	active        boolean NOT NULL DEFAULT true,
	cancelled_at  timestamptz,
	cancelled_by  uuid REFERENCES accounts(id),
	cancel_reason text,
	moved_from    uuid REFERENCES org_position_assignments(id),
	created_by    uuid REFERENCES accounts(id),
	created_at    timestamptz NOT NULL DEFAULT now(),
	CHECK (end_date IS NULL OR end_date >= start_date),
	-- «ملغى» = انسجل بالغلط (مو انتهى): لازم وقت وسبب
	CHECK (active OR (cancelled_at IS NOT NULL AND length(btrim(cancel_reason)) >= 3)),
	-- كرسي بشاغل واحد: ماكو تعيينين أصليين متداخلين
	CONSTRAINT org_assign_single_holder EXCLUDE USING gist (position_id WITH =, daterange(start_date, end_date, '[]') WITH &&)
		WHERE (active AND type = 'regular' AND single_holder),
	-- وكالة وحدة بس بنفس الوقت على الكرسي
	CONSTRAINT org_assign_single_acting EXCLUDE USING gist (position_id WITH =, daterange(start_date, end_date, '[]') WITH &&)
		WHERE (active AND type = 'acting'),
	-- نفس الشخص ما ينعين بنفس الكرسي مرتين بنفس الفترة
	CONSTRAINT org_assign_no_duplicate EXCLUDE USING gist (account_id WITH =, position_id WITH =, daterange(start_date, end_date, '[]') WITH &&)
		WHERE (active)
);
CREATE INDEX org_assignments_account ON org_position_assignments (account_id) WHERE active;

-- التعيين لموظف بس، والتعيين ما ينحذف
CREATE FUNCTION org_assignment_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'org: ماكو حذف للتعيين — ألغيه بسبب'; END IF;
	IF NOT EXISTS (SELECT 1 FROM accounts WHERE id = NEW.account_id AND kind = 'staff') THEN
		RAISE EXCEPTION 'org: التعيين بالمناصب للموظفين بس';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER org_assignment_guard BEFORE INSERT OR UPDATE OR DELETE ON org_position_assignments
	FOR EACH ROW EXECUTE FUNCTION org_assignment_guard();

-- ═══ منو ماسك شنو بيوم معين — المصدر الوحيد (المحرك يقرا منه) ═══
-- الوكالة توقف الأصلي مؤقتاً. منصب أو وحدة موقوفة، أو نسخة مو فعالة، أو حساب موقوف = ماكو تعيين.
CREATE FUNCTION org_effective_assignments(d date)
RETURNS TABLE (assignment_id uuid, account_id uuid, position_id uuid, unit_id uuid, type text)
LANGUAGE sql STABLE AS $$
	SELECT a.id, a.account_id, a.position_id, p.unit_id, a.type
	FROM org_position_assignments a
	JOIN org_positions p ON p.id = a.position_id AND p.active
	JOIN org_structure_versions v ON v.id = p.version_id AND v.status = 'active'
	JOIN org_units u ON u.id = p.unit_id AND u.active
	JOIN accounts ac ON ac.id = a.account_id AND ac.active
	WHERE a.active AND a.start_date <= d AND (a.end_date IS NULL OR a.end_date >= d)
	  AND NOT (a.type = 'regular' AND EXISTS (
		SELECT 1 FROM org_position_assignments x
		WHERE x.position_id = a.position_id AND x.type = 'acting' AND x.active
		  AND x.start_date <= d AND (x.end_date IS NULL OR x.end_date >= d)))
$$;
`})
}
