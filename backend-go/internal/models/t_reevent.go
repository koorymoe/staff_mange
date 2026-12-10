// موديل جدول "ReEvent" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🕓 سجل العقار: كل حركة منو سواها ومتى — بنفس معاملة التعديل.

package models

func init() {
	register(Table{
		Name: "ReEvent",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "propertyId", Type: "text", NotNull: true},
			{Name: "actorId", Type: "text", NotNull: true},
			{Name: "action", Type: "text", NotNull: true},
			{Name: "detail", Type: "text", NotNull: true, Default: "''::text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "ReEvent_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "ReEvent_propertyId_fkey", Def: "FOREIGN KEY (\"propertyId\") REFERENCES \"ReProperty\"(id)"},
			{Name: "ReEvent_actorId_fkey", Def: "FOREIGN KEY (\"actorId\") REFERENCES \"Employee\"(id)"},
			{Name: "ReEvent_action_check", Def: "CHECK (((char_length(action) >= 2) AND (char_length(action) <= 80)))"},
		},
		Indexes: []string{
			"CREATE INDEX \"ReEvent_property_idx\" ON public.\"ReEvent\" USING btree (\"propertyId\", \"createdAt\" DESC)",
		},
	})
}
