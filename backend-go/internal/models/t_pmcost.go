// موديل جدول "PmCost" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 💸 الكلفة الفعلية (AC): كل مصروف على المشروع بفئته. ماكو حذف — إلغاء بسبب.

package models

func init() {
	register(Table{
		Name: "PmCost",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "spentOn", Type: "date", NotNull: true},
			{Name: "category", Type: "text", NotNull: true},
			{Name: "description", Type: "text", NotNull: true},
			{Name: "amount", Type: "numeric(14,0)", NotNull: true},
			{Name: "vendor", Type: "text"},
			{Name: "boqItemId", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "voidedAt", Type: "timestamp with time zone"},
			{Name: "voidedById", Type: "text"},
			{Name: "voidReason", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "PmCost_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmCost_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmCost_boqItemId_fkey", Def: "FOREIGN KEY (\"boqItemId\") REFERENCES \"PmBoqItem\"(id) ON DELETE SET NULL"},
			{Name: "PmCost_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmCost_voidedById_fkey", Def: "FOREIGN KEY (\"voidedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "PmCost_description_check", Def: "CHECK (((char_length(description) >= 2) AND (char_length(description) <= 300)))"},
			{Name: "PmCost_category_check", Def: "CHECK ((category = ANY (ARRAY['material'::text, 'labor'::text, 'equipment'::text, 'subcontract'::text, 'transport'::text, 'overhead'::text, 'other'::text])))"},
			{Name: "PmCost_amount_check", Def: "CHECK ((amount > (0)::numeric))"},
			{Name: "PmCost_void_check", Def: "CHECK (((\"voidedAt\" IS NULL) OR ((\"voidedById\" IS NOT NULL) AND (char_length(\"voidReason\") >= 3))))"},
		},
		Indexes: []string{
			"CREATE INDEX \"PmCost_project_idx\" ON public.\"PmCost\" USING btree (\"projectId\") WHERE (\"voidedAt\" IS NULL)",
		},
	})
}
