// موديل جدول "ElecSuggestion" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🤖 اقتراحات مساعد تصميم الكهرباء — ينحفظ كل اقتراح ومنو قبله أو تجاهله.

package models

func init() {
	register(Table{
		Name: "ElecSuggestion",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "designId", Type: "text", NotNull: true},
			{Name: "section", Type: "text", NotNull: true},
			{Name: "code", Type: "text", NotNull: true},
			{Name: "level", Type: "text", NotNull: true},
			{Name: "text", Type: "text", NotNull: true},
			{Name: "why", Type: "text", NotNull: true},
			{Name: "apply", Type: "jsonb"},
			{Name: "decision", Type: "text", NotNull: true, Default: "'pending'::text"},
			{Name: "decidedById", Type: "text"},
			{Name: "decidedAt", Type: "timestamp with time zone"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "ElecSuggestion_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "ElecSuggestion_designId_fkey", Def: "FOREIGN KEY (\"designId\") REFERENCES \"ElecDesign\"(id)"},
			{Name: "ElecSuggestion_decidedById_fkey", Def: "FOREIGN KEY (\"decidedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "ElecSuggestion_level_check", Def: "CHECK ((level = ANY (ARRAY['info'::text, 'warn'::text, 'danger'::text])))"},
			{Name: "ElecSuggestion_decision_check", Def: "CHECK ((decision = ANY (ARRAY['pending'::text, 'accepted'::text, 'ignored'::text, 'stale'::text])))"},
		},
		Indexes: []string{
			"CREATE INDEX \"ElecSuggestion_design_idx\" ON public.\"ElecSuggestion\" USING btree (\"designId\")",
		},
	})
}
