// موديل جدول "PmParty" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🤝 المقاولين الثانويين والموردين: دليل واحد للشركة — منو، شنو اختصاصه، وشلون نوصله. ماكو حذف.

package models

func init() {
	register(Table{
		Name: "PmParty",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "name", Type: "text", NotNull: true},
			{Name: "trade", Type: "text", NotNull: true, Default: "'general'::text"},
			{Name: "phone", Type: "text"},
			{Name: "note", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "archivedAt", Type: "timestamp with time zone"},
			{Name: "archivedById", Type: "text"},
			{Name: "archiveReason", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "updatedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "PmParty_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmParty_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmParty_archivedById_fkey", Def: "FOREIGN KEY (\"archivedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "PmParty_archive_check", Def: "CHECK (((\"archivedAt\" IS NULL) OR ((\"archivedById\" IS NOT NULL) AND (char_length(\"archiveReason\") >= 3))))"},
			{Name: "PmParty_name_check", Def: "CHECK (((char_length(name) >= 2) AND (char_length(name) <= 200)))"},
			{Name: "PmParty_trade_check", Def: "CHECK ((trade = ANY (ARRAY['general'::text, 'civil'::text, 'electrical'::text, 'solar'::text, 'mechanical'::text, 'plumbing'::text, 'finishing'::text, 'steel'::text, 'supplier'::text, 'other'::text])))"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"PmParty_name_uq\" ON public.\"PmParty\" USING btree (lower(name)) WHERE (\"archivedAt\" IS NULL)",
		},
	})
}
