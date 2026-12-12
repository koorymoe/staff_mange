// موديل جدول "PmMaterialIssue" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 📦 مركز القيادة ← دفعات صرف المواد (12-11، الموجة الثانية ٣١): كل صرف من موقع مخزن لطلب، بتاريخه،
// وكلفته تنكتب مصروفاً على المشروع (PmCost) من متوسط كلفة الاستلام. الموقع يؤكد الاستلام بتاريخه واسم
// المستلم. الإلغاء قبل الاستلام بس: يرجّع المواد للمخزن بحركة إرجاع ويلغي الكلفة.

package models

func init() {
	register(Table{
		Name: "PmMaterialIssue",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "requestId", Type: "text", NotNull: true},
			{Name: "seq", Type: "integer", NotNull: true},
			{Name: "locationId", Type: "text", NotNull: true},
			{Name: "issuedOn", Type: "date", NotNull: true},
			{Name: "costId", Type: "text"},
			{Name: "receivedOn", Type: "date"},
			{Name: "receivedBy", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "voidedAt", Type: "timestamp with time zone"},
			{Name: "voidedById", Type: "text"},
			{Name: "voidReason", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmMaterialIssue_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmMaterialIssue_seq_key", Def: "UNIQUE (\"requestId\", seq)"},
			{Name: "PmMaterialIssue_requestId_fkey", Def: "FOREIGN KEY (\"requestId\") REFERENCES \"PmMaterialRequest\"(id)"},
			{Name: "PmMaterialIssue_locationId_fkey", Def: "FOREIGN KEY (\"locationId\") REFERENCES \"StockLocation\"(id)"},
			{Name: "PmMaterialIssue_costId_fkey", Def: "FOREIGN KEY (\"costId\") REFERENCES \"PmCost\"(id)"},
			{Name: "PmMaterialIssue_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmMaterialIssue_voidedById_fkey", Def: "FOREIGN KEY (\"voidedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmMaterialIssue_receive_check", Def: "CHECK ((((\"receivedOn\" IS NULL) OR (\"receivedOn\" >= \"issuedOn\")) AND ((\"receivedBy\" IS NULL) OR ((\"receivedOn\" IS NOT NULL) AND (char_length(\"receivedBy\") <= 120)))))"},
			{Name: "PmMaterialIssue_void_check", Def: "CHECK (((\"voidedAt\" IS NULL) OR ((\"voidedById\" IS NOT NULL) AND (\"receivedOn\" IS NULL) AND (COALESCE(char_length(\"voidReason\"), 0) >= 3))))"},
		},
	})
}
