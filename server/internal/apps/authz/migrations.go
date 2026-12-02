package authz

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 4, App: "authz", Name: "roles_grants", SQL: `
-- ═══ الدور: مجموعة صلاحيات باسم ═══
CREATE TABLE authz_roles (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	code        text NOT NULL UNIQUE CHECK (code ~ '^[a-z][a-z0-9_]{1,59}$'),
	name_ar     text NOT NULL CHECK (length(btrim(name_ar)) BETWEEN 2 AND 80),
	description text,
	active      boolean NOT NULL DEFAULT true,
	created_by  uuid REFERENCES accounts(id),
	created_at  timestamptz NOT NULL DEFAULT now()
);

-- ═══ الدور يمنح الصلاحية (رمز فعل من الكتالوج). تنسحب، ما تنحذف ═══
CREATE TABLE authz_role_permissions (
	role_id    uuid NOT NULL REFERENCES authz_roles(id),
	action     text NOT NULL CHECK (action ~ '^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$'),
	active     boolean NOT NULL DEFAULT true,
	changed_by uuid REFERENCES accounts(id),
	changed_at timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (role_id, action)
);

-- ═══ دور المنصب: المصدر الأساسي ═══
-- يا منصب محدد، يا كل مناصب نوع (مثل «كل الليدرية»). النطاق نسبي لوحدة الماسك:
-- unit = وحدته · subtree = وحدته وما تحتها · self = شغله هو. **أبداً مو الشركة كلها.**
CREATE TABLE authz_position_roles (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	position_id uuid REFERENCES org_positions(id),
	kind_code   text REFERENCES org_position_kinds(code),
	role_id     uuid NOT NULL REFERENCES authz_roles(id),
	scope_type  text NOT NULL CHECK (scope_type IN ('unit','subtree','self')),
	predecessor_id uuid REFERENCES authz_position_roles(id),
	active      boolean NOT NULL DEFAULT true,
	withdrawn_at timestamptz,
	withdrawn_by uuid REFERENCES accounts(id),
	withdraw_reason text,
	created_by  uuid REFERENCES accounts(id),
	created_at  timestamptz NOT NULL DEFAULT now(),
	CHECK ((position_id IS NULL) <> (kind_code IS NULL)),
	CHECK (active OR (withdrawn_at IS NOT NULL AND length(btrim(withdraw_reason)) >= 3))
);
CREATE UNIQUE INDEX authz_position_role_once ON authz_position_roles (position_id, role_id) WHERE active AND position_id IS NOT NULL;
CREATE UNIQUE INDEX authz_kind_role_once ON authz_position_roles (kind_code, role_id) WHERE active AND kind_code IS NOT NULL;

-- ═══ منحة مباشرة لشخص: استثناء — بنطاق إجباري وتاريخ وسبب ═══
CREATE TABLE authz_role_grants (
	id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	account_id  uuid NOT NULL REFERENCES accounts(id),
	role_id     uuid NOT NULL REFERENCES authz_roles(id),
	scope_type  text NOT NULL CHECK (scope_type IN ('global','unit','subtree','self')),
	unit_id     uuid REFERENCES org_units(id),
	start_date  date NOT NULL,
	end_date    date,
	reason      text NOT NULL CHECK (length(btrim(reason)) >= 3),
	active      boolean NOT NULL DEFAULT true,
	revoked_at  timestamptz,
	revoked_by  uuid REFERENCES accounts(id),
	revoke_reason text,
	moved_from  uuid REFERENCES authz_role_grants(id),
	granted_by  uuid REFERENCES accounts(id),
	created_at  timestamptz NOT NULL DEFAULT now(),
	CHECK (end_date IS NULL OR end_date >= start_date),
	-- الوحدة بس لنطاق الوحدة والشجرة
	CHECK ((scope_type IN ('unit','subtree')) = (unit_id IS NOT NULL)),
	CHECK (active OR (revoked_at IS NOT NULL AND length(btrim(revoke_reason)) >= 3)),
	CONSTRAINT authz_grant_no_overlap EXCLUDE USING gist (
		account_id WITH =, role_id WITH =, scope_type WITH =, (COALESCE(unit_id, '00000000-0000-0000-0000-000000000000'::uuid)) WITH =,
		daterange(start_date, end_date, '[]') WITH &&) WHERE (active)
);
CREATE INDEX authz_grants_account ON authz_role_grants (account_id) WHERE active;

-- المنحة للموظف أو الوكيل بس. وماكو حذف بكل جداول الصلاحيات.
CREATE FUNCTION authz_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'authz: ماكو حذف — اسحبه بسبب'; END IF;
	IF TG_TABLE_NAME = 'authz_role_grants' AND NOT EXISTS (
		SELECT 1 FROM accounts WHERE id = NEW.account_id AND kind IN ('staff','agent')) THEN
		RAISE EXCEPTION 'authz: المنح للموظفين والوكلاء بس';
	END IF;
	RETURN NEW;
END $$;
CREATE TRIGGER authz_roles_guard BEFORE DELETE ON authz_roles FOR EACH ROW EXECUTE FUNCTION authz_guard();
CREATE TRIGGER authz_role_permissions_guard BEFORE DELETE ON authz_role_permissions FOR EACH ROW EXECUTE FUNCTION authz_guard();
CREATE TRIGGER authz_position_roles_guard BEFORE DELETE ON authz_position_roles FOR EACH ROW EXECUTE FUNCTION authz_guard();
CREATE TRIGGER authz_role_grants_guard BEFORE INSERT OR UPDATE OR DELETE ON authz_role_grants FOR EACH ROW EXECUTE FUNCTION authz_guard();

-- ═══ كل المنح الحية لحساب بيوم معين — المحرك يقرا منها بس ═══
-- source: position · direct. unit_id: وحدة النطاق (لـunit/subtree)، rank: رتبة المنصب (للمنصب بس).
CREATE FUNCTION authz_live_grants(acc uuid, d date)
RETURNS TABLE (action text, scope_type text, unit_id uuid, source text, position_id uuid, rank integer)
LANGUAGE sql STABLE AS $$
	SELECT rp.action, pr.scope_type, ea.unit_id, 'position', p.id, p.authority_rank
	FROM org_effective_assignments(d) ea
	JOIN org_positions p ON p.id = ea.position_id
	JOIN org_position_kinds k ON k.code = p.kind_code AND k.active
	JOIN authz_position_roles pr ON pr.active AND (pr.position_id = p.id OR pr.kind_code = p.kind_code)
	JOIN authz_roles r ON r.id = pr.role_id AND r.active
	JOIN authz_role_permissions rp ON rp.role_id = r.id AND rp.active
	WHERE ea.account_id = acc
	UNION ALL
	SELECT rp.action, g.scope_type, g.unit_id, 'direct', NULL, NULL
	FROM authz_role_grants g
	JOIN accounts ac ON ac.id = g.account_id AND ac.active
	JOIN authz_roles r ON r.id = g.role_id AND r.active
	JOIN authz_role_permissions rp ON rp.role_id = r.id AND rp.active
	LEFT JOIN org_units u ON u.id = g.unit_id
	LEFT JOIN org_structure_versions v ON v.id = u.version_id
	WHERE g.account_id = acc AND g.active AND g.start_date <= d AND (g.end_date IS NULL OR g.end_date >= d)
	  -- منحة على وحدة: الوحدة فعالة وبالهيكل الفعال، وإلا ما تعطي شي
	  AND (g.unit_id IS NULL OR (u.active AND v.status = 'active'))
$$;

-- الوحدة وكل اللي تحتها (للنطاق subtree)
CREATE FUNCTION org_subtree(root uuid) RETURNS TABLE (id uuid) LANGUAGE sql STABLE AS $$
	WITH RECURSIVE t AS (SELECT u.id FROM org_units u WHERE u.id = root
		UNION ALL SELECT c.id FROM org_units c JOIN t ON c.parent_id = t.id)
	SELECT id FROM t
$$;
`})
}

