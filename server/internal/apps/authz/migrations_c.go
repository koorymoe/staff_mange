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
