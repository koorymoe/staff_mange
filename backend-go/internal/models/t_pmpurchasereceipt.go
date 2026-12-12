// موديل جدول "PmPurchaseReceipt" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🧾 مركز القيادة ← استلام أوامر الشراء (12-12، الموجة الثانية ٣٢): كل وصول من المورد بتاريخه وموقع
// المخزن، وسطوره تسجّل حركات «استلام» بالمخزن بسعر الأمر. الإلغاء بسبب يسجّل تسوية معاكسة (والحارس
// يمنعه إذا المادة انصرفت).

package models

func init() {
	register(Table{
		Name: "PmPurchaseReceipt",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "orderId", Type: "text", NotNull: true},
			{Name: "seq", Type: "integer", NotNull: true},
			{Name: "locationId", Type: "text", NotNull: true},
			{Name: "receivedOn", Type: "date", NotNull: true},
			{Name: "note", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "voidedAt", Type: "timestamp with time zone"},
			{Name: "voidedById", Type: "text"},
			{Name: "voidReason", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmPurchaseReceipt_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmPurchaseReceipt_seq_key", Def: "UNIQUE (\"orderId\", seq)"},
			{Name: "PmPurchaseReceipt_orderId_fkey", Def: "FOREIGN KEY (\"orderId\") REFERENCES \"PmPurchaseOrder\"(id)"},
			{Name: "PmPurchaseReceipt_locationId_fkey", Def: "FOREIGN KEY (\"locationId\") REFERENCES \"StockLocation\"(id)"},
			{Name: "PmPurchaseReceipt_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmPurchaseReceipt_voidedById_fkey", Def: "FOREIGN KEY (\"voidedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmPurchaseReceipt_text_check", Def: "CHECK (((seq >= 1) AND ((note IS NULL) OR (char_length(note) <= 500))))"},
			{Name: "PmPurchaseReceipt_void_check", Def: "CHECK (((\"voidedAt\" IS NULL) OR ((\"voidedById\" IS NOT NULL) AND (COALESCE(char_length(\"voidReason\"), 0) >= 3))))"},
		},
	})
}