func init() {
	// (لوفي 12-02) نافذة وقت على الدور: الدور يعطي صلاحياته بس بهاي الساعات والأيام (توقيت بغداد).
	// مثل «منسق مسائي». بلا نافذة = طول الوقت. النافذة تگدر تعبر نص الليل (من 22:00 لـ06:00).
	// الأيام bitmask: الأحد=1، الاثنين=2، … السبت=64. NULL = كل الأيام.
	db.Register(db.Migration{Version: 14, App: "authz", Name: "role_time_window", SQL: `
ALTER TABLE authz_roles
	ADD COLUMN window_from smallint CHECK (window_from BETWEEN 0 AND 1439),
	ADD COLUMN window_to   smallint CHECK (window_to BETWEEN 1 AND 1440),
	ADD COLUMN window_days smallint CHECK (window_days BETWEEN 1 AND 127),
	ADD CONSTRAINT authz_roles_window CHECK ((window_from IS NULL) = (window_to IS NULL) AND (window_from IS NULL OR window_from <> window_to)),
	ADD CONSTRAINT authz_roles_window_days CHECK (window_days IS NULL OR window_from IS NOT NULL);

-- المنح الحية ترجع نافذة دورها، والمحرك يفحص الساعة (الـSQL يعرف اليوم بس، مو الساعة)
DROP FUNCTION authz_live_grants(uuid, date);
CREATE FUNCTION authz_live_grants(acc uuid, d date)
RETURNS TABLE (action text, scope_type text, unit_id uuid, source text, position_id uuid, rank integer,
	window_from smallint, window_to smallint, window_days smallint)
LANGUAGE sql STABLE AS $$
	SELECT rp.action, pr.scope_type, ea.unit_id, 'position', p.id, p.authority_rank, r.window_from, r.window_to, r.window_days
	FROM org_effective_assignments(d) ea
	JOIN org_positions p ON p.id = ea.position_id
	JOIN org_position_kinds k ON k.code = p.kind_code AND k.active
	JOIN authz_position_roles pr ON pr.active AND (pr.position_id = p.id OR pr.kind_code = p.kind_code)
	JOIN authz_roles r ON r.id = pr.role_id AND r.active
	JOIN authz_role_permissions rp ON rp.role_id = r.id AND rp.active
	WHERE ea.account_id = acc
	UNION ALL
	SELECT rp.action, g.scope_type, g.unit_id, 'direct', NULL, NULL, r.window_from, r.window_to, r.window_days
	FROM authz_role_grants g
	JOIN accounts ac ON ac.id = g.account_id AND ac.active
	JOIN authz_roles r ON r.id = g.role_id AND r.active
	JOIN authz_role_permissions rp ON rp.role_id = r.id AND rp.active
	LEFT JOIN org_units u ON u.id = g.unit_id
	LEFT JOIN org_structure_versions v ON v.id = u.version_id
	WHERE g.account_id = acc AND g.active AND g.start_date <= d AND (g.end_date IS NULL OR g.end_date >= d)
	  AND (g.unit_id IS NULL OR (u.active AND v.status = 'active'))
$$;
`})
}
