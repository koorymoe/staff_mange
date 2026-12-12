// موديل جدول "ApprovalRequest" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
//
// (المرحلة ٧ب — 12-12، قرار دازاي «اي ابني») محرّك الموافقات العام على طريقة v2 (`apps/workflow`):
// أي تطبيق يفتح طلب موافقة على سجل عنده، والطلب يمشي بسلسلة الهيكل (رئيس الوحدة ← مدير الإدارة ←
// الإدارة الأعلى ← المالك). الخطوة الحالية = الكرسي (stepDivisionId + stepUnitId)، والفارغ = المالك.
// ماكو حذف، والمسكّر ما يتغيّر، وتفاصيل الطلب ما تتعدل (approval_request_guard).

package models

func init() {
	register(Table{
		Name: "ApprovalRequest",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "flow", Type: "text", NotNull: true},
			{Name: "subjectType", Type: "text", NotNull: true},
			{Name: "subjectId", Type: "text", NotNull: true},
			{Name: "title", Type: "text", NotNull: true},
			{Name: "link", Type: "text"},
			{Name: "amount", Type: "bigint"},
			{Name: "requestedById", Type: "text", NotNull: true},
			{Name: "status", Type: "text", NotNull: true, Default: "'pending'::text"},
			{Name: "stepNo", Type: "integer", NotNull: true, Default: "1"},
			{Name: "stepDivisionId", Type: "text"},
			{Name: "stepUnitId", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "decidedAt", Type: "timestamp with time zone"},
			{Name: "decidedById", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "ApprovalRequest_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "ApprovalRequest_requestedById_fkey", Def: "FOREIGN KEY (\"requestedById\") REFERENCES \"Employee\"(id)"},
			{Name: "ApprovalRequest_decidedById_fkey", Def: "FOREIGN KEY (\"decidedById\") REFERENCES \"Employee\"(id)"},
			{Name: "ApprovalRequest_flow_check", Def: "CHECK ((flow ~ '^[a-z][a-z0-9_]*\\.[a-z][a-z0-9_]*$'::text))"},
			{Name: "ApprovalRequest_title_check", Def: "CHECK (((length(btrim(title)) >= 2) AND (length(btrim(title)) <= 160)))"},
			{Name: "ApprovalRequest_amount_check", Def: "CHECK (((amount IS NULL) OR (amount >= 0)))"},
			{Name: "ApprovalRequest_status_check", Def: "CHECK ((status = ANY (ARRAY['pending'::text, 'approved'::text, 'rejected'::text, 'withdrawn'::text])))"},
			{Name: "ApprovalRequest_decided_check", Def: "CHECK (((status = 'pending'::text) = (\"decidedAt\" IS NULL)))"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"ApprovalRequest_one_open\" ON public.\"ApprovalRequest\" USING btree (flow, \"subjectType\", \"subjectId\") WHERE (status = 'pending'::text)",
			"CREATE INDEX \"ApprovalRequest_pending_step\" ON public.\"ApprovalRequest\" USING btree (\"stepDivisionId\", \"stepUnitId\") WHERE (status = 'pending'::text)",
			"CREATE INDEX \"ApprovalRequest_by_requester\" ON public.\"ApprovalRequest\" USING btree (\"requestedById\", \"createdAt\" DESC)",
		},
	})
}
