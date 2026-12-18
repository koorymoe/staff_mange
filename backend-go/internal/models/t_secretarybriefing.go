// موديل جدول "SecretaryBriefing" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.

package models

// 🎧 (ع 12-18) «اريده يسويلي ملخصات… طويله مدتها مثلا 40 دقيقه… من يقراها اريده يطول 40 دقيقه
// بدون اخطاء بالكلام»: ملخص كمال الطويل. ينكتب على مراحل (بحث ← خطة ← أقسام)، وكل قسم ينحفظ
// أول ما يخلص، فإذا وگف بالنص (حد الصرف أو انقطاع) يكمل من نفس القسم مو من الصفر.
func init() {
	register(Table{
		Name: "SecretaryBriefing",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true},
			{Name: "ownerId", Type: "text", NotNull: true},
			{Name: "topic", Type: "text", NotNull: true},
			{Name: "title", Type: "text", NotNull: true, Default: "''::text"},
			{Name: "minutes", Type: "integer", NotNull: true},
			{Name: "style", Type: "text", NotNull: true, Default: "'FUSHA'::text"},
			{Name: "status", Type: "text", NotNull: true, Default: "'QUEUED'::text"},
			{Name: "dossier", Type: "text", NotNull: true, Default: "''::text"},
			{Name: "outline", Type: "jsonb", NotNull: true, Default: "'[]'::jsonb"},
			{Name: "sections", Type: "jsonb", NotNull: true, Default: "'[]'::jsonb"},
			{Name: "words", Type: "integer", NotNull: true, Default: "0"},
			{Name: "error", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "updatedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "SecretaryBriefing_ownerId_fkey", Def: "FOREIGN KEY (\"ownerId\") REFERENCES \"Employee\"(id) ON DELETE CASCADE"},
			{Name: "SecretaryBriefing_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "SecretaryBriefing_status_check", Def: "CHECK ((status = ANY (ARRAY['QUEUED'::text, 'RESEARCH'::text, 'PLAN'::text, 'WRITING'::text, 'READY'::text, 'PAUSED'::text, 'FAILED'::text])))"},
			{Name: "SecretaryBriefing_style_check", Def: "CHECK ((style = ANY (ARRAY['FUSHA'::text, 'IRAQI'::text])))"},
			{Name: "SecretaryBriefing_minutes_check", Def: "CHECK (((minutes >= 1) AND (minutes <= 60)))"},
		},
		Indexes: []string{
			"CREATE INDEX \"SecretaryBriefing_owner_idx\" ON public.\"SecretaryBriefing\" USING btree (\"ownerId\", \"createdAt\" DESC)",
		},
	})
}
