// موديل جدول "PmEquipmentService" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🔧 مركز القيادة ← سجل صيانة المعدات (12-11، الموجة الثانية ٢٨): كل صيانة دورية أو تصليح أو فحص
// بتاريخها وساعات المعدة وقتها وكلفتها ومنو سواها. إذا انربطت ببند خطة تصفّر عدّه، وإذا انربطت بمشروع
// تنكتب كلفتها مصروفاً عليه بنفس المعاملة (وتنلغى وياها). ماكو حذف: إلغاء بسبب.

package models

func init() {
	register(Table{
		Name: "PmEquipmentService",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "equipmentId", Type: "text", NotNull: true},
			{Name: "planId", Type: "text"},
			{Name: "kind", Type: "text", NotNull: true},
			{Name: "servicedOn", Type: "date", NotNull: true},
			{Name: "hoursAt", Type: "numeric(9,1)", NotNull: true},
			{Name: "description", Type: "text", NotNull: true},
			{Name: "vendor", Type: "text"},
			{Name: "cost", Type: "numeric(14,0)"},
			{Name: "projectId", Type: "text"},
			{Name: "costId", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "voidedAt", Type: "timestamp with time zone"},
			{Name: "voidedById", Type: "text"},
			{Name: "voidReason", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmEquipmentService_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmEquipmentService_equipmentId_fkey", Def: "FOREIGN KEY (\"equipmentId\") REFERENCES \"PmEquipment\"(id)"},
			{Name: "PmEquipmentService_planId_fkey", Def: "FOREIGN KEY (\"planId\") REFERENCES \"PmEquipmentPlan\"(id)"},
			{Name: "PmEquipmentService_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmEquipmentService_costId_fkey", Def: "FOREIGN KEY (\"costId\") REFERENCES \"PmCost\"(id)"},
			{Name: "PmEquipmentService_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmEquipmentService_voidedById_fkey", Def: "FOREIGN KEY (\"voidedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmEquipmentService_kind_check", Def: "CHECK ((kind = ANY (ARRAY['preventive'::text, 'repair'::text, 'inspection'::text])))"},
			{Name: "PmEquipmentService_check", Def: "CHECK (((char_length(description) >= 3) AND (char_length(description) <= 300) AND (\"hoursAt\" >= (0)::numeric) AND ((cost IS NULL) OR (cost >= (0)::numeric)) AND ((vendor IS NULL) OR (char_length(vendor) <= 160)) AND ((\"costId\" IS NULL) OR (\"projectId\" IS NOT NULL))))"},
			{Name: "PmEquipmentService_void_check", Def: "CHECK (((\"voidedAt\" IS NULL) OR ((\"voidedById\" IS NOT NULL) AND (COALESCE(char_length(\"voidReason\"), 0) >= 3))))"},
		},
		Indexes: []string{
			"CREATE INDEX \"PmEquipmentService_equipment_idx\" ON public.\"PmEquipmentService\" USING btree (\"equipmentId\", \"servicedOn\")",
			"CREATE INDEX \"PmEquipmentService_plan_idx\" ON public.\"PmEquipmentService\" USING btree (\"planId\")",
		},
	})
}
