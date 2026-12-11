// موديل جدول "PmTransmittal" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 📨 مركز القيادة ← كتب إرسال المخططات (12-11، الموجة الثانية ٣٠): كل إرسالية مخططات لجهة (الاستشاري،
// المالك، مقاول الباطن، الموقع) برقم TR-001 وغرضها وتاريخها، والمراجعات اللي بيها بجدول PmTransmittalItem.
// الاستلام يتسجّل بتاريخه واسم المستلم. ماكو حذف: إلغاء بسبب.

package models

func init() {
	register(Table{
		Name: "PmTransmittal",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "seq", Type: "integer", NotNull: true},
			{Name: "recipient", Type: "text", NotNull: true},
			{Name: "purpose", Type: "text", NotNull: true},
			{Name: "sentOn", Type: "date", NotNull: true},
			{Name: "note", Type: "text"},
			{Name: "ackOn", Type: "date"},
			{Name: "ackBy", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "voidedAt", Type: "timestamp with time zone"},
			{Name: "voidedById", Type: "text"},
			{Name: "voidReason", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmTransmittal_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmTransmittal_seq_key", Def: "UNIQUE (\"projectId\", seq)"},
			{Name: "PmTransmittal_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmTransmittal_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmTransmittal_voidedById_fkey", Def: "FOREIGN KEY (\"voidedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmTransmittal_purpose_check", Def: "CHECK ((purpose = ANY (ARRAY['review'::text, 'construction'::text, 'as_built'::text, 'info'::text, 'tender'::text])))"},
			{Name: "PmTransmittal_text_check", Def: "CHECK (((seq >= 1) AND (char_length(recipient) >= 2) AND (char_length(recipient) <= 160) AND ((note IS NULL) OR (char_length(note) <= 500)) AND ((\"ackBy\" IS NULL) OR (char_length(\"ackBy\") <= 120))))"},
			{Name: "PmTransmittal_ack_check", Def: "CHECK ((((\"ackOn\" IS NULL) OR (\"ackOn\" >= \"sentOn\")) AND ((\"ackBy\" IS NULL) OR (\"ackOn\" IS NOT NULL))))"},
			{Name: "PmTransmittal_void_check", Def: "CHECK (((\"voidedAt\" IS NULL) OR ((\"voidedById\" IS NOT NULL) AND (COALESCE(char_length(\"voidReason\"), 0) >= 3))))"},
		},
		Indexes: []string{
			"CREATE INDEX \"PmTransmittal_project_idx\" ON public.\"PmTransmittal\" USING btree (\"projectId\", \"sentOn\")",
		},
	})
}
