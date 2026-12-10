// موديل جدول "RePayout" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🏦 تسليم فلوس للمالك: كم سلّمنا ومتى — والرصيد = صافي الكشف − المسلّم.

package models

func init() {
	register(Table{
		Name: "RePayout",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "propertyId", Type: "text", NotNull: true},
			{Name: "amount", Type: "numeric(14,0)", NotNull: true},
			{Name: "paidOn", Type: "date", NotNull: true},
			{Name: "method", Type: "text", NotNull: true, Default: "'cash'::text"},
			{Name: "note", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "voidedAt", Type: "timestamp with time zone"},
			{Name: "voidedById", Type: "text"},
			{Name: "voidReason", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "RePayout_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "RePayout_propertyId_fkey", Def: "FOREIGN KEY (\"propertyId\") REFERENCES \"ReProperty\"(id)"},
			{Name: "RePayout_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "RePayout_voidedById_fkey", Def: "FOREIGN KEY (\"voidedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "RePayout_void_check", Def: "CHECK (((\"voidedAt\" IS NULL) OR ((\"voidedById\" IS NOT NULL) AND (char_length(\"voidReason\") >= 3))))"},
			{Name: "RePayout_method_check", Def: "CHECK ((method = ANY (ARRAY['cash'::text, 'transfer'::text, 'cheque'::text])))"},
			{Name: "RePayout_amount_check", Def: "CHECK ((amount > (0)::numeric))"},
		},
		Indexes: []string{
			"CREATE INDEX \"RePayout_property_idx\" ON public.\"RePayout\" USING btree (\"propertyId\") WHERE (\"voidedAt\" IS NULL)",
		},
	})
}
