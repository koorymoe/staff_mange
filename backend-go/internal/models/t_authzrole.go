// موديل جدول "AuthzRole" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
//
// (المرحلة ١ج — 12-10) الدور على طريقة v2: مجموعة صلاحيات باسم (المحاسب، المنسّق…) تنربط
// بالمناصب (AuthzPositionRole). ما ينحذف: يتقاعد بـretiredAt.

package models

func init() {
	register(Table{
		Name: "AuthzRole",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "gen_random_uuid()"},
			{Name: "name", Type: "text", NotNull: true},
			{Name: "description", Type: "text", NotNull: true, Default: "''::text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "createdById", Type: "text"},
			{Name: "retiredAt", Type: "timestamp with time zone"},
			{Name: "retiredById", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "AuthzRole_pkey", Def: "PRIMARY KEY (id)"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"AuthzRole_name_uq\" ON public.\"AuthzRole\" USING btree (name) WHERE (\"retiredAt\" IS NULL)",
		},
	})
}
