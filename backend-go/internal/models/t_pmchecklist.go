// موديل جدول "PmChecklist" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// ✅ مركز القيادة ← قوائم فحص الجودة (ITP) لكل اختصاص (12-11، الموجة الثانية ١٨): قالب برمز QC-NNN
// وبنوده (PmChecklistItem). طلب الفحص بسجل الموقع ياخذ نسخة من البنود (PmInspectionCheck)، فتعديل
// القالب بعدين ما يغيّر فحصاً سابقاً. ماكو حذف: إيقاف القالب أو البند بسبب.

package models

func init() {
	register(Table{
		Name: "PmChecklist",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "code", Type: "text", NotNull: true},
			{Name: "trade", Type: "text", NotNull: true},
			{Name: "title", Type: "text", NotNull: true},
			{Name: "note", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "updatedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "retiredAt", Type: "timestamp with time zone"},
			{Name: "retiredById", Type: "text"},
			{Name: "retireReason", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmChecklist_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmChecklist_code_key", Def: "UNIQUE (code)"},
			{Name: "PmChecklist_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmChecklist_retiredById_fkey", Def: "FOREIGN KEY (\"retiredById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmChecklist_trade_check", Def: "CHECK ((trade = ANY (ARRAY['general'::text, 'civil'::text, 'electrical'::text, 'solar'::text, 'mechanical'::text, 'plumbing'::text, 'finishing'::text, 'steel'::text, 'supplier'::text, 'other'::text])))"},
			{Name: "PmChecklist_title_check", Def: "CHECK (((char_length(title) >= 3) AND (char_length(title) <= 160)))"},
			{Name: "PmChecklist_retire_check", Def: "CHECK (((\"retiredAt\" IS NULL) OR ((\"retiredById\" IS NOT NULL) AND (COALESCE(char_length(\"retireReason\"), 0) >= 3))))"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"PmChecklist_title_uq\" ON public.\"PmChecklist\" USING btree (trade, title) WHERE (\"retiredAt\" IS NULL)",
		},
	})
}
