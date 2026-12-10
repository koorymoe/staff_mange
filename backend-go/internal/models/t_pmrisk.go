// موديل جدول "PmRisk" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// ⚠️ المخاطر والمشاكل: الاحتمال × الأثر، المسؤول، والمعالجة — والعالية تطلع إنذار.

package models

func init() {
	register(Table{
		Name: "PmRisk",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "kind", Type: "text", NotNull: true, Default: "'risk'::text"},
			{Name: "title", Type: "text", NotNull: true},
			{Name: "detail", Type: "text"},
			{Name: "probability", Type: "integer", NotNull: true, Default: "3"},
			{Name: "impact", Type: "integer", NotNull: true, Default: "3"},
			{Name: "ownerId", Type: "text"},
			{Name: "mitigation", Type: "text"},
			{Name: "dueDate", Type: "date"},
			{Name: "status", Type: "text", NotNull: true, Default: "'open'::text"},
			{Name: "closedAt", Type: "timestamp with time zone"},
			{Name: "closedById", Type: "text"},
			{Name: "closeNote", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "updatedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "PmRisk_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmRisk_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmRisk_ownerId_fkey", Def: "FOREIGN KEY (\"ownerId\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "PmRisk_closedById_fkey", Def: "FOREIGN KEY (\"closedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "PmRisk_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmRisk_title_check", Def: "CHECK (((char_length(title) >= 3) AND (char_length(title) <= 200)))"},
			{Name: "PmRisk_kind_check", Def: "CHECK ((kind = ANY (ARRAY['risk'::text, 'issue'::text])))"},
			{Name: "PmRisk_status_check", Def: "CHECK ((status = ANY (ARRAY['open'::text, 'closed'::text])))"},
			{Name: "PmRisk_score_check", Def: "CHECK (((probability >= 1) AND (probability <= 5) AND (impact >= 1) AND (impact <= 5)))"},
			{Name: "PmRisk_closed_check", Def: "CHECK (((status = 'open'::text) OR ((\"closedAt\" IS NOT NULL) AND (\"closedById\" IS NOT NULL) AND (char_length(\"closeNote\") >= 3))))"},
		},
		Indexes: []string{
			"CREATE INDEX \"PmRisk_project_idx\" ON public.\"PmRisk\" USING btree (\"projectId\") WHERE (status = 'open'::text)",
		},
	})
}
