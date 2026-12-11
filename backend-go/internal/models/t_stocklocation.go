// موديل جدول "StockLocation" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
//
// (المرحلة ٧ — 12-11) المخزن بالرصيد على قواعد v2 (INVENTORY ٢.٣): مخزن واحد بأكثر من موقع
// (الرئيسي، الطاقة الشمسية…) تنضاف من الصفحة. ماكو حذف — إيقاف بسبب.

package models

func init() {
	register(Table{
		Name: "StockLocation",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "name", Type: "text", NotNull: true},
			{Name: "active", Type: "boolean", NotNull: true, Default: "true"},
			{Name: "reason", Type: "text"},
			{Name: "createdById", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "StockLocation_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "StockLocation_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "StockLocation_name_check", Def: "CHECK (((length(btrim(name)) >= 2) AND (length(btrim(name)) <= 80)))"},
			{Name: "StockLocation_reason_check", Def: "CHECK ((active OR (length(btrim(COALESCE(reason, ''::text))) >= 3)))"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"StockLocation_name_active\" ON public.\"StockLocation\" USING btree (name) WHERE active",
		},
	})
}
