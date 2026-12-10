// موديل جدول "AuthzPositionRole" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
//
// (المرحلة ١ج — 12-10) الدور على منصب، مثل v2 «أدوار المناصب»:
//   - unitId: مناصب هالوحدة.
//   - divisionId بلا unitId: مناصب الإدارة نفسها، و(includeUnits) مناصب وحداتها هم.
//   - بلا إدارة ولا وحدة: كل مناصب الشركة.
//   - position فاضي = كل الأنواع، أو DIRECTOR/DEPUTY/MEMBER (مثل «كل المدراء»).
// الربط ما ينحذف: ينتهي بـendedAt وسبب.

package models

func init() {
	register(Table{
		Name: "AuthzPositionRole",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "gen_random_uuid()"},
			{Name: "roleId", Type: "text", NotNull: true},
			{Name: "divisionId", Type: "text"},
			{Name: "unitId", Type: "text"},
			{Name: "position", Type: "text"},
			{Name: "includeUnits", Type: "boolean", NotNull: true, Default: "false"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "createdById", Type: "text"},
			{Name: "endedAt", Type: "timestamp with time zone"},
			{Name: "endedById", Type: "text"},
			{Name: "endReason", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "AuthzPositionRole_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "AuthzPositionRole_roleId_fkey", Def: "FOREIGN KEY (\"roleId\") REFERENCES \"AuthzRole\"(id)"},
			{Name: "AuthzPositionRole_divisionId_fkey", Def: "FOREIGN KEY (\"divisionId\") REFERENCES \"OrgDivision\"(id)"},
			{Name: "AuthzPositionRole_unitId_fkey", Def: "FOREIGN KEY (\"unitId\") REFERENCES \"OrgUnit\"(id)"},
			{Name: "AuthzPositionRole_position_check", Def: "CHECK ((\"position\" = ANY (ARRAY['DIRECTOR'::text, 'DEPUTY'::text, 'MEMBER'::text])))"},
		},
		Indexes: []string{
			"CREATE INDEX \"AuthzPositionRole_live\" ON public.\"AuthzPositionRole\" USING btree (\"roleId\") WHERE (\"endedAt\" IS NULL)",
		},
	})
}
