// موديل جدول "PmMaterialRequestLine" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 📦 مركز القيادة ← سطور طلب المواد (12-11، الموجة الثانية ٣١): المادة من الكتالوج والكمية المطلوبة،
// والكمية الموافَق عليها (صفر = السطر مرفوض). المصروف يُحسب من سطور الصرف الفعّالة.

package models

func init() {
	register(Table{
		Name: "PmMaterialRequestLine",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "requestId", Type: "text", NotNull: true},
			{Name: "productId", Type: "text", NotNull: true},
			{Name: "qty", Type: "numeric(14,2)", NotNull: true},
			{Name: "approvedQty", Type: "numeric(14,2)"},
			{Name: "note", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmMaterialRequestLine_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmMaterialRequestLine_product_key", Def: "UNIQUE (\"requestId\", \"productId\")"},
			{Name: "PmMaterialRequestLine_requestId_fkey", Def: "FOREIGN KEY (\"requestId\") REFERENCES \"PmMaterialRequest\"(id)"},
			{Name: "PmMaterialRequestLine_productId_fkey", Def: "FOREIGN KEY (\"productId\") REFERENCES \"Product\"(id)"},
			{Name: "PmMaterialRequestLine_qty_check", Def: "CHECK (((qty > (0)::numeric) AND ((\"approvedQty\" IS NULL) OR (\"approvedQty\" >= (0)::numeric)) AND ((note IS NULL) OR (char_length(note) <= 200))))"},
		},
	})
}
