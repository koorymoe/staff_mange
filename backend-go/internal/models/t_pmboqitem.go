// موديل جدول "PmBoqItem" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 📋 جدول الكميات (BOQ): كلفة البند وسعر بيعه والمنجز منه — منها ينحسب الأساس (BAC) والربح المتوقع.

package models

func init() {
	register(Table{
		Name: "PmBoqItem",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "code", Type: "text", NotNull: true},
			{Name: "section", Type: "text", NotNull: true, Default: "''::text"},
			{Name: "description", Type: "text", NotNull: true},
			{Name: "unit", Type: "text", NotNull: true},
			{Name: "qty", Type: "numeric(14,3)", NotNull: true},
			{Name: "unitCost", Type: "numeric(14,0)", NotNull: true, Default: "0"},
			{Name: "unitPrice", Type: "numeric(14,0)", NotNull: true, Default: "0"},
			{Name: "doneQty", Type: "numeric(14,3)", NotNull: true, Default: "0"},
			{Name: "taskId", Type: "text"},
			{Name: "overheadPct", Type: "numeric(5,2)", NotNull: true, Default: "0"},
			{Name: "profitPct", Type: "numeric(5,2)", NotNull: true, Default: "0"},
			{Name: "archivedAt", Type: "timestamp with time zone"},
			{Name: "archivedById", Type: "text"},
			{Name: "archiveReason", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "updatedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "PmBoqItem_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmBoqItem_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmBoqItem_taskId_fkey", Def: "FOREIGN KEY (\"taskId\") REFERENCES \"PmTask\"(id) ON DELETE SET NULL"},
			{Name: "PmBoqItem_archivedById_fkey", Def: "FOREIGN KEY (\"archivedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "PmBoqItem_archive_check", Def: "CHECK (((\"archivedAt\" IS NULL) OR ((\"archivedById\" IS NOT NULL) AND (char_length(\"archiveReason\") >= 3))))"},
			{Name: "PmBoqItem_description_check", Def: "CHECK (((char_length(description) >= 2) AND (char_length(description) <= 500)))"},
			{Name: "PmBoqItem_unit_check", Def: "CHECK (((char_length(unit) >= 1) AND (char_length(unit) <= 20)))"},
			{Name: "PmBoqItem_code_check", Def: "CHECK (((char_length(code) >= 1) AND (char_length(code) <= 30)))"},
			{Name: "PmBoqItem_markup_check", Def: "CHECK (((\"overheadPct\" >= (0)::numeric) AND (\"overheadPct\" <= (100)::numeric) AND (\"profitPct\" >= (0)::numeric) AND (\"profitPct\" <= (100)::numeric)))"},
			{Name: "PmBoqItem_qty_check", Def: "CHECK (((qty > (0)::numeric) AND (\"doneQty\" >= (0)::numeric) AND (\"unitCost\" >= (0)::numeric) AND (\"unitPrice\" >= (0)::numeric)))"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"PmBoqItem_code_uq\" ON public.\"PmBoqItem\" USING btree (\"projectId\", code) WHERE (\"archivedAt\" IS NULL)",
		},
	})
}
