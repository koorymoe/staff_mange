// موديل جدول "PmEquipmentPlan" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🔧 مركز القيادة ← خطة صيانة المعدات (12-11، الموجة الثانية ٢٨): لكل معدة بنود صيانة دورية، كل بند
// كل كذا ساعة تشغيل (من سجل التشغيل) أو كل كذا يوم أو الاثنين، ويبدأ عدّه من تاريخ وساعات أساس.
// الصيانة المسجلة على البند تصفّر عدّه. ماكو حذف: إيقاف البند بسبب.

package models

func init() {
	register(Table{
		Name: "PmEquipmentPlan",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "equipmentId", Type: "text", NotNull: true},
			{Name: "title", Type: "text", NotNull: true},
			{Name: "everyHours", Type: "integer"},
			{Name: "everyDays", Type: "integer"},
			{Name: "baseOn", Type: "date", NotNull: true},
			{Name: "baseHours", Type: "numeric(9,1)", NotNull: true, Default: "0"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "retiredAt", Type: "timestamp with time zone"},
			{Name: "retiredById", Type: "text"},
			{Name: "retireReason", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmEquipmentPlan_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmEquipmentPlan_equipmentId_fkey", Def: "FOREIGN KEY (\"equipmentId\") REFERENCES \"PmEquipment\"(id)"},
			{Name: "PmEquipmentPlan_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmEquipmentPlan_retiredById_fkey", Def: "FOREIGN KEY (\"retiredById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmEquipmentPlan_check", Def: "CHECK (((char_length(title) >= 3) AND (char_length(title) <= 120) AND ((\"everyHours\" IS NOT NULL) OR (\"everyDays\" IS NOT NULL)) AND ((\"everyHours\" IS NULL) OR ((\"everyHours\" >= 1) AND (\"everyHours\" <= 20000))) AND ((\"everyDays\" IS NULL) OR ((\"everyDays\" >= 1) AND (\"everyDays\" <= 3650))) AND (\"baseHours\" >= (0)::numeric)))"},
			{Name: "PmEquipmentPlan_retire_check", Def: "CHECK (((\"retiredAt\" IS NULL) OR ((\"retiredById\" IS NOT NULL) AND (COALESCE(char_length(\"retireReason\"), 0) >= 3))))"},
		},
		Indexes: []string{
			"CREATE INDEX \"PmEquipmentPlan_equipment_idx\" ON public.\"PmEquipmentPlan\" USING btree (\"equipmentId\")",
		},
	})
}
