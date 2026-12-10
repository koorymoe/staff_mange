// موديل جدول "PmSaleInstallment" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 📆 أقساط البيع: بتاريخ أو مربوطة بمرحلة إنشاء (تستحق لمن المرحلة توصل 100%) — مجموعها = سعر البيع.

package models

func init() {
	register(Table{
		Name: "PmSaleInstallment",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "saleId", Type: "text", NotNull: true},
			{Name: "seq", Type: "integer", NotNull: true},
			{Name: "label", Type: "text", NotNull: true},
			{Name: "dueKind", Type: "text", NotNull: true, Default: "'date'::text"},
			{Name: "dueDate", Type: "date"},
			{Name: "taskId", Type: "text"},
			{Name: "amount", Type: "numeric(14,0)", NotNull: true},
			{Name: "voidedAt", Type: "timestamp with time zone"},
			{Name: "voidedById", Type: "text"},
			{Name: "voidReason", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "PmSaleInstallment_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmSaleInstallment_saleId_fkey", Def: "FOREIGN KEY (\"saleId\") REFERENCES \"PmSale\"(id)"},
			{Name: "PmSaleInstallment_taskId_fkey", Def: "FOREIGN KEY (\"taskId\") REFERENCES \"PmTask\"(id)"},
			{Name: "PmSaleInstallment_voidedById_fkey", Def: "FOREIGN KEY (\"voidedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "PmSaleInstallment_void_check", Def: "CHECK (((\"voidedAt\" IS NULL) OR ((\"voidedById\" IS NOT NULL) AND (char_length(\"voidReason\") >= 3))))"},
			{Name: "PmSaleInstallment_label_check", Def: "CHECK (((char_length(label) >= 2) AND (char_length(label) <= 120)))"},
			{Name: "PmSaleInstallment_due_check", Def: "CHECK ((((\"dueKind\" = 'date'::text) AND (\"dueDate\" IS NOT NULL)) OR ((\"dueKind\" = 'milestone'::text) AND (\"taskId\" IS NOT NULL))))"},
			{Name: "PmSaleInstallment_kind_check", Def: "CHECK ((\"dueKind\" = ANY (ARRAY['date'::text, 'milestone'::text])))"},
			{Name: "PmSaleInstallment_amount_check", Def: "CHECK ((amount > (0)::numeric))"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"PmSaleInstallment_seq_uq\" ON public.\"PmSaleInstallment\" USING btree (\"saleId\", seq) WHERE (\"voidedAt\" IS NULL)",
		},
	})
}
