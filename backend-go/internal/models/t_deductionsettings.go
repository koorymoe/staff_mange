// موديل جدول "DeductionSettings" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
//
// (دازاي 12-12) إعدادات الخصم — صف واحد: السقف الشهري لكل موظف (نسبة من راتبه، ومبلغ لمن ما عنده
// راتب مسجّل) ومدة الاعتراض بالأيام (لائحة العمل م٦/ف٤: سبعة أيام).

package models

func init() {
	register(Table{
		Name: "DeductionSettings",
		Columns: []Column{
			{Name: "id", Type: "integer", NotNull: true, Default: "1"},
			{Name: "monthlyCapPct", Type: "numeric(5,2)", NotNull: true, Default: "10"},
			{Name: "monthlyCapIQD", Type: "bigint", NotNull: true, Default: "100000"},
			{Name: "objectionDays", Type: "integer", NotNull: true, Default: "7"},
			{Name: "updatedById", Type: "text"},
			{Name: "updatedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "DeductionSettings_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "DeductionSettings_single_row", Def: "CHECK ((id = 1))"},
			{Name: "DeductionSettings_updatedById_fkey", Def: "FOREIGN KEY (\"updatedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "DeductionSettings_cap_check", Def: "CHECK (((\"monthlyCapPct\" >= (0)::numeric) AND (\"monthlyCapPct\" <= (50)::numeric) AND (\"monthlyCapIQD\" >= 0)))"},
			{Name: "DeductionSettings_days_check", Def: "CHECK (((\"objectionDays\" >= 1) AND (\"objectionDays\" <= 30)))"},
		},
	})
}
