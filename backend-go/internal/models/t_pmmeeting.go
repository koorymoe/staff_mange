// موديل جدول "PmMeeting" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🗓️ مركز القيادة ← محاضر الاجتماعات (12-11، الموجة الثانية ٢١): كل اجتماع بالمشروع برقم MTG-NNN
// ونوع وتاريخ وحضور وخلاصة، وقراراته (PmMeetingAction) كل وحدة بمسؤول وموعد وتتابع لحد ما تنجز.
// ماكو حذف: المحضر المسجّل غلط يُلغى بسبب (وقراراته تطلع من المتابعة).

package models

func init() {
	register(Table{
		Name: "PmMeeting",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "seq", Type: "integer", NotNull: true},
			{Name: "kind", Type: "text", NotNull: true},
			{Name: "meetingDate", Type: "date", NotNull: true},
			{Name: "title", Type: "text", NotNull: true},
			{Name: "location", Type: "text"},
			{Name: "attendees", Type: "text"},
			{Name: "summary", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "voidedAt", Type: "timestamp with time zone"},
			{Name: "voidedById", Type: "text"},
			{Name: "voidReason", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmMeeting_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmMeeting_seq_key", Def: "UNIQUE (\"projectId\", seq)"},
			{Name: "PmMeeting_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmMeeting_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmMeeting_voidedById_fkey", Def: "FOREIGN KEY (\"voidedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmMeeting_kind_check", Def: "CHECK ((kind = ANY (ARRAY['progress'::text, 'coordination'::text, 'site'::text, 'client'::text, 'safety'::text, 'handover'::text, 'other'::text])))"},
			{Name: "PmMeeting_text_check", Def: "CHECK (((seq >= 1) AND (char_length(title) >= 3) AND (char_length(title) <= 200)))"},
			{Name: "PmMeeting_void_check", Def: "CHECK (((\"voidedAt\" IS NULL) OR ((\"voidedById\" IS NOT NULL) AND (COALESCE(char_length(\"voidReason\"), 0) >= 3))))"},
		},
	})
}
