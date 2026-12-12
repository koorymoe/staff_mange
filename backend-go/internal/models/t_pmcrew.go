// موديل جدول "PmCrew" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 👷 مركز القيادة ← الفرق (12-12، الموجة الثانية ٣٦): فرق الشركة وفرق مقاولي الباطن اللي تتوزع على
// المواقع، باسم وحجم معتاد واختصاص اختياري. فرقة الباطن مربوطة بسجل المقاولين. ماكو حذف: إيقاف بسبب.

package models

func init() {
	register(Table{
		Name: "PmCrew",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "name", Type: "text", NotNull: true},
			{Name: "kind", Type: "text", NotNull: true},
			{Name: "partyId", Type: "text"},
			{Name: "discipline", Type: "text"},
			{Name: "leader", Type: "text"},
			{Name: "size", Type: "integer", NotNull: true},
			{Name: "note", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "retiredAt", Type: "timestamp with time zone"},
			{Name: "retiredById", Type: "text"},
			{Name: "retireReason", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmCrew_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmCrew_partyId_fkey", Def: "FOREIGN KEY (\"partyId\") REFERENCES \"PmParty\"(id)"},
			{Name: "PmCrew_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmCrew_retiredById_fkey", Def: "FOREIGN KEY (\"retiredById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmCrew_kind_check", Def: "CHECK ((kind = ANY (ARRAY['internal'::text, 'subcontractor'::text])))"},
			{Name: "PmCrew_party_check", Def: "CHECK (((kind = 'subcontractor'::text) = (\"partyId\" IS NOT NULL)))"},
			{Name: "PmCrew_text_check", Def: "CHECK (((char_length(name) >= 2) AND (char_length(name) <= 80) AND (size >= 1) AND (size <= 200) AND ((leader IS NULL) OR (char_length(leader) <= 120))))"},
			{Name: "PmCrew_retire_check", Def: "CHECK (((\"retiredAt\" IS NULL) OR ((\"retiredById\" IS NOT NULL) AND (COALESCE(char_length(\"retireReason\"), 0) >= 3))))"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"PmCrew_name_active_key\" ON public.\"PmCrew\" USING btree (name) WHERE (\"retiredAt\" IS NULL)",
		},
	})
}
