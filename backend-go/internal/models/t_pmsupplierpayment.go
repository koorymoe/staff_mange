// موديل جدول "PmSupplierPayment" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 💳 مركز القيادة ← دفعات الموردين (12-12، الموجة الثانية ٣٨): دفعة SP-001 على فاتورة مورد (كاملة أو
// جزء)، نقداً أو حوالة أو صك (والصك برقمه). مجموع الدفعات ما يتجاوز الفاتورة (الخدمة تقفل الفاتورة).
// فاتورة مشروع بفئة كلفة: الدفعة تكتب كلفة فعلية على المشروع (costId) بنفس المعاملة، وإلغاؤها يلغيها.
// ماكو حذف: إلغاء بسبب.

package models

func init() {
	register(Table{
		Name: "PmSupplierPayment",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "seq", Type: "integer", NotNull: true},
			{Name: "invoiceId", Type: "text", NotNull: true},
			{Name: "paidOn", Type: "date", NotNull: true},
			{Name: "amount", Type: "numeric(14,0)", NotNull: true},
			{Name: "method", Type: "text", NotNull: true},
			{Name: "reference", Type: "text"},
			{Name: "note", Type: "text"},
			{Name: "costId", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "voidedAt", Type: "timestamp with time zone"},
			{Name: "voidedById", Type: "text"},
			{Name: "voidReason", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmSupplierPayment_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmSupplierPayment_seq_key", Def: "UNIQUE (seq)"},
			{Name: "PmSupplierPayment_invoiceId_fkey", Def: "FOREIGN KEY (\"invoiceId\") REFERENCES \"PmSupplierInvoice\"(id)"},
			{Name: "PmSupplierPayment_costId_fkey", Def: "FOREIGN KEY (\"costId\") REFERENCES \"PmCost\"(id)"},
			{Name: "PmSupplierPayment_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmSupplierPayment_voidedById_fkey", Def: "FOREIGN KEY (\"voidedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmSupplierPayment_amount_check", Def: "CHECK ((amount > (0)::numeric))"},
			{Name: "PmSupplierPayment_method_check", Def: "CHECK (((method = ANY (ARRAY['cash'::text, 'transfer'::text, 'cheque'::text])) AND ((method <> 'cheque'::text) OR (COALESCE(char_length(reference), 0) >= 1))))"},
			{Name: "PmSupplierPayment_text_check", Def: "CHECK (((seq >= 1) AND ((reference IS NULL) OR (char_length(reference) <= 80)) AND ((note IS NULL) OR (char_length(note) <= 500))))"},
			{Name: "PmSupplierPayment_void_check", Def: "CHECK ((((\"voidedAt\" IS NULL) = (\"voidedById\" IS NULL)) AND ((\"voidedAt\" IS NULL) OR (COALESCE(char_length(\"voidReason\"), 0) >= 3))))"},
		},
		Indexes: []string{
			"CREATE INDEX \"PmSupplierPayment_invoice_idx\" ON public.\"PmSupplierPayment\" USING btree (\"invoiceId\") WHERE (\"voidedAt\" IS NULL)",
		},
	})
}
