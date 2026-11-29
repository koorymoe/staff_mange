// موديل جدول "NetworkPresence" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.

package models

// (دازاي 11-29) أول وآخر مرة شفنا الموظف على شبكة الشركة باليوم — منها وقت الوصول ووقت القعدة بالشركة.
func init() {
	register(Table{
		Name: "NetworkPresence",
		Columns: []Column{
			{Name: "employeeId", Type: "text", NotNull: true},
			{Name: "day", Type: "date", NotNull: true},
			{Name: "firstSeen", Type: "timestamp without time zone", NotNull: true, Default: "CURRENT_TIMESTAMP"},
			{Name: "lastSeen", Type: "timestamp without time zone", NotNull: true, Default: "CURRENT_TIMESTAMP"},
		},
		Constraints: []Constraint{
			{Name: "NetworkPresence_pkey", Def: "PRIMARY KEY (\"employeeId\", day)"},
			{Name: "NetworkPresence_employeeId_fkey", Def: "FOREIGN KEY (\"employeeId\") REFERENCES \"Employee\"(id) ON DELETE CASCADE"},
		},
	})
}
