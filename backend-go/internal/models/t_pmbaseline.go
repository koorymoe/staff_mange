// موديل جدول "PmBaseline" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 📌 مركز القيادة ← خط الأساس (12-10، المرحلة د): نسخة مجمّدة من الجدول الزمني (مثلاً عند توقيع العقد) — ما تتعدل ولا تنحذف، والجديدة تنضاف برقم.

package models

func init() {
	register(Table{
		Name: "PmBaseline",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "seq", Type: "integer", NotNull: true},
			{Name: "label", Type: "text", NotNull: true},
			{Name: "note", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "PmBaseline_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmBaseline_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmBaseline_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmBaseline_label_check", Def: "CHECK (((char_length(label) >= 2) AND (char_length(label) <= 120)))"},
			{Name: "PmBaseline_seq_check", Def: "CHECK ((seq >= 1))"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"PmBaseline_seq_uq\" ON public.\"PmBaseline\" USING btree (\"projectId\", seq)",
		},
	})
}
