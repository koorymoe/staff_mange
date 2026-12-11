// موديل جدول "PmMeasure" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 📏 مركز القيادة ← كشوف الذرعة (12-11، الموجة الثانية ١٤): المنجز بكل بند ينحسب من قياسات
// الموقع (العدد × الطول × العرض × الارتفاع) بدل رقم يدوي. القياس يبدأ مسودة، ويعتمده شخص غير
// اللي قاسه (القاعدة تمنع العكس)، والمعتمد يضيف لمنجز البند بنفس المعاملة. ماكو حذف: إلغاء بسبب.

package models

func init() {
	register(Table{
		Name: "PmMeasure",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "boqItemId", Type: "text", NotNull: true},
			{Name: "measDate", Type: "date", NotNull: true},
			{Name: "location", Type: "text", NotNull: true},
			{Name: "count", Type: "numeric(14,3)", NotNull: true, Default: "1"},
			{Name: "length", Type: "numeric(14,3)"},
			{Name: "width", Type: "numeric(14,3)"},
			{Name: "height", Type: "numeric(14,3)"},
			{Name: "qty", Type: "numeric(14,3)", NotNull: true},
			{Name: "note", Type: "text"},
			{Name: "status", Type: "text", NotNull: true, Default: "'draft'::text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "decidedById", Type: "text"},
			{Name: "decidedAt", Type: "timestamp with time zone"},
			{Name: "decisionNote", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "updatedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "PmMeasure_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmMeasure_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmMeasure_boqItemId_fkey", Def: "FOREIGN KEY (\"boqItemId\") REFERENCES \"PmBoqItem\"(id)"},
			{Name: "PmMeasure_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmMeasure_decidedById_fkey", Def: "FOREIGN KEY (\"decidedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmMeasure_location_check", Def: "CHECK (((char_length(location) >= 2) AND (char_length(location) <= 200)))"},
			{Name: "PmMeasure_status_check", Def: "CHECK ((status = ANY (ARRAY['draft'::text, 'approved'::text, 'rejected'::text, 'voided'::text])))"},
			{Name: "PmMeasure_dims_check", Def: "CHECK (((count > (0)::numeric) AND (qty > (0)::numeric) AND ((length IS NULL) OR (length > (0)::numeric)) AND ((width IS NULL) OR (width > (0)::numeric)) AND ((height IS NULL) OR (height > (0)::numeric))))"},
			{Name: "PmMeasure_decided_check", Def: "CHECK (((status = 'draft'::text) OR ((\"decidedById\" IS NOT NULL) AND (\"decidedAt\" IS NOT NULL))))"},
			{Name: "PmMeasure_four_eyes_check", Def: "CHECK (((status <> 'approved'::text) OR (\"decidedById\" <> \"createdById\")))"},
			{Name: "PmMeasure_reason_check", Def: "CHECK (((status <> ALL (ARRAY['rejected'::text, 'voided'::text])) OR (char_length(\"decisionNote\") >= 3)))"},
		},
		Indexes: []string{
			"CREATE INDEX \"PmMeasure_item_idx\" ON public.\"PmMeasure\" USING btree (\"boqItemId\", status)",
		},
	})
}
