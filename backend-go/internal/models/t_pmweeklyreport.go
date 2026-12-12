// موديل جدول "PmWeeklyReport" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🗓️ مركز القيادة ← التقرير الأسبوعي للزبون (12-12، الموجة الثانية ٣٧): تقرير WR-001 لكل أسبوع
// (يبدي السبت) يطلع من بيانات المشروع، ويا كلمة مدير المشروع. عند الإصدار تنحفظ صورة كاملة من
// الأرقام (snapshot) فالتقرير يبقى نفسه لو تغيّرت البيانات بعدين، والتقرير الجاي يحسب التقدم من
// هذي الصورة. تقرير واحد فعّال لكل أسبوع. ماكو حذف: إلغاء بسبب.

package models

func init() {
	register(Table{
		Name: "PmWeeklyReport",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "seq", Type: "integer", NotNull: true},
			{Name: "weekStart", Type: "date", NotNull: true},
			{Name: "actualPct", Type: "numeric(5,2)", NotNull: true},
			{Name: "plannedPct", Type: "numeric(5,2)", NotNull: true},
			{Name: "snapshot", Type: "jsonb", NotNull: true},
			{Name: "summary", Type: "text", NotNull: true},
			{Name: "issues", Type: "text"},
			{Name: "nextWeek", Type: "text"},
			{Name: "sentTo", Type: "text"},
			{Name: "issuedOn", Type: "date", NotNull: true},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "voidedAt", Type: "timestamp with time zone"},
			{Name: "voidedById", Type: "text"},
			{Name: "voidReason", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmWeeklyReport_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmWeeklyReport_seq_key", Def: "UNIQUE (\"projectId\", seq)"},
			{Name: "PmWeeklyReport_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmWeeklyReport_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmWeeklyReport_voidedById_fkey", Def: "FOREIGN KEY (\"voidedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmWeeklyReport_text_check", Def: "CHECK (((seq >= 1) AND (char_length(summary) >= 10) AND (char_length(summary) <= 3000) AND ((issues IS NULL) OR (char_length(issues) <= 3000)) AND ((\"nextWeek\" IS NULL) OR (char_length(\"nextWeek\") <= 3000)) AND ((\"sentTo\" IS NULL) OR (char_length(\"sentTo\") <= 160))))"},
			{Name: "PmWeeklyReport_pct_check", Def: "CHECK (((\"actualPct\" >= (0)::numeric) AND (\"actualPct\" <= (100)::numeric) AND ((\"plannedPct\" >= (0)::numeric) AND (\"plannedPct\" <= (100)::numeric))))"},
			{Name: "PmWeeklyReport_week_check", Def: "CHECK (((EXTRACT(dow FROM \"weekStart\") = (6)::numeric) AND (\"issuedOn\" >= \"weekStart\")))"},
			{Name: "PmWeeklyReport_void_check", Def: "CHECK (((\"voidedAt\" IS NULL) OR ((\"voidedById\" IS NOT NULL) AND (COALESCE(char_length(\"voidReason\"), 0) >= 3))))"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"PmWeeklyReport_week_key\" ON public.\"PmWeeklyReport\" USING btree (\"projectId\", \"weekStart\") WHERE (\"voidedAt\" IS NULL)",
		},
	})
}
