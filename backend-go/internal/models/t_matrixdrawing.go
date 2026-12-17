// موديل جدول "MatrixDrawing" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
//
// مخططات ماتركس (ع 12-17): كهرباء، معماري مع الكاميرات والشبكة، طوبولوجيا الشبكة، وصور تصورية.
// المواصفة (spec) تنحفظ حتى الرسمة تنعاد وتنعدّل، والأوراق (svgs) لقطة ثابتة مثل ما شافها الموظف.

package models

func init() {
	register(Table{
		Name: "MatrixDrawing",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true},
			{Name: "employeeId", Type: "text", NotNull: true},
			{Name: "kind", Type: "text", NotNull: true},
			{Name: "title", Type: "text", NotNull: true},
			{Name: "spec", Type: "text", NotNull: true, Default: "'{}'::text"},
			{Name: "svgs", Type: "text", NotNull: true, Default: "'[]'::text"},
			{Name: "dxf", Type: "text"},
			{Name: "fileKey", Type: "text"},
			{Name: "summary", Type: "text", NotNull: true, Default: "''::text"},
			{Name: "warnings", Type: "text", NotNull: true, Default: "'[]'::text"},
			{Name: "createdAt", Type: "timestamp without time zone", NotNull: true, Default: "CURRENT_TIMESTAMP"},
		},
		Constraints: []Constraint{
			{Name: "MatrixDrawing_employeeId_fkey", Def: "FOREIGN KEY (\"employeeId\") REFERENCES \"Employee\"(id) ON DELETE CASCADE"},
			{Name: "MatrixDrawing_kind_check", Def: "CHECK ((kind = ANY (ARRAY['electrical'::text, 'floorplan'::text, 'network'::text, 'render'::text])))"},
			{Name: "MatrixDrawing_pkey", Def: "PRIMARY KEY (id)"},
		},
		Indexes: []string{
			"CREATE INDEX \"MatrixDrawing_employee\" ON public.\"MatrixDrawing\" USING btree (\"employeeId\", \"createdAt\")",
		},
	})
}
