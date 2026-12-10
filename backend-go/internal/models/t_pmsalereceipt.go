// موديل جدول "PmSaleReceipt" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🧾 سندات القبض من المشتري على قسط — جزئي أو كامل، وما يزيد على القسط.

package models

func init() {
	register(Table{
		Name: "PmSaleReceipt",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "installmentId", Type: "text", NotNull: true},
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
			{Name: "PmSaleReceipt_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmSaleReceipt_installmentId_fkey", Def: "FOREIGN KEY (\"installmentId\") REFERENCES \"PmSaleInstallment\"(id)"},
			{Name: "PmSaleReceipt_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmSaleReceipt_voidedById_fkey", Def: "FOREIGN KEY (\"voidedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "PmSaleReceipt_void_check", Def: "CHECK (((\"voidedAt\" IS NULL) OR ((\"voidedById\" IS NOT NULL) AND (char_length(\"voidReason\") >= 3))))"},
			{Name: "PmSaleReceipt_method_check", Def: "CHECK ((method = ANY (ARRAY['cash'::text, 'transfer'::text, 'cheque'::text])))"},
			{Name: "PmSaleReceipt_amount_check", Def: "CHECK ((amount > (0)::numeric))"},
		},
		Indexes: []string{
			"CREATE INDEX \"PmSaleReceipt_inst_idx\" ON public.\"PmSaleReceipt\" USING btree (\"installmentId\") WHERE (\"voidedAt\" IS NULL)",
		},
	})
}
