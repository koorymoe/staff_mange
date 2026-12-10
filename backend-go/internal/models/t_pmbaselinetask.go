// موديل جدول "PmBaselineTask" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 📌 مراحل خط الأساس: تواريخ ووزن كل مرحلة لحظة التجميد.

package models

func init() {
	register(Table{
		Name: "PmBaselineTask",
		Columns: []Column{
			{Name: "baselineId", Type: "text", NotNull: true},
			{Name: "taskId", Type: "text", NotNull: true},
			{Name: "plannedStart", Type: "date", NotNull: true},
			{Name: "plannedEnd", Type: "date", NotNull: true},
			{Name: "weight", Type: "numeric(8,2)", NotNull: true},
		},
		Constraints: []Constraint{
			{Name: "PmBaselineTask_pkey", Def: "PRIMARY KEY (\"baselineId\", \"taskId\")"},
			{Name: "PmBaselineTask_baselineId_fkey", Def: "FOREIGN KEY (\"baselineId\") REFERENCES \"PmBaseline\"(id)"},
			{Name: "PmBaselineTask_taskId_fkey", Def: "FOREIGN KEY (\"taskId\") REFERENCES \"PmTask\"(id)"},
			{Name: "PmBaselineTask_dates_check", Def: "CHECK ((\"plannedEnd\" >= \"plannedStart\"))"},
		},
	})
}
