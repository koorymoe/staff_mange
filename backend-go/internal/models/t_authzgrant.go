// موديل جدول "AuthzGrant" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
//
// (المرحلة ١أ — 12-10) المنحة المباشرة على طريقة v2: الصلاحية تجي من مصدرين بس —
// المنصب (OrgAssignment + OrgBundle) والمنحة المباشرة هنا، بسبب وتاريخ ونطاق.
// هسه «وضع الظل»: الجدول يتعبّى من صلاحيات اليوم (BASELINE) ويتبع أي تغيير بشاشات
// الصلاحيات القديمة (MIRROR بـtrigger)، والوصول الفعلي بعده من "EmployeePermission".
// ماكو حذف: السحب بـrevokedAt وسبب. (createdById/revokedById بلا FK قصداً: الـtrigger
// يتأكد منهم، وحذف موظف ما يحاول يعدّل منحة مسحوبة.)

package models

func init() {
	register(Table{
		Name: "AuthzGrant",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "gen_random_uuid()"},
			{Name: "employeeId", Type: "text", NotNull: true},
			{Name: "permission", Type: "text", NotNull: true},
			{Name: "scope", Type: "text", NotNull: true, Default: "'global'::text"},
			{Name: "unitId", Type: "text"},
			{Name: "source", Type: "text", NotNull: true},
			{Name: "reason", Type: "text", NotNull: true},
			{Name: "validFrom", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "validUntil", Type: "timestamp with time zone"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "createdById", Type: "text"},
			{Name: "revokedAt", Type: "timestamp with time zone"},
			{Name: "revokedById", Type: "text"},
			{Name: "revokeReason", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "AuthzGrant_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "AuthzGrant_employeeId_fkey", Def: "FOREIGN KEY (\"employeeId\") REFERENCES \"Employee\"(id) ON DELETE CASCADE"},
			{Name: "AuthzGrant_scope_check", Def: "CHECK ((scope = ANY (ARRAY['global'::text, 'unit'::text, 'subtree'::text, 'self'::text])))"},
			{Name: "AuthzGrant_source_check", Def: "CHECK ((source = ANY (ARRAY['BASELINE'::text, 'MIRROR'::text, 'MANUAL'::text])))"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"AuthzGrant_live_uq\" ON public.\"AuthzGrant\" USING btree (\"employeeId\", permission) WHERE ((\"revokedAt\" IS NULL) AND (source = ANY (ARRAY['BASELINE'::text, 'MIRROR'::text])))",
			"CREATE INDEX \"AuthzGrant_emp\" ON public.\"AuthzGrant\" USING btree (\"employeeId\") WHERE (\"revokedAt\" IS NULL)",
		},
	})
}
