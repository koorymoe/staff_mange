// موديل جدول "PmDailyLog" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 📒 يومية الموقع: كم عامل، الجو، شنو انسوى، وشنو المشاكل — وحدة لكل يوم.

package models

func init() {
	register(Table{
		Name: "PmDailyLog",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "logDate", Type: "date", NotNull: true},
			{Name: "workers", Type: "integer", NotNull: true, Default: "0"},
			{Name: "weather", Type: "text"},
			{Name: "summary", Type: "text", NotNull: true},
			{Name: "problems", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "updatedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "PmDailyLog_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmDailyLog_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmDailyLog_project_day_key", Def: "UNIQUE (\"projectId\", \"logDate\")"},
			{Name: "PmDailyLog_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmDailyLog_summary_check", Def: "CHECK (((char_length(summary) >= 3) AND (char_length(summary) <= 4000)))"},
			{Name: "PmDailyLog_workers_check", Def: "CHECK (((workers >= 0) AND (workers <= 5000)))"},
		},
	})
}
