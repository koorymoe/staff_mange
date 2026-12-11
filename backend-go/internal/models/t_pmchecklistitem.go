// موديل جدول "PmChecklistItem" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// ✅ بنود قالب فحص الجودة (الموجة الثانية ١٨). holdPoint = نقطة توقف: لازم تنفحص فعلاً (ما تقبل «لا ينطبق»).
// البند ما ينحذف: يتوقف بسبب، ورقمه يبقى محجوزاً.

package models

func init() {
	register(Table{
		Name: "PmChecklistItem",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "checklistId", Type: "text", NotNull: true},
			{Name: "seq", Type: "integer", NotNull: true},
			{Name: "text", Type: "text", NotNull: true},
			{Name: "holdPoint", Type: "boolean", NotNull: true, Default: "false"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "retiredAt", Type: "timestamp with time zone"},
			{Name: "retiredById", Type: "text"},
			{Name: "retireReason", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmChecklistItem_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmChecklistItem_seq_key", Def: "UNIQUE (\"checklistId\", seq)"},
			{Name: "PmChecklistItem_checklistId_fkey", Def: "FOREIGN KEY (\"checklistId\") REFERENCES \"PmChecklist\"(id)"},
			{Name: "PmChecklistItem_retiredById_fkey", Def: "FOREIGN KEY (\"retiredById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmChecklistItem_seq_check", Def: "CHECK ((seq >= 1))"},
			{Name: "PmChecklistItem_text_check", Def: "CHECK (((char_length(text) >= 3) AND (char_length(text) <= 300)))"},
			{Name: "PmChecklistItem_retire_check", Def: "CHECK (((\"retiredAt\" IS NULL) OR ((\"retiredById\" IS NOT NULL) AND (COALESCE(char_length(\"retireReason\"), 0) >= 3))))"},
		},
	})
}
