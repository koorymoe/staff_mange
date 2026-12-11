// موديل جدول "PublicHoliday" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
//
// (المرحلة ٦ب — 12-11) العطل الرسمية على طريقة v2 (ATTENDANCE.md ١.٥، معتمدة من (ع) 12-02):
// «العطل الرسمية يحددها المالك بالنظام (يوم + اسم). باليوم المحدد ماحد ينحسب غايب، واللي
// يداوم عادي». عطلة وحدة لكل يوم. ماكو حذف ولا تعديل: الإيقاف بتاريخ وسبب ويبقى بالسجل.

package models

func init() {
	register(Table{
		Name: "PublicHoliday",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "gen_random_uuid()"},
			{Name: "day", Type: "date", NotNull: true},
			{Name: "name", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "createdById", Type: "text"},
			{Name: "stoppedAt", Type: "timestamp with time zone"},
			{Name: "stoppedById", Type: "text"},
			{Name: "stopReason", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PublicHoliday_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PublicHoliday_name_check", Def: "CHECK ((length(btrim(name)) >= 2))"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"PublicHoliday_day_live_uq\" ON public.\"PublicHoliday\" USING btree (day) WHERE (\"stoppedAt\" IS NULL)",
		},
	})
}
