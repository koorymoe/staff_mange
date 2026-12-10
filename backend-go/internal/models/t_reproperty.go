// موديل جدول "ReProperty" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🏢 مركز القيادة ← إدارة عقارات الغير (12-10): العقار اللي نديره لمالكه — المالك، العنوان، ونسبة أتعاب الإدارة. ماكو حذف.

package models

func init() {
	register(Table{
		Name: "ReProperty",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "code", Type: "text", NotNull: true},
			{Name: "name", Type: "text", NotNull: true},
			{Name: "kind", Type: "text", NotNull: true, Default: "'residential'::text"},
			{Name: "ownerName", Type: "text", NotNull: true},
			{Name: "ownerPhone", Type: "text"},
			{Name: "customerId", Type: "text"},
			{Name: "address", Type: "text"},
			{Name: "mgmtFeePct", Type: "numeric(5,2)", NotNull: true, Default: "0"},
			{Name: "notes", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "archivedAt", Type: "timestamp with time zone"},
			{Name: "archivedById", Type: "text"},
			{Name: "archiveReason", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "updatedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "ReProperty_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "ReProperty_code_key", Def: "UNIQUE (code)"},
			{Name: "ReProperty_customerId_fkey", Def: "FOREIGN KEY (\"customerId\") REFERENCES \"Customer\"(id) ON DELETE SET NULL"},
			{Name: "ReProperty_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "ReProperty_archivedById_fkey", Def: "FOREIGN KEY (\"archivedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "ReProperty_archive_check", Def: "CHECK (((\"archivedAt\" IS NULL) OR ((\"archivedById\" IS NOT NULL) AND (char_length(\"archiveReason\") >= 3))))"},
			{Name: "ReProperty_name_check", Def: "CHECK (((char_length(name) >= 2) AND (char_length(name) <= 200)))"},
			{Name: "ReProperty_ownerName_check", Def: "CHECK (((char_length(\"ownerName\") >= 2) AND (char_length(\"ownerName\") <= 200)))"},
			{Name: "ReProperty_kind_check", Def: "CHECK ((kind = ANY (ARRAY['residential'::text, 'commercial'::text, 'mixed'::text, 'land'::text, 'other'::text])))"},
			{Name: "ReProperty_fee_check", Def: "CHECK (((\"mgmtFeePct\" >= (0)::numeric) AND (\"mgmtFeePct\" <= (50)::numeric)))"},
		},
	})
}
