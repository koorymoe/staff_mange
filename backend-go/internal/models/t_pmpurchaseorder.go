// موديل جدول "PmPurchaseOrder" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🧾 مركز القيادة ← أوامر الشراء من الموردين (12-12، الموجة الثانية ٣٢): أمر شراء (PO-001) لمورد من
// سجل المقاولين والموردين (PmParty)، يُستلم بموقع مخزن، واختيارياً لمشروع أو لنقص طلب مواد. ينغلق
// تلقائياً لما تنستلم كل الكميات، أو يدوياً بسبب. ماكو حذف: إلغاء بسبب إذا ما انستلم منه شي.

package models

func init() {
	register(Table{
		Name: "PmPurchaseOrder",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "seq", Type: "integer", NotNull: true},
			{Name: "partyId", Type: "text", NotNull: true},
			{Name: "projectId", Type: "text"},
			{Name: "requestId", Type: "text"},
			{Name: "locationId", Type: "text", NotNull: true},
			{Name: "orderedOn", Type: "date", NotNull: true},
			{Name: "expectedOn", Type: "date"},
			{Name: "note", Type: "text"},
			{Name: "status", Type: "text", NotNull: true, Default: "'ordered'::text"},
			{Name: "closedAt", Type: "timestamp with time zone"},
			{Name: "closedById", Type: "text"},
			{Name: "closeNote", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "PmPurchaseOrder_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmPurchaseOrder_seq_key", Def: "UNIQUE (seq)"},
			{Name: "PmPurchaseOrder_partyId_fkey", Def: "FOREIGN KEY (\"partyId\") REFERENCES \"PmParty\"(id)"},
			{Name: "PmPurchaseOrder_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmPurchaseOrder_requestId_fkey", Def: "FOREIGN KEY (\"requestId\") REFERENCES \"PmMaterialRequest\"(id)"},
			{Name: "PmPurchaseOrder_locationId_fkey", Def: "FOREIGN KEY (\"locationId\") REFERENCES \"StockLocation\"(id)"},
			{Name: "PmPurchaseOrder_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmPurchaseOrder_closedById_fkey", Def: "FOREIGN KEY (\"closedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmPurchaseOrder_status_check", Def: "CHECK ((status = ANY (ARRAY['ordered'::text, 'closed'::text, 'cancelled'::text])))"},
			{Name: "PmPurchaseOrder_text_check", Def: "CHECK (((seq >= 1) AND ((note IS NULL) OR (char_length(note) <= 500)) AND ((\"closeNote\" IS NULL) OR (char_length(\"closeNote\") <= 500)) AND ((\"expectedOn\" IS NULL) OR (\"expectedOn\" >= \"orderedOn\")) AND ((\"requestId\" IS NULL) OR (\"projectId\" IS NOT NULL))))"},
			{Name: "PmPurchaseOrder_close_check", Def: "CHECK ((((status = 'ordered'::text) = (\"closedAt\" IS NULL)) AND ((\"closedAt\" IS NULL) = (\"closedById\" IS NULL)) AND ((status <> 'cancelled'::text) OR (COALESCE(char_length(\"closeNote\"), 0) >= 3))))"},
		},
		Indexes: []string{
			"CREATE INDEX \"PmPurchaseOrder_open_idx\" ON public.\"PmPurchaseOrder\" USING btree (status, \"expectedOn\")",
			"CREATE INDEX \"PmPurchaseOrder_project_idx\" ON public.\"PmPurchaseOrder\" USING btree (\"projectId\")",
		},
	})
}
