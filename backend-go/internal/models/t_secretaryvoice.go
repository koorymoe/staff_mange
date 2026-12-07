// موديل جدول "SecretaryVoice" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.

package models

// (دازاي 12-07) 🗣️ «من اطلب منه يحچي وياي صوت يحچي»: وضع الصوت لكل مدير —
// يتشغّل من يطلب «احچي وياي بالصوت» ويضل لحد ما يگول «بس كتابة» أو يطفيه بالزر.
func init() {
	register(Table{
		Name: "SecretaryVoice",
		Columns: []Column{
			{Name: "employeeId", Type: "text", NotNull: true},
			{Name: "voiceMode", Type: "boolean", NotNull: true, Default: "false"},
			{Name: "updatedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "SecretaryVoice_employeeId_fkey", Def: "FOREIGN KEY (\"employeeId\") REFERENCES \"Employee\"(id) ON DELETE CASCADE"},
			{Name: "SecretaryVoice_pkey", Def: "PRIMARY KEY (\"employeeId\")"},
		},
	})
}
