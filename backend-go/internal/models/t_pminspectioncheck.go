// موديل جدول "PmInspectionCheck" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// ✅ بنود فحص فعلي (الموجة الثانية ١٨): نسخة من بنود القالب وقت ربطه بطلب الفحص (PmSiteItem نوع inspection)،
// وكل بند نتيجته مطابق/غير مطابق/لا ينطبق. غير المطابق يحتاج ملاحظة، ونقطة التوقف ما تقبل «لا ينطبق».
// الطلب ما يتسكر «مقبول» إلا وكل بنوده مفحوصة وماكو غير مطابق (بالخدمة تحت قفل المشروع).

package models

func init() {
	register(Table{
		Name: "PmInspectionCheck",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "siteItemId", Type: "text", NotNull: true},
			{Name: "checklistId", Type: "text", NotNull: true},
			{Name: "checklistItemId", Type: "text", NotNull: true},
			{Name: "seq", Type: "integer", NotNull: true},
			{Name: "text", Type: "text", NotNull: true},
			{Name: "holdPoint", Type: "boolean", NotNull: true},
			{Name: "result", Type: "text"},
			{Name: "note", Type: "text"},
			{Name: "checkedById", Type: "text"},
			{Name: "checkedAt", Type: "timestamp with time zone"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "PmInspectionCheck_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmInspectionCheck_seq_key", Def: "UNIQUE (\"siteItemId\", seq)"},
			{Name: "PmInspectionCheck_item_key", Def: "UNIQUE (\"siteItemId\", \"checklistItemId\")"},
			{Name: "PmInspectionCheck_siteItemId_fkey", Def: "FOREIGN KEY (\"siteItemId\") REFERENCES \"PmSiteItem\"(id)"},
			{Name: "PmInspectionCheck_checklistId_fkey", Def: "FOREIGN KEY (\"checklistId\") REFERENCES \"PmChecklist\"(id)"},
			{Name: "PmInspectionCheck_checklistItemId_fkey", Def: "FOREIGN KEY (\"checklistItemId\") REFERENCES \"PmChecklistItem\"(id)"},
			{Name: "PmInspectionCheck_checkedById_fkey", Def: "FOREIGN KEY (\"checkedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmInspectionCheck_seq_check", Def: "CHECK ((seq >= 1))"},
			{Name: "PmInspectionCheck_text_check", Def: "CHECK (((char_length(text) >= 3) AND (char_length(text) <= 300)))"},
			{Name: "PmInspectionCheck_result_check", Def: "CHECK (((result IS NULL) OR (result = ANY (ARRAY['pass'::text, 'fail'::text, 'na'::text]))))"},
			{Name: "PmInspectionCheck_checked_check", Def: "CHECK ((((result IS NULL) = (\"checkedAt\" IS NULL)) AND ((result IS NULL) = (\"checkedById\" IS NULL))))"},
			{Name: "PmInspectionCheck_hold_check", Def: "CHECK (((result IS NULL) OR (result <> 'na'::text) OR (NOT \"holdPoint\")))"},
			{Name: "PmInspectionCheck_fail_note_check", Def: "CHECK (((result IS NULL) OR (result <> 'fail'::text) OR (COALESCE(char_length(note), 0) >= 3)))"},
		},
	})
}
