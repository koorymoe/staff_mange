// موديل جدول "PermissionTarget" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
//
// (ع 12-16) «اريد احدد الموظفين الي ينطيهم مهام»: صاحب صلاحية توجيه (أولها
// extra_tasks_assign) يتحدد نطاقه — منو يكدر يوجّهلهم. الصف = نطاق واحد:
//   - DIVISION إدارة كاملة بوحداتها · UNIT وحدة · ROLE دور وظيفي — ديناميكية:
//     الي ينضم للوحدة أو ياخذ الدور يدخل بالنطاق وحده، والي يطلع يطلع.
//   - EMPLOYEE موظف بالاسم.
//
// ماكو صفوف لنفس (الموظف، الصلاحية) = الشركة كلها — نفس السلوك قبل الميزة، حتى
// ما ينقص شغل أحد بالتحديث. الأدمن والمالك ما ينطبق عليهم نطاق.
// كل تغيير بالنطاق ينكتب بـ"PermissionAuditLog" (action = SCOPE).

package models

func init() {
	register(Table{
		Name: "PermissionTarget",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "gen_random_uuid()"},
			{Name: "employeeId", Type: "text", NotNull: true},
			{Name: "permission", Type: "text", NotNull: true},
			{Name: "kind", Type: "text", NotNull: true},
			{Name: "targetId", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "createdById", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PermissionTarget_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PermissionTarget_employeeId_fkey", Def: "FOREIGN KEY (\"employeeId\") REFERENCES \"Employee\"(id) ON DELETE CASCADE"},
			{Name: "PermissionTarget_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "PermissionTarget_kind_check", Def: "CHECK ((kind = ANY (ARRAY['DIVISION'::text, 'UNIT'::text, 'ROLE'::text, 'EMPLOYEE'::text])))"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"PermissionTarget_uq\" ON public.\"PermissionTarget\" USING btree (\"employeeId\", permission, kind, \"targetId\")",
		},
	})
}
