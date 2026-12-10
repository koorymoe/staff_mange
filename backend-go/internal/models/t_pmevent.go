// موديل جدول "PmEvent" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🕓 سجل المشروع: كل حركة منو سواها ومتى — ينكتب بنفس معاملة التعديل.

package models

func init() {
	register(Table{
		Name: "PmEvent",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "actorId", Type: "text", NotNull: true},
			{Name: "action", Type: "text", NotNull: true},
			{Name: "detail", Type: "text", NotNull: true, Default: "''::text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "PmEvent_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmEvent_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmEvent_actorId_fkey", Def: "FOREIGN KEY (\"actorId\") REFERENCES \"Employee\"(id)"},
			{Name: "PmEvent_action_check", Def: "CHECK (((char_length(action) >= 2) AND (char_length(action) <= 80)))"},
		},
		Indexes: []string{
			"CREATE INDEX \"PmEvent_project_idx\" ON public.\"PmEvent\" USING btree (\"projectId\", \"createdAt\" DESC)",
		},
	})
}
