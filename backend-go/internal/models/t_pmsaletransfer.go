// موديل جدول "PmSaleTransfer" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🔁 مركز القيادة ← التنازل عن وحدة (12-10): المشتري يتنازل لغيره برسم — العقد والأقساط تبقى نفسها، والسجل يحفظ منو لمنو ومتى.

package models

func init() {
	register(Table{
		Name: "PmSaleTransfer",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "saleId", Type: "text", NotNull: true},
			{Name: "fromName", Type: "text", NotNull: true},
			{Name: "fromPhone", Type: "text"},
			{Name: "toName", Type: "text", NotNull: true},
			{Name: "toPhone", Type: "text"},
			{Name: "fee", Type: "numeric(14,0)", NotNull: true, Default: "0"},
			{Name: "transferredOn", Type: "date", NotNull: true},
			{Name: "note", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "PmSaleTransfer_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmSaleTransfer_saleId_fkey", Def: "FOREIGN KEY (\"saleId\") REFERENCES \"PmSale\"(id)"},
			{Name: "PmSaleTransfer_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmSaleTransfer_toName_check", Def: "CHECK (((char_length(\"toName\") >= 2) AND (char_length(\"toName\") <= 200)))"},
			{Name: "PmSaleTransfer_fee_check", Def: "CHECK ((fee >= (0)::numeric))"},
		},
		Indexes: []string{
			"CREATE INDEX \"PmSaleTransfer_sale_idx\" ON public.\"PmSaleTransfer\" USING btree (\"saleId\")",
		},
	})
}
