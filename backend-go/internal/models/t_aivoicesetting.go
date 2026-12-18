// موديل جدول "AiVoiceSetting" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.

package models

// (ع 12-18) «رقيلي السمع والصوت»: أذن كمال وماتركس وصوتهم يختارهن المالك من شاشة «الصوت»
// بكمال — صف واحد (key = 'main')، وفاضي = الافتراضي (الأذن تلقائية، والصوت من الخادم).
func init() {
	register(Table{
		Name: "AiVoiceSetting",
		Columns: []Column{
			{Name: "key", Type: "text", NotNull: true},
			{Name: "ear", Type: "text", NotNull: true, Default: "''::text"},
			{Name: "voiceId", Type: "text", NotNull: true, Default: "''::text"},
			{Name: "voiceName", Type: "text", NotNull: true, Default: "''::text"},
			{Name: "updatedById", Type: "text"},
			{Name: "updatedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "AiVoiceSetting_key_check", Def: "CHECK ((key = 'main'::text))"},
			{Name: "AiVoiceSetting_pkey", Def: "PRIMARY KEY (key)"},
			{Name: "AiVoiceSetting_updatedById_fkey", Def: "FOREIGN KEY (\"updatedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
		},
	})
}
