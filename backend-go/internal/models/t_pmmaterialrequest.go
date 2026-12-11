// موديل جدول "PmMaterialRequest" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 📦 مركز القيادة ← طلبات المواد من الموقع للمخزن (12-11، الموجة الثانية ٣١): الموقع يطلب مواد من
// كتالوج "Product" بكمياتها وموعد الحاجة (MR-001)؛ المخزن يوافق (بكمية أقل أو أكثر سطر سطر) أو يرفض
// بسبب، ويصرف على دفعات من موقع مخزن (PmMaterialIssue). ينغلق تلقائياً لما ينصرف كل الموافَق عليه،
// أو يدوياً بسبب. ماكو حذف: إلغاء بسبب.

package models

func init() {
	register(Table{
		Name: "PmMaterialRequest",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "seq", Type: "integer", NotNull: true},
			{Name: "neededBy", Type: "date", NotNull: true},
			{Name: "note", Type: "text"},
			{Name: "status", Type: "text", NotNull: true, Default: "'submitted'::text"},
			{Name: "decidedById", Type: "text"},
			{Name: "decidedOn", Type: "date"},
			{Name: "decisionNote", Type: "text"},
			{Name: "closedAt", Type: "timestamp with time zone"},
			{Name: "closedById", Type: "text"},
			{Name: "closeNote", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "PmMaterialRequest_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmMaterialRequest_seq_key", Def: "UNIQUE (\"projectId\", seq)"},
			{Name: "PmMaterialRequest_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmMaterialRequest_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmMaterialRequest_decidedById_fkey", Def: "FOREIGN KEY (\"decidedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmMaterialRequest_closedById_fkey", Def: "FOREIGN KEY (\"closedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmMaterialRequest_status_check", Def: "CHECK ((status = ANY (ARRAY['submitted'::text, 'approved'::text, 'rejected'::text, 'cancelled'::text, 'closed'::text])))"},
			{Name: "PmMaterialRequest_text_check", Def: "CHECK (((seq >= 1) AND ((note IS NULL) OR (char_length(note) <= 500)) AND ((\"decisionNote\" IS NULL) OR (char_length(\"decisionNote\") <= 500)) AND ((\"closeNote\" IS NULL) OR (char_length(\"closeNote\") <= 500))))"},
			{Name: "PmMaterialRequest_decide_check", Def: "CHECK ((((status = 'cancelled'::text) OR ((status = 'submitted'::text) = (\"decidedOn\" IS NULL))) AND ((\"decidedOn\" IS NULL) = (\"decidedById\" IS NULL))))"},
			{Name: "PmMaterialRequest_reject_check", Def: "CHECK (((status <> 'rejected'::text) OR (COALESCE(char_length(\"decisionNote\"), 0) >= 3)))"},
			{Name: "PmMaterialRequest_close_check", Def: "CHECK ((((status = ANY (ARRAY['cancelled'::text, 'closed'::text])) = (\"closedAt\" IS NOT NULL)) AND ((\"closedAt\" IS NULL) = (\"closedById\" IS NULL)) AND ((status <> 'cancelled'::text) OR (COALESCE(char_length(\"closeNote\"), 0) >= 3))))"},
		},
		Indexes: []string{
			"CREATE INDEX \"PmMaterialRequest_open_idx\" ON public.\"PmMaterialRequest\" USING btree (status, \"neededBy\")",
		},
	})
}
