// موديل جدول "PmSaleUnit" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🏘️ مركز القيادة ← بيع الوحدات (12-10، المرحلة و): وحدات مشروعنا العقاري للبيع — بلوك، طابق، مساحة، سعر أساس. الحالة تنعرف من الحجز والبيع.

package models

func init() {
	register(Table{
		Name: "PmSaleUnit",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "code", Type: "text", NotNull: true},
			{Name: "block", Type: "text"},
			{Name: "floor", Type: "integer"},
			{Name: "kind", Type: "text", NotNull: true, Default: "'apartment'::text"},
			{Name: "area", Type: "numeric(10,2)"},
			{Name: "rooms", Type: "integer"},
			{Name: "facing", Type: "text"},
			{Name: "basePrice", Type: "numeric(14,0)", NotNull: true},
			{Name: "notes", Type: "text"},
			{Name: "archivedAt", Type: "timestamp with time zone"},
			{Name: "archivedById", Type: "text"},
			{Name: "archiveReason", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "updatedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "PmSaleUnit_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmSaleUnit_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmSaleUnit_archivedById_fkey", Def: "FOREIGN KEY (\"archivedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "PmSaleUnit_archive_check", Def: "CHECK (((\"archivedAt\" IS NULL) OR ((\"archivedById\" IS NOT NULL) AND (char_length(\"archiveReason\") >= 3))))"},
			{Name: "PmSaleUnit_code_check", Def: "CHECK (((char_length(code) >= 1) AND (char_length(code) <= 30)))"},
			{Name: "PmSaleUnit_kind_check", Def: "CHECK ((kind = ANY (ARRAY['apartment'::text, 'house'::text, 'villa'::text, 'shop'::text, 'office'::text, 'land'::text, 'other'::text])))"},
			{Name: "PmSaleUnit_num_check", Def: "CHECK (((\"basePrice\" > (0)::numeric) AND ((area IS NULL) OR (area > (0)::numeric)) AND ((rooms IS NULL) OR ((rooms >= 0) AND (rooms <= 100))) AND ((floor IS NULL) OR ((floor >= '-5'::integer) AND (floor <= 200)))))"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"PmSaleUnit_code_uq\" ON public.\"PmSaleUnit\" USING btree (\"projectId\", code) WHERE (\"archivedAt\" IS NULL)",
		},
	})
}
