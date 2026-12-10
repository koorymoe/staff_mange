// موديل جدول "ReUnit" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🚪 وحدات العقار: شقة، محل، مكتب… — الإيجار المطلوب، والمشغولة تنعرف من عقد الإيجار الفعّال.

package models

func init() {
	register(Table{
		Name: "ReUnit",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "propertyId", Type: "text", NotNull: true},
			{Name: "code", Type: "text", NotNull: true},
			{Name: "kind", Type: "text", NotNull: true, Default: "'apartment'::text"},
			{Name: "area", Type: "numeric(10,2)"},
			{Name: "rooms", Type: "integer"},
			{Name: "askingRent", Type: "numeric(14,0)", NotNull: true, Default: "0"},
			{Name: "notes", Type: "text"},
			{Name: "archivedAt", Type: "timestamp with time zone"},
			{Name: "archivedById", Type: "text"},
			{Name: "archiveReason", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "updatedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "ReUnit_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "ReUnit_propertyId_fkey", Def: "FOREIGN KEY (\"propertyId\") REFERENCES \"ReProperty\"(id)"},
			{Name: "ReUnit_archivedById_fkey", Def: "FOREIGN KEY (\"archivedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "ReUnit_archive_check", Def: "CHECK (((\"archivedAt\" IS NULL) OR ((\"archivedById\" IS NOT NULL) AND (char_length(\"archiveReason\") >= 3))))"},
			{Name: "ReUnit_code_check", Def: "CHECK (((char_length(code) >= 1) AND (char_length(code) <= 30)))"},
			{Name: "ReUnit_kind_check", Def: "CHECK ((kind = ANY (ARRAY['apartment'::text, 'house'::text, 'shop'::text, 'office'::text, 'warehouse'::text, 'floor'::text, 'land'::text, 'other'::text])))"},
			{Name: "ReUnit_num_check", Def: "CHECK (((\"askingRent\" >= (0)::numeric) AND ((area IS NULL) OR (area > (0)::numeric)) AND ((rooms IS NULL) OR ((rooms >= 0) AND (rooms <= 100)))))"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"ReUnit_code_uq\" ON public.\"ReUnit\" USING btree (\"propertyId\", code) WHERE (\"archivedAt\" IS NULL)",
		},
	})
}
