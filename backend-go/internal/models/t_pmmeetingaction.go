// موديل جدول "PmMeetingAction" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🗓️ قرارات محضر الاجتماع (الموجة الثانية ٢١): كل قرار بمسؤول وموعد، ويتسكر «أُنجز» أو «أُسقط» (بسبب).
// القرار ما ينحذف؛ المفتوح يظهر بمتابعة المشروع لحد ما يتسكر.

package models

func init() {
	register(Table{
		Name: "PmMeetingAction",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "meetingId", Type: "text", NotNull: true},
			{Name: "seq", Type: "integer", NotNull: true},
			{Name: "text", Type: "text", NotNull: true},
			{Name: "owner", Type: "text", NotNull: true},
			{Name: "dueDate", Type: "date"},
			{Name: "status", Type: "text", NotNull: true, Default: "'open'::text"},
			{Name: "closedAt", Type: "timestamp with time zone"},
			{Name: "closedById", Type: "text"},
			{Name: "closeNote", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "PmMeetingAction_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmMeetingAction_seq_key", Def: "UNIQUE (\"meetingId\", seq)"},
			{Name: "PmMeetingAction_meetingId_fkey", Def: "FOREIGN KEY (\"meetingId\") REFERENCES \"PmMeeting\"(id)"},
			{Name: "PmMeetingAction_closedById_fkey", Def: "FOREIGN KEY (\"closedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmMeetingAction_text_check", Def: "CHECK (((seq >= 1) AND (char_length(text) >= 3) AND (char_length(text) <= 300) AND (char_length(owner) >= 2) AND (char_length(owner) <= 120)))"},
			{Name: "PmMeetingAction_status_check", Def: "CHECK (((status = ANY (ARRAY['open'::text, 'done'::text, 'dropped'::text])) AND ((status = 'open'::text) = (\"closedAt\" IS NULL)) AND ((\"closedAt\" IS NULL) = (\"closedById\" IS NULL)) AND ((status <> 'dropped'::text) OR (COALESCE(char_length(\"closeNote\"), 0) >= 3))))"},
		},
		Indexes: []string{
			"CREATE INDEX \"PmMeetingAction_open_idx\" ON public.\"PmMeetingAction\" USING btree (status, \"dueDate\")",
		},
	})
}
