// موديل جدول "PmSafetyAction" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🦺 مركز القيادة ← الإجراءات التصحيحية لحادث السلامة (الموجة الثانية ٣٣): شنو يتسوّى حتى ما يتكرر،
// منو مسؤول (موظف أو مقاول باطن، نص)، وموعد التنفيذ، وتاريخ التنفيذ الفعلي. ماكو حذف: إلغاء بسبب
// قبل التنفيذ بس.

package models

func init() {
	register(Table{
		Name: "PmSafetyAction",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "eventId", Type: "text", NotNull: true},
			{Name: "action", Type: "text", NotNull: true},
			{Name: "owner", Type: "text", NotNull: true},
			{Name: "dueOn", Type: "date", NotNull: true},
			{Name: "doneOn", Type: "date"},
			{Name: "doneById", Type: "text"},
			{Name: "doneNote", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "voidedAt", Type: "timestamp with time zone"},
			{Name: "voidedById", Type: "text"},
			{Name: "voidReason", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmSafetyAction_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmSafetyAction_eventId_fkey", Def: "FOREIGN KEY (\"eventId\") REFERENCES \"PmSafetyEvent\"(id)"},
			{Name: "PmSafetyAction_doneById_fkey", Def: "FOREIGN KEY (\"doneById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmSafetyAction_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmSafetyAction_voidedById_fkey", Def: "FOREIGN KEY (\"voidedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmSafetyAction_text_check", Def: "CHECK (((char_length(action) >= 3) AND (char_length(action) <= 300) AND (char_length(owner) >= 2) AND (char_length(owner) <= 120)))"},
			{Name: "PmSafetyAction_done_check", Def: "CHECK ((((\"doneOn\" IS NULL) = (\"doneById\" IS NULL)) AND ((\"doneOn\" IS NULL) OR (\"voidedAt\" IS NULL))))"},
			{Name: "PmSafetyAction_void_check", Def: "CHECK (((\"voidedAt\" IS NULL) OR ((\"voidedById\" IS NOT NULL) AND (COALESCE(char_length(\"voidReason\"), 0) >= 3))))"},
		},
		Indexes: []string{
			"CREATE INDEX \"PmSafetyAction_event_idx\" ON public.\"PmSafetyAction\" USING btree (\"eventId\")",
		},
	})
}
