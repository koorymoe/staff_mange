// موديل جدول "PmDrawing" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 📐 مركز القيادة ← سجل المخططات (12-11، الموجة الثانية ٣٠): كل مخطط تنفيذي بالمشروع برقمه (A-101)
// واختصاصه وعنوانه. المراجعات (A، B، C…) بجدول PmDrawingRev، والأحدث هي المعتمدة بالموقع. يختلف عن
// «سيت المخططات» (تصاميم البيع): هذا سجل الوثائق المرسلة للتنفيذ. ماكو حذف: سحب المخطط بسبب.

package models

func init() {
	register(Table{
		Name: "PmDrawing",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "number", Type: "text", NotNull: true},
			{Name: "discipline", Type: "text", NotNull: true},
			{Name: "title", Type: "text", NotNull: true},
			{Name: "scale", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "retiredAt", Type: "timestamp with time zone"},
			{Name: "retiredById", Type: "text"},
			{Name: "retireReason", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmDrawing_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmDrawing_number_key", Def: "UNIQUE (\"projectId\", number)"},
			{Name: "PmDrawing_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmDrawing_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmDrawing_retiredById_fkey", Def: "FOREIGN KEY (\"retiredById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmDrawing_discipline_check", Def: "CHECK ((discipline = ANY (ARRAY['architectural'::text, 'structural'::text, 'electrical'::text, 'mechanical'::text, 'plumbing'::text, 'fire'::text, 'low_current'::text, 'solar'::text, 'civil'::text, 'landscape'::text, 'shop'::text, 'other'::text])))"},
			{Name: "PmDrawing_text_check", Def: "CHECK (((char_length(number) >= 1) AND (char_length(number) <= 40) AND (char_length(title) >= 3) AND (char_length(title) <= 200) AND ((scale IS NULL) OR (char_length(scale) <= 20))))"},
			{Name: "PmDrawing_retire_check", Def: "CHECK (((\"retiredAt\" IS NULL) OR ((\"retiredById\" IS NOT NULL) AND (COALESCE(char_length(\"retireReason\"), 0) >= 3))))"},
		},
	})
}
