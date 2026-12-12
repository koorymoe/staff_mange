// موديل جدول "PmPurchaseOrderLine" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🧾 مركز القيادة ← سطور أمر الشراء (12-12، الموجة الثانية ٣٢): المادة من الكتالوج والكمية وسعر الوحدة
// بالدينار الكامل. المستلم يُحسب من سطور الاستلام الفعّالة.

package models

func init() {
	register(Table{
		Name: "PmPurchaseOrderLine",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "orderId", Type: "text", NotNull: true},
			{Name: "productId", Type: "text", NotNull: true},
			{Name: "qty", Type: "numeric(14,2)", NotNull: true},
			{Name: "unitPrice", Type: "numeric(14,0)", NotNull: true},
		},
		Constraints: []Constraint{
			{Name: "PmPurchaseOrderLine_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmPurchaseOrderLine_product_key", Def: "UNIQUE (\"orderId\", \"productId\")"},
			{Name: "PmPurchaseOrderLine_orderId_fkey", Def: "FOREIGN KEY (\"orderId\") REFERENCES \"PmPurchaseOrder\"(id)"},
			{Name: "PmPurchaseOrderLine_productId_fkey", Def: "FOREIGN KEY (\"productId\") REFERENCES \"Product\"(id)"},
			{Name: "PmPurchaseOrderLine_qty_check", Def: "CHECK (((qty > (0)::numeric) AND (\"unitPrice\" >= (0)::numeric)))"},
		},
	})
}
