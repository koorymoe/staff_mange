// موديل جدول "PmMaterialIssueLine" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 📦 مركز القيادة ← سطور صرف المواد (12-11، الموجة الثانية ٣١): الكمية المصروفة لسطر الطلب وحركة المخزن
// اللي سجّلتها (صرف لمشروع)، وكلفة الوحدة وقت الصرف؛ وعند إلغاء الدفعة حركة الإرجاع.

package models

func init() {
	register(Table{
		Name: "PmMaterialIssueLine",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "issueId", Type: "text", NotNull: true},
			{Name: "lineId", Type: "text", NotNull: true},
			{Name: "qty", Type: "numeric(14,2)", NotNull: true},
			{Name: "unitCost", Type: "numeric(14,0)"},
			{Name: "moveId", Type: "text", NotNull: true},
			{Name: "returnMoveId", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmMaterialIssueLine_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmMaterialIssueLine_line_key", Def: "UNIQUE (\"issueId\", \"lineId\")"},
			{Name: "PmMaterialIssueLine_issueId_fkey", Def: "FOREIGN KEY (\"issueId\") REFERENCES \"PmMaterialIssue\"(id)"},
			{Name: "PmMaterialIssueLine_lineId_fkey", Def: "FOREIGN KEY (\"lineId\") REFERENCES \"PmMaterialRequestLine\"(id)"},
			{Name: "PmMaterialIssueLine_moveId_fkey", Def: "FOREIGN KEY (\"moveId\") REFERENCES \"StockMove\"(id)"},
			{Name: "PmMaterialIssueLine_returnMoveId_fkey", Def: "FOREIGN KEY (\"returnMoveId\") REFERENCES \"StockMove\"(id)"},
			{Name: "PmMaterialIssueLine_qty_check", Def: "CHECK (((qty > (0)::numeric) AND ((\"unitCost\" IS NULL) OR (\"unitCost\" >= (0)::numeric))))"},
		},
	})
}
