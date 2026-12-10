// موديل جدول "PmBoqRate" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🧮 تحليل سعر بند جدول الكميات: كل سطر = مورد (مادة، عمالة، معدة، باطن) بكميته لوحدة البند وسعره.

package models

func init() {
	register(Table{
		Name: "PmBoqRate",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "boqItemId", Type: "text", NotNull: true},
			{Name: "kind", Type: "text", NotNull: true},
			{Name: "description", Type: "text", NotNull: true},
			{Name: "unit", Type: "text", NotNull: true},
			{Name: "qtyPerUnit", Type: "numeric(14,4)", NotNull: true},
			{Name: "rate", Type: "numeric(14,0)", NotNull: true},
			{Name: "wastePct", Type: "numeric(5,2)", NotNull: true, Default: "0"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "archivedAt", Type: "timestamp with time zone"},
			{Name: "archivedById", Type: "text"},
			{Name: "archiveReason", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "PmBoqRate_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmBoqRate_boqItemId_fkey", Def: "FOREIGN KEY (\"boqItemId\") REFERENCES \"PmBoqItem\"(id)"},
			{Name: "PmBoqRate_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmBoqRate_archivedById_fkey", Def: "FOREIGN KEY (\"archivedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "PmBoqRate_kind_check", Def: "CHECK ((kind = ANY (ARRAY['material'::text, 'labor'::text, 'equipment'::text, 'subcontract'::text, 'other'::text])))"},
			{Name: "PmBoqRate_description_check", Def: "CHECK (((char_length(description) >= 2) AND (char_length(description) <= 200)))"},
			{Name: "PmBoqRate_unit_check", Def: "CHECK (((char_length(unit) >= 1) AND (char_length(unit) <= 20)))"},
			{Name: "PmBoqRate_num_check", Def: "CHECK (((\"qtyPerUnit\" > (0)::numeric) AND (rate >= (0)::numeric) AND (\"wastePct\" >= (0)::numeric) AND (\"wastePct\" <= (50)::numeric)))"},
			{Name: "PmBoqRate_archive_check", Def: "CHECK (((\"archivedAt\" IS NULL) OR ((\"archivedById\" IS NOT NULL) AND (char_length(\"archiveReason\") >= 3))))"},
		},
		Indexes: []string{
			"CREATE INDEX \"PmBoqRate_boqItemId_idx\" ON public.\"PmBoqRate\" USING btree (\"boqItemId\")",
		},
	})
}
