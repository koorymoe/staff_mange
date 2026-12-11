// موديل جدول "AuthzRolePermission" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
//
// (المرحلة ١ج — 12-10) صلاحية بالدور. ما تنحذف: تنشال بـremovedAt (السجل يبقى).

package models

func init() {
	register(Table{
		Name: "AuthzRolePermission",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "gen_random_uuid()"},
			{Name: "roleId", Type: "text", NotNull: true},
			{Name: "permission", Type: "text", NotNull: true},
			{Name: "addedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "addedById", Type: "text"},
			{Name: "removedAt", Type: "timestamp with time zone"},
			{Name: "removedById", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "AuthzRolePermission_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "AuthzRolePermission_roleId_fkey", Def: "FOREIGN KEY (\"roleId\") REFERENCES \"AuthzRole\"(id)"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"AuthzRolePermission_live_uq\" ON public.\"AuthzRolePermission\" USING btree (\"roleId\", permission) WHERE (\"removedAt\" IS NULL)",
		},
	})
}
