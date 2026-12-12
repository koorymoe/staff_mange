// موديل جدول "ApprovalStep" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
//
// (المرحلة ٧ب — 12-12) كل شي صار على طلب الموافقة: فتح، وصل لكرسي، انعبر (وليش)، رفع، موافقة،
// رفض، سحب — منو ومتى وملاحظته. تنضاف بس (approval_step_append_only).

package models

func init() {
	register(Table{
		Name: "ApprovalStep",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "requestId", Type: "text", NotNull: true},
			{Name: "stepNo", Type: "integer", NotNull: true},
			{Name: "divisionId", Type: "text"},
			{Name: "unitId", Type: "text"},
			{Name: "event", Type: "text", NotNull: true},
			{Name: "actorId", Type: "text"},
			{Name: "note", Type: "text"},
			{Name: "at", Type: "timestamp with time zone", NotNull: true, Default: "clock_timestamp()"},
		},
		Constraints: []Constraint{
			{Name: "ApprovalStep_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "ApprovalStep_requestId_fkey", Def: "FOREIGN KEY (\"requestId\") REFERENCES \"ApprovalRequest\"(id)"},
			{Name: "ApprovalStep_actorId_fkey", Def: "FOREIGN KEY (\"actorId\") REFERENCES \"Employee\"(id)"},
			{Name: "ApprovalStep_event_check", Def: "CHECK ((event = ANY (ARRAY['opened'::text, 'assigned'::text, 'skipped'::text, 'raised'::text, 'approved'::text, 'rejected'::text, 'withdrawn'::text])))"},
			{Name: "ApprovalStep_note_check", Def: "CHECK (((note IS NULL) OR (length(note) <= 1000)))"},
		},
		Indexes: []string{
			"CREATE INDEX \"ApprovalStep_request\" ON public.\"ApprovalStep\" USING btree (\"requestId\", at)",
		},
	})
}
