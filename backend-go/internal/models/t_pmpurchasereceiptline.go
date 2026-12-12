// موديل جدول "PmPurchaseReceiptLine" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🧾 مركز القيادة ← سطور استلام أمر الشراء (12-12، الموجة الثانية ٣٢): الكمية المستلمة لسطر الأمر وحركة
// المخزن اللي سجّلتها، وعند الإلغاء حركة التسوية المعاكسة.

package models

func init() {
	register(Table{
		Name: "PmPurchaseReceiptLine",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "receiptId", Type: "text", NotNull: true},
			{Name: "lineId", Type: "text", NotNull: true},
			{Name: "qty", Type: "numeric(14,2)", NotNull: true},
			{Name: "moveId", Type: "text", NotNull: true},
			{Name: "reverseMoveId", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmPurchaseReceiptLine_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmPurchaseReceiptLine_line_key", Def: "UNIQUE (\"receiptId\", \"lineId\")"},
			{Name: "PmPurchaseReceiptLine_receiptId_fkey", Def: "FOREIGN KEY (\"receiptId\") REFERENCES \"PmPurchaseReceipt\"(id)"},
			{Name: "PmPurchaseReceiptLine_lineId_fkey", Def: "FOREIGN KEY (\"lineId\") REFERENCES \"PmPurchaseOrderLine\"(id)"},
			{Name: "PmPurchaseReceiptLine_moveId_fkey", Def: "FOREIGN KEY (\"moveId\") REFERENCES \"StockMove\"(id)"},
			{Name: "PmPurchaseReceiptLine_reverseMoveId_fkey", Def: "FOREIGN KEY (\"reverseMoveId\") REFERENCES \"StockMove\"(id)"},
			{Name: "PmPurchaseReceiptLine_qty_check", Def: "CHECK ((qty > (0)::numeric))"},
		},
	})
}
