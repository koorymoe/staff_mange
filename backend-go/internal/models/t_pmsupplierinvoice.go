// موديل جدول "PmSupplierInvoice" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🧾 مركز القيادة ← فواتير الموردين (12-12، الموجة الثانية ٣٨، اختيار دازاي من البطاقة): فاتورة SI-001
// من مورد أو مقاول بسجل المقاولين والموردين، برقم المورد نفسه (ما تنسجل نفس الفاتورة مرتين). تنربط
// بأمر شراء (فالمفوتر ما يتجاوز قيمة المستلم، والكلفة تجي من صرف المواد) أو بمشروع وفئة كلفة (والكلفة
// تنكتب على المشروع عند الدفع). ماكو حذف: إلغاء بسبب إذا ما عليها دفعة.

package models

func init() {
	register(Table{
		Name: "PmSupplierInvoice",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "seq", Type: "integer", NotNull: true},
			{Name: "partyId", Type: "text", NotNull: true},
			{Name: "invoiceNo", Type: "text", NotNull: true},
			{Name: "invoiceDate", Type: "date", NotNull: true},
			{Name: "dueDate", Type: "date", NotNull: true},
			{Name: "projectId", Type: "text"},
			{Name: "purchaseOrderId", Type: "text"},
			{Name: "category", Type: "text"},
			{Name: "description", Type: "text", NotNull: true},
			{Name: "amount", Type: "numeric(14,0)", NotNull: true},
			{Name: "note", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "voidedAt", Type: "timestamp with time zone"},
			{Name: "voidedById", Type: "text"},
			{Name: "voidReason", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmSupplierInvoice_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmSupplierInvoice_seq_key", Def: "UNIQUE (seq)"},
			{Name: "PmSupplierInvoice_partyId_fkey", Def: "FOREIGN KEY (\"partyId\") REFERENCES \"PmParty\"(id)"},
			{Name: "PmSupplierInvoice_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmSupplierInvoice_purchaseOrderId_fkey", Def: "FOREIGN KEY (\"purchaseOrderId\") REFERENCES \"PmPurchaseOrder\"(id)"},
			{Name: "PmSupplierInvoice_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmSupplierInvoice_voidedById_fkey", Def: "FOREIGN KEY (\"voidedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmSupplierInvoice_amount_check", Def: "CHECK ((amount > (0)::numeric))"},
			{Name: "PmSupplierInvoice_category_check", Def: "CHECK (((category IS NULL) OR (category = ANY (ARRAY['material'::text, 'labor'::text, 'equipment'::text, 'subcontract'::text, 'transport'::text, 'overhead'::text, 'other'::text]))))"},
			{Name: "PmSupplierInvoice_link_check", Def: "CHECK ((((\"purchaseOrderId\" IS NULL) OR (category IS NULL)) AND ((\"projectId\" IS NULL) OR (\"purchaseOrderId\" IS NOT NULL) OR (category IS NOT NULL))))"},
			{Name: "PmSupplierInvoice_text_check", Def: "CHECK (((seq >= 1) AND (char_length(\"invoiceNo\") >= 1) AND (char_length(\"invoiceNo\") <= 60) AND (char_length(description) >= 3) AND (char_length(description) <= 300) AND ((note IS NULL) OR (char_length(note) <= 500)) AND (\"dueDate\" >= \"invoiceDate\")))"},
			{Name: "PmSupplierInvoice_void_check", Def: "CHECK ((((\"voidedAt\" IS NULL) = (\"voidedById\" IS NULL)) AND ((\"voidedAt\" IS NULL) OR (COALESCE(char_length(\"voidReason\"), 0) >= 3))))"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"PmSupplierInvoice_party_no_key\" ON public.\"PmSupplierInvoice\" USING btree (\"partyId\", lower(\"invoiceNo\")) WHERE (\"voidedAt\" IS NULL)",
			"CREATE INDEX \"PmSupplierInvoice_project_idx\" ON public.\"PmSupplierInvoice\" USING btree (\"projectId\") WHERE (\"voidedAt\" IS NULL)",
			"CREATE INDEX \"PmSupplierInvoice_po_idx\" ON public.\"PmSupplierInvoice\" USING btree (\"purchaseOrderId\") WHERE (\"voidedAt\" IS NULL)",
		},
	})
}
