// موديل جدول "ReExpense" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🔧 مصاريف العقار: صيانة، خدمات، ضريبة… — على المالك (تنطرح من كشفه) أو على الشركة.

package models

func init() {
	register(Table{
		Name: "ReExpense",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "propertyId", Type: "text", NotNull: true},
			{Name: "unitId", Type: "text"},
			{Name: "spentOn", Type: "date", NotNull: true},
			{Name: "category", Type: "text", NotNull: true},
			{Name: "description", Type: "text", NotNull: true},
			{Name: "amount", Type: "numeric(14,0)", NotNull: true},
			{Name: "chargeTo", Type: "text", NotNull: true, Default: "'owner'::text"},
			{Name: "vendor", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "voidedAt", Type: "timestamp with time zone"},
			{Name: "voidedById", Type: "text"},
			{Name: "voidReason", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "ReExpense_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "ReExpense_propertyId_fkey", Def: "FOREIGN KEY (\"propertyId\") REFERENCES \"ReProperty\"(id)"},
			{Name: "ReExpense_unitId_fkey", Def: "FOREIGN KEY (\"unitId\") REFERENCES \"ReUnit\"(id)"},
			{Name: "ReExpense_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "ReExpense_voidedById_fkey", Def: "FOREIGN KEY (\"voidedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "ReExpense_void_check", Def: "CHECK (((\"voidedAt\" IS NULL) OR ((\"voidedById\" IS NOT NULL) AND (char_length(\"voidReason\") >= 3))))"},
			{Name: "ReExpense_description_check", Def: "CHECK (((char_length(description) >= 2) AND (char_length(description) <= 300)))"},
			{Name: "ReExpense_category_check", Def: "CHECK ((category = ANY (ARRAY['maintenance'::text, 'utility'::text, 'tax'::text, 'insurance'::text, 'cleaning'::text, 'commission'::text, 'other'::text])))"},
			{Name: "ReExpense_charge_to_check", Def: "CHECK ((\"chargeTo\" = ANY (ARRAY['owner'::text, 'company'::text])))"},
			{Name: "ReExpense_amount_check", Def: "CHECK ((amount > (0)::numeric))"},
		},
		Indexes: []string{
			"CREATE INDEX \"ReExpense_property_idx\" ON public.\"ReExpense\" USING btree (\"propertyId\") WHERE (\"voidedAt\" IS NULL)",
		},
	})
}
