// موديل جدول "PmDrawingRev" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 📐 مركز القيادة ← مراجعات المخططات (12-11، الموجة الثانية ٣٠): كل إصدار لمخطط (A، B، C أو 0، 1، 2)
// بترتيب ord يزيد، وغرضه (للمراجعة، للتنفيذ، كما نُفّذ، للعلم، للمناقصة) وتاريخ إصداره ووصف التغيير.
// الأحدث غير الملغاة = المعتمدة. ماكو حذف: إلغاء بسبب، ورمزها يرجع متاحاً.

package models

func init() {
	register(Table{
		Name: "PmDrawingRev",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "drawingId", Type: "text", NotNull: true},
			{Name: "rev", Type: "text", NotNull: true},
			{Name: "ord", Type: "integer", NotNull: true},
			{Name: "purpose", Type: "text", NotNull: true},
			{Name: "issuedOn", Type: "date", NotNull: true},
			{Name: "note", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "voidedAt", Type: "timestamp with time zone"},
			{Name: "voidedById", Type: "text"},
			{Name: "voidReason", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmDrawingRev_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmDrawingRev_ord_key", Def: "UNIQUE (\"drawingId\", ord)"},
			{Name: "PmDrawingRev_drawingId_fkey", Def: "FOREIGN KEY (\"drawingId\") REFERENCES \"PmDrawing\"(id)"},
			{Name: "PmDrawingRev_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmDrawingRev_voidedById_fkey", Def: "FOREIGN KEY (\"voidedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmDrawingRev_purpose_check", Def: "CHECK ((purpose = ANY (ARRAY['review'::text, 'construction'::text, 'as_built'::text, 'info'::text, 'tender'::text])))"},
			{Name: "PmDrawingRev_text_check", Def: "CHECK (((ord >= 1) AND (char_length(rev) >= 1) AND (char_length(rev) <= 6) AND ((note IS NULL) OR (char_length(note) <= 500))))"},
			{Name: "PmDrawingRev_void_check", Def: "CHECK (((\"voidedAt\" IS NULL) OR ((\"voidedById\" IS NOT NULL) AND (COALESCE(char_length(\"voidReason\"), 0) >= 3))))"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"PmDrawingRev_rev_uq\" ON public.\"PmDrawingRev\" USING btree (\"drawingId\", rev) WHERE (\"voidedAt\" IS NULL)",
		},
	})
}
