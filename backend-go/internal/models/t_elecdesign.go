// موديل جدول "ElecDesign" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// ⚡ تصميم الكهرباء (12-10 بطلب دازاي) — ثمان فقرات، كل رقم محسوب ويدوي، والمساعد يقترح بس.

package models

func init() {
	register(Table{
		Name: "ElecDesign",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "code", Type: "text", NotNull: true},
			{Name: "title", Type: "text", NotNull: true},
			{Name: "projectId", Type: "text"},
			{Name: "planSetId", Type: "text"},
			{Name: "designerId", Type: "text", NotNull: true},
			{Name: "inputs", Type: "jsonb", NotNull: true, Default: "'{}'::jsonb"},
			{Name: "overrides", Type: "jsonb", NotNull: true, Default: "'{}'::jsonb"},
			{Name: "snapshot", Type: "jsonb"},
			{Name: "status", Type: "text", NotNull: true, Default: "'draft'::text"},
			{Name: "submittedAt", Type: "timestamp with time zone"},
			{Name: "reviewedById", Type: "text"},
			{Name: "reviewedAt", Type: "timestamp with time zone"},
			{Name: "reviewNote", Type: "text"},
			{Name: "archivedAt", Type: "timestamp with time zone"},
			{Name: "archivedById", Type: "text"},
			{Name: "archiveReason", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "updatedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "ElecDesign_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "ElecDesign_code_key", Def: "UNIQUE (code)"},
			{Name: "ElecDesign_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"Project\"(id) ON DELETE SET NULL"},
			{Name: "ElecDesign_planSetId_fkey", Def: "FOREIGN KEY (\"planSetId\") REFERENCES \"PlanSet\"(id) ON DELETE SET NULL"},
			{Name: "ElecDesign_designerId_fkey", Def: "FOREIGN KEY (\"designerId\") REFERENCES \"Employee\"(id)"},
			{Name: "ElecDesign_reviewedById_fkey", Def: "FOREIGN KEY (\"reviewedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "ElecDesign_archivedById_fkey", Def: "FOREIGN KEY (\"archivedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "ElecDesign_status_check", Def: "CHECK ((status = ANY (ARRAY['draft'::text, 'review'::text, 'approved'::text, 'returned'::text])))"},
			{Name: "ElecDesign_title_check", Def: "CHECK (((char_length(title) >= 2) AND (char_length(title) <= 200)))"},
			{Name: "ElecDesign_inputs_check", Def: "CHECK ((jsonb_typeof(inputs) = 'object'::text))"},
			{Name: "ElecDesign_overrides_check", Def: "CHECK ((jsonb_typeof(overrides) = 'object'::text))"},
			{Name: "ElecDesign_reviewer_check", Def: "CHECK (((\"reviewedById\" IS NULL) OR (\"reviewedById\" <> \"designerId\")))"},
			{Name: "ElecDesign_archive_check", Def: "CHECK (((\"archivedAt\" IS NULL) OR ((\"archivedById\" IS NOT NULL) AND (char_length(\"archiveReason\") >= 3))))"},
		},
		Indexes: []string{
			"CREATE INDEX \"ElecDesign_designer_idx\" ON public.\"ElecDesign\" USING btree (\"designerId\") WHERE (\"archivedAt\" IS NULL)",
			"CREATE INDEX \"ElecDesign_status_idx\" ON public.\"ElecDesign\" USING btree (status) WHERE (\"archivedAt\" IS NULL)",
		},
	})
}
