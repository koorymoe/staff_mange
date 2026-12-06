package authz

import "alamani/internal/platform/db"

// مراجعة 12-04: org_subtree بحماية من الدورة (لو صارت دورة بالوحدات، فحص النطاق چان يدور للأبد)
func init() {
	db.Register(db.Migration{Version: 52, App: "authz", Name: "org_subtree_cycle_guard", SQL: `
CREATE OR REPLACE FUNCTION org_subtree(root uuid) RETURNS TABLE (id uuid) LANGUAGE sql STABLE AS $$
	WITH RECURSIVE t AS (SELECT u.id, ARRAY[u.id] AS path FROM org_units u WHERE u.id = root
		UNION ALL SELECT c.id, t.path || c.id FROM org_units c JOIN t ON c.parent_id = t.id WHERE NOT c.id = ANY(t.path) AND cardinality(t.path) < 64)
	SELECT id FROM t
$$;
`})
}

// مراجعة الهجوم C23/C39 (الجولة الثانية): استعلامات «منو ماسك الفعل» بالتطبيقات تقرا authz_live_grants،
// فهي هسه تطبق نفس قاعدة المحرك (Usable + «بمنحة مباشرة بس»). الخام صار authz_all_grants (للمحرك وسبب الرفض).
// authz_action_rules نسخة من الكتالوج تنكتب بكل تشغيل (SyncRules) — فعل مو بيها = بلا قيد (مثل قبل).
func init() {
	db.Register(db.Migration{Version: 83, App: "authz", Name: "live_grants_follow_engine", SQL: `
CREATE TABLE authz_action_rules (
	action       text PRIMARY KEY,
	global_only  boolean NOT NULL,
	company_wide boolean NOT NULL,
	direct_only  boolean NOT NULL,
	synced_at    timestamptz NOT NULL DEFAULT now()
);

CREATE FUNCTION authz_all_grants(acc uuid, d date)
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

-- المنح اللي تشتغل فعلاً (نفس Usable بالمحرك)
CREATE OR REPLACE FUNCTION authz_live_grants(acc uuid, d date)
RETURNS TABLE (action text, scope_type text, unit_id uuid, source text, position_id uuid, rank integer,
	window_from smallint, window_to smallint, window_days smallint)
LANGUAGE sql STABLE AS $$
	SELECT g.* FROM authz_all_grants(acc, d) g
	LEFT JOIN authz_action_rules ar ON ar.action = g.action
	WHERE ar.action IS NULL OR (
		NOT (ar.direct_only AND g.source = 'position')
		AND (NOT ar.global_only OR g.scope_type = 'global')
		AND (NOT ar.company_wide OR g.scope_type <> 'self'))
$$;
`})
}
