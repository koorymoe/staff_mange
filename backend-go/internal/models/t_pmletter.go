// موديل جدول "PmLetter" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// ✉️ مركز القيادة ← سجل المراسلات (12-11، الموجة الثانية ٢٠): الوارد والصادر لكل مشروع برقم بنوعه
// (IN-001 / OUT-001) وتاريخ وجهة وموضوع. الكتاب اللي يحتاج رد إله موعد، والرد (كتاب بالاتجاه المعاكس
// مربوط بيه) يسكّره بنفس المعاملة؛ التسكير بلا رد يحتاج سبباً. ماكو حذف: إلغاء بسبب.

package models

func init() {
	register(Table{
		Name: "PmLetter",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "direction", Type: "text", NotNull: true},
			{Name: "seq", Type: "integer", NotNull: true},
			{Name: "letterDate", Type: "date", NotNull: true},
			{Name: "party", Type: "text", NotNull: true},
			{Name: "ourRef", Type: "text"},
			{Name: "theirRef", Type: "text"},
			{Name: "subject", Type: "text", NotNull: true},
			{Name: "summary", Type: "text"},
			{Name: "category", Type: "text", NotNull: true, Default: "'general'::text"},
			{Name: "needsReply", Type: "boolean", NotNull: true, Default: "false"},
			{Name: "replyDue", Type: "date"},
			{Name: "replyToId", Type: "text"},
			{Name: "closedAt", Type: "timestamp with time zone"},
			{Name: "closedById", Type: "text"},
			{Name: "closeNote", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "voidedAt", Type: "timestamp with time zone"},
			{Name: "voidedById", Type: "text"},
			{Name: "voidReason", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmLetter_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmLetter_seq_key", Def: "UNIQUE (\"projectId\", direction, seq)"},
			{Name: "PmLetter_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmLetter_replyToId_fkey", Def: "FOREIGN KEY (\"replyToId\") REFERENCES \"PmLetter\"(id)"},
			{Name: "PmLetter_closedById_fkey", Def: "FOREIGN KEY (\"closedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmLetter_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmLetter_voidedById_fkey", Def: "FOREIGN KEY (\"voidedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmLetter_direction_check", Def: "CHECK ((direction = ANY (ARRAY['in'::text, 'out'::text])))"},
			{Name: "PmLetter_category_check", Def: "CHECK ((category = ANY (ARRAY['general'::text, 'instruction'::text, 'approval'::text, 'payment'::text, 'variation'::text, 'delay'::text, 'claim'::text, 'notice'::text, 'handover'::text, 'other'::text])))"},
			{Name: "PmLetter_text_check", Def: "CHECK (((seq >= 1) AND (char_length(party) >= 2) AND (char_length(party) <= 160) AND (char_length(subject) >= 3) AND (char_length(subject) <= 200)))"},
			{Name: "PmLetter_reply_check", Def: "CHECK ((((\"replyDue\" IS NULL) OR \"needsReply\") AND ((\"replyToId\" IS NULL) OR (\"replyToId\" <> id))))"},
			{Name: "PmLetter_closed_check", Def: "CHECK ((((\"closedAt\" IS NULL) = (\"closedById\" IS NULL)) AND ((\"closedAt\" IS NULL) OR \"needsReply\")))"},
			{Name: "PmLetter_void_check", Def: "CHECK (((\"voidedAt\" IS NULL) OR ((\"voidedById\" IS NOT NULL) AND (COALESCE(char_length(\"voidReason\"), 0) >= 3))))"},
		},
		Indexes: []string{
			"CREATE INDEX \"PmLetter_project_idx\" ON public.\"PmLetter\" USING btree (\"projectId\", \"letterDate\")",
			"CREATE INDEX \"PmLetter_replyTo_idx\" ON public.\"PmLetter\" USING btree (\"replyToId\")",
		},
	})
}
