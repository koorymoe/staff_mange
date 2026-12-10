// موديل جدول "RePayment" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 💵 الدفعات المستلمة من المستأجر على مطالبة — جزئية أو كاملة، وما تزيد على المطالبة.

package models

func init() {
	register(Table{
		Name: "RePayment",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "chargeId", Type: "text", NotNull: true},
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
			{Name: "RePayment_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "RePayment_chargeId_fkey", Def: "FOREIGN KEY (\"chargeId\") REFERENCES \"ReCharge\"(id)"},
			{Name: "RePayment_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "RePayment_voidedById_fkey", Def: "FOREIGN KEY (\"voidedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "RePayment_void_check", Def: "CHECK (((\"voidedAt\" IS NULL) OR ((\"voidedById\" IS NOT NULL) AND (char_length(\"voidReason\") >= 3))))"},
			{Name: "RePayment_method_check", Def: "CHECK ((method = ANY (ARRAY['cash'::text, 'transfer'::text, 'cheque'::text])))"},
			{Name: "RePayment_amount_check", Def: "CHECK ((amount > (0)::numeric))"},
		},
		Indexes: []string{
			"CREATE INDEX \"RePayment_charge_idx\" ON public.\"RePayment\" USING btree (\"chargeId\") WHERE (\"voidedAt\" IS NULL)",
		},
	})
}
