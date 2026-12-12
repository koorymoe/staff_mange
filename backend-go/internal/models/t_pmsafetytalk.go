// موديل جدول "PmSafetyTalk" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🦺 مركز القيادة ← توعية السلامة بالموقع (الموجة الثانية ٣٣): كل حديث سلامة قبل الشغل (Toolbox Talk)
// بتاريخه وموضوعه وعدد الحاضرين ومنو قدّمه. ماكو حذف: إلغاء بسبب.

package models

func init() {
	register(Table{
		Name: "PmSafetyTalk",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "heldOn", Type: "date", NotNull: true},
			{Name: "topic", Type: "text", NotNull: true},
			{Name: "attendees", Type: "integer", NotNull: true},
			{Name: "leader", Type: "text", NotNull: true},
			{Name: "note", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "voidedAt", Type: "timestamp with time zone"},
			{Name: "voidedById", Type: "text"},
			{Name: "voidReason", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmSafetyTalk_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmSafetyTalk_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmSafetyTalk_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmSafetyTalk_voidedById_fkey", Def: "FOREIGN KEY (\"voidedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmSafetyTalk_text_check", Def: "CHECK (((char_length(topic) >= 3) AND (char_length(topic) <= 200) AND (char_length(leader) >= 2) AND (char_length(leader) <= 120) AND (attendees >= 1) AND (attendees <= 500)))"},
			{Name: "PmSafetyTalk_void_check", Def: "CHECK (((\"voidedAt\" IS NULL) OR ((\"voidedById\" IS NOT NULL) AND (COALESCE(char_length(\"voidReason\"), 0) >= 3))))"},
		},
		Indexes: []string{
			"CREATE INDEX \"PmSafetyTalk_project_idx\" ON public.\"PmSafetyTalk\" USING btree (\"projectId\", \"heldOn\")",
		},
	})
}
