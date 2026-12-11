// موديل جدول "PmTransmittalItem" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 📨 مركز القيادة ← بنود كتاب الإرسال (12-11، الموجة الثانية ٣٠): كل مراجعة مخطط داخل الإرسالية وعدد نسخها.
// البند يتبع كتابه: يتلغى ويّاه، فما إله إلغاء لحاله.

package models

func init() {
	register(Table{
		Name: "PmTransmittalItem",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "transmittalId", Type: "text", NotNull: true},
			{Name: "revisionId", Type: "text", NotNull: true},
			{Name: "copies", Type: "integer", NotNull: true, Default: "1"},
		},
		Constraints: []Constraint{
			{Name: "PmTransmittalItem_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmTransmittalItem_rev_key", Def: "UNIQUE (\"transmittalId\", \"revisionId\")"},
			{Name: "PmTransmittalItem_transmittalId_fkey", Def: "FOREIGN KEY (\"transmittalId\") REFERENCES \"PmTransmittal\"(id)"},
			{Name: "PmTransmittalItem_revisionId_fkey", Def: "FOREIGN KEY (\"revisionId\") REFERENCES \"PmDrawingRev\"(id)"},
			{Name: "PmTransmittalItem_copies_check", Def: "CHECK (((copies >= 1) AND (copies <= 100)))"},
		},
		Indexes: []string{
			"CREATE INDEX \"PmTransmittalItem_rev_idx\" ON public.\"PmTransmittalItem\" USING btree (\"revisionId\")",
		},
	})
}
