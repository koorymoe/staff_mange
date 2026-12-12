// موديل جدول "PmCrewAssignment" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 👷 مركز القيادة ← توزيع الفرق على المواقع (الموجة الثانية ٣٦): يوم عمل فرقة بمشروع، بعدد الحاضرين
// المخطط ومرحلة اختيارية. الفرقة ما تنحجز بموقعين بنفس اليوم (فهرس فريد على غير الملغى). ماكو حذف:
// إلغاء بسبب.

package models

func init() {
	register(Table{
		Name: "PmCrewAssignment",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "crewId", Type: "text", NotNull: true},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "workDate", Type: "date", NotNull: true},
			{Name: "headcount", Type: "integer", NotNull: true},
			{Name: "taskId", Type: "text"},
			{Name: "note", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "cancelledAt", Type: "timestamp with time zone"},
			{Name: "cancelledById", Type: "text"},
			{Name: "cancelReason", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmCrewAssignment_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmCrewAssignment_crewId_fkey", Def: "FOREIGN KEY (\"crewId\") REFERENCES \"PmCrew\"(id)"},
			{Name: "PmCrewAssignment_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmCrewAssignment_taskId_fkey", Def: "FOREIGN KEY (\"taskId\") REFERENCES \"PmTask\"(id)"},
			{Name: "PmCrewAssignment_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmCrewAssignment_cancelledById_fkey", Def: "FOREIGN KEY (\"cancelledById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmCrewAssignment_text_check", Def: "CHECK (((headcount >= 1) AND (headcount <= 200) AND ((note IS NULL) OR (char_length(note) <= 300))))"},
			{Name: "PmCrewAssignment_cancel_check", Def: "CHECK (((\"cancelledAt\" IS NULL) OR ((\"cancelledById\" IS NOT NULL) AND (COALESCE(char_length(\"cancelReason\"), 0) >= 3))))"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"PmCrewAssignment_crew_day_key\" ON public.\"PmCrewAssignment\" USING btree (\"crewId\", \"workDate\") WHERE (\"cancelledAt\" IS NULL)",
			"CREATE INDEX \"PmCrewAssignment_project_idx\" ON public.\"PmCrewAssignment\" USING btree (\"projectId\", \"workDate\")",
		},
	})
}
