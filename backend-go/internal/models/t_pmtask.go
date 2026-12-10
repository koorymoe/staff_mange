// موديل جدول "PmTask" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🗓️ مراحل المشروع وجدوله: وزن كل مرحلة، المخطط مقابل الفعلي، ونسبة الإنجاز — منها ينحسب SPI.

package models

func init() {
	register(Table{
		Name: "PmTask",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "code", Type: "text", NotNull: true},
			{Name: "name", Type: "text", NotNull: true},
			{Name: "weight", Type: "numeric(8,2)", NotNull: true, Default: "1"},
			{Name: "plannedStart", Type: "date", NotNull: true},
			{Name: "plannedEnd", Type: "date", NotNull: true},
			{Name: "actualStart", Type: "date"},
			{Name: "actualEnd", Type: "date"},
			{Name: "progress", Type: "integer", NotNull: true, Default: "0"},
			{Name: "ownerId", Type: "text"},
			{Name: "predecessorId", Type: "text"},
			{Name: "sortOrder", Type: "integer", NotNull: true, Default: "0"},
			{Name: "archivedAt", Type: "timestamp with time zone"},
			{Name: "archivedById", Type: "text"},
			{Name: "archiveReason", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "updatedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "PmTask_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmTask_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmTask_ownerId_fkey", Def: "FOREIGN KEY (\"ownerId\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "PmTask_predecessorId_fkey", Def: "FOREIGN KEY (\"predecessorId\") REFERENCES \"PmTask\"(id) ON DELETE SET NULL"},
			{Name: "PmTask_archivedById_fkey", Def: "FOREIGN KEY (\"archivedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "PmTask_archive_check", Def: "CHECK (((\"archivedAt\" IS NULL) OR ((\"archivedById\" IS NOT NULL) AND (char_length(\"archiveReason\") >= 3))))"},
			{Name: "PmTask_name_check", Def: "CHECK (((char_length(name) >= 2) AND (char_length(name) <= 200)))"},
			{Name: "PmTask_code_check", Def: "CHECK (((char_length(code) >= 1) AND (char_length(code) <= 20)))"},
			{Name: "PmTask_weight_check", Def: "CHECK ((weight > (0)::numeric))"},
			{Name: "PmTask_progress_check", Def: "CHECK (((progress >= 0) AND (progress <= 100)))"},
			{Name: "PmTask_planned_check", Def: "CHECK ((\"plannedEnd\" >= \"plannedStart\"))"},
			{Name: "PmTask_actual_check", Def: "CHECK (((\"actualStart\" IS NULL) OR (\"actualEnd\" IS NULL) OR (\"actualEnd\" >= \"actualStart\")))"},
			{Name: "PmTask_done_check", Def: "CHECK (((progress < 100) OR (\"actualEnd\" IS NOT NULL)))"},
			{Name: "PmTask_pred_check", Def: "CHECK (((\"predecessorId\" IS NULL) OR (\"predecessorId\" <> id)))"},
		},
		Indexes: []string{
			"CREATE INDEX \"PmTask_project_idx\" ON public.\"PmTask\" USING btree (\"projectId\") WHERE (\"archivedAt\" IS NULL)",
		},
	})
}
