// موديل جدول "PmEquipment" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🚜 مركز القيادة ← سجل المعدات والآليات (12-11، الموجة الثانية ١٧): كل معدة مملوكة أو مؤجرة
// برمز وكلفة ساعة. تشغيلها على مشروع (PmEquipmentUse) يكتب كلفته على المشروع بنفس المعاملة.
// ماكو حذف: إيقاف (retire) بسبب.

package models

func init() {
	register(Table{
		Name: "PmEquipment",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "code", Type: "text", NotNull: true},
			{Name: "name", Type: "text", NotNull: true},
			{Name: "kind", Type: "text", NotNull: true},
			{Name: "ownership", Type: "text", NotNull: true},
			{Name: "partyId", Type: "text"},
			{Name: "serial", Type: "text"},
			{Name: "hourlyCost", Type: "numeric(14,0)", NotNull: true, Default: "0"},
			{Name: "note", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "updatedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "retiredAt", Type: "timestamp with time zone"},
			{Name: "retiredById", Type: "text"},
			{Name: "retireReason", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmEquipment_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmEquipment_code_key", Def: "UNIQUE (code)"},
			{Name: "PmEquipment_partyId_fkey", Def: "FOREIGN KEY (\"partyId\") REFERENCES \"PmParty\"(id)"},
			{Name: "PmEquipment_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmEquipment_retiredById_fkey", Def: "FOREIGN KEY (\"retiredById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmEquipment_name_check", Def: "CHECK (((char_length(name) >= 2) AND (char_length(name) <= 120) AND (char_length(kind) >= 2) AND (char_length(kind) <= 60)))"},
			{Name: "PmEquipment_ownership_check", Def: "CHECK (((ownership = ANY (ARRAY['owned'::text, 'rented'::text])) AND ((\"partyId\" IS NULL) OR (ownership = 'rented'::text))))"},
			{Name: "PmEquipment_cost_check", Def: "CHECK ((\"hourlyCost\" >= (0)::numeric))"},
			{Name: "PmEquipment_retire_check", Def: "CHECK (((\"retiredAt\" IS NULL) OR ((\"retiredById\" IS NOT NULL) AND (COALESCE(char_length(\"retireReason\"), 0) >= 3))))"},
		},
	})
}
