// موديل جدول "BookingPartner" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.

package models

// (دازاي 12-01) شركاء البروشور: كل شريك عنده مفتاح يسجّل حجوزات «بانتظار التثبيت».
// المفتاح ينحفظ hash (sha256) بس — ينعرض للمالك مرة وحدة وقت الإنشاء.
func init() {
	register(Table{
		Name: "BookingPartner",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true},
			{Name: "name", Type: "text", NotNull: true},
			{Name: "keyHash", Type: "text", NotNull: true},
			{Name: "keyHint", Type: "text", NotNull: true},
			{Name: "active", Type: "boolean", NotNull: true, Default: "true"},
			{Name: "createdById", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "lastUsedAt", Type: "timestamp with time zone"},
			{Name: "bookings", Type: "integer", NotNull: true, Default: "0"},
		},
		Constraints: []Constraint{
			{Name: "BookingPartner_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "BookingPartner_keyHash_key", Def: "UNIQUE (\"keyHash\")"},
		},
	})
}
