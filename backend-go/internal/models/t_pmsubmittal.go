// موديل جدول "PmSubmittal" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 📨 مركز القيادة ← التقديمات واعتماد المواد (12-11، الموجة الثانية ١٥): كل مادة أو مخطط ورشي أو
// طريقة عمل أو نموذج ينقدّم للاستشاري/المالك، وإله رد: معتمد، معتمد بملاحظات، مرفوض، إعادة تقديم.
// إعادة التقديم = مراجعة جديدة (revision+1) مربوطة بالسابقة. ماكو حذف: إلغاء بسبب.

package models

func init() {
	register(Table{
		Name: "PmSubmittal",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "seq", Type: "integer", NotNull: true},
			{Name: "revision", Type: "integer", NotNull: true, Default: "0"},
			{Name: "parentId", Type: "text"},
			{Name: "kind", Type: "text", NotNull: true},
			{Name: "discipline", Type: "text"},
			{Name: "title", Type: "text", NotNull: true},
			{Name: "reviewer", Type: "text"},
			{Name: "submittedOn", Type: "date", NotNull: true},
			{Name: "dueDate", Type: "date"},
			{Name: "status", Type: "text", NotNull: true, Default: "'submitted'::text"},
			{Name: "reply", Type: "text"},
			{Name: "repliedOn", Type: "date"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "decidedById", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "updatedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "PmSubmittal_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmSubmittal_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmSubmittal_parentId_fkey", Def: "FOREIGN KEY (\"parentId\") REFERENCES \"PmSubmittal\"(id)"},
			{Name: "PmSubmittal_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmSubmittal_decidedById_fkey", Def: "FOREIGN KEY (\"decidedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmSubmittal_kind_check", Def: "CHECK ((kind = ANY (ARRAY['material'::text, 'shop_drawing'::text, 'method'::text, 'sample'::text, 'other'::text])))"},
			{Name: "PmSubmittal_status_check", Def: "CHECK ((status = ANY (ARRAY['submitted'::text, 'approved'::text, 'approved_noted'::text, 'rejected'::text, 'resubmit'::text, 'cancelled'::text])))"},
			{Name: "PmSubmittal_title_check", Def: "CHECK (((char_length(title) >= 3) AND (char_length(title) <= 200)))"},
			{Name: "PmSubmittal_rev_check", Def: "CHECK (((revision >= 0) AND ((revision = 0) = (\"parentId\" IS NULL))))"},
			{Name: "PmSubmittal_due_check", Def: "CHECK (((\"dueDate\" IS NULL) OR (\"dueDate\" >= \"submittedOn\")))"},
			{Name: "PmSubmittal_reply_check", Def: "CHECK (((status = 'submitted'::text) OR ((\"decidedById\" IS NOT NULL) AND (\"repliedOn\" IS NOT NULL))))"},
			{Name: "PmSubmittal_reason_check", Def: "CHECK (((status <> ALL (ARRAY['approved_noted'::text, 'rejected'::text, 'resubmit'::text, 'cancelled'::text])) OR (char_length(reply) >= 3)))"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"PmSubmittal_seq_rev_uq\" ON public.\"PmSubmittal\" USING btree (\"projectId\", seq, revision)",
			"CREATE INDEX \"PmSubmittal_open_idx\" ON public.\"PmSubmittal\" USING btree (\"projectId\", status)",
		},
	})
}
