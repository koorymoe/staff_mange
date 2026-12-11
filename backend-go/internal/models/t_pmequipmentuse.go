// موديل جدول "PmEquipmentUse" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🚜 تشغيل معدة على مشروع بيوم (12-11، الموجة الثانية ١٧): الساعات × كلفة الساعة وقتها = المبلغ،
// وإذا المبلغ أكثر من صفر ينكتب مصروفاً (PmCost فئة المعدات) على المشروع بنفس المعاملة (costId).
// الإلغاء بسبب يلغي المصروف معه.

package models

func init() {
	register(Table{
		Name: "PmEquipmentUse",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "equipmentId", Type: "text", NotNull: true},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "useDate", Type: "date", NotNull: true},
			{Name: "hours", Type: "numeric(4,1)", NotNull: true},
			{Name: "rate", Type: "numeric(14,0)", NotNull: true},
			{Name: "amount", Type: "numeric(14,0)", NotNull: true},
			{Name: "costId", Type: "text"},
			{Name: "note", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "voidedAt", Type: "timestamp with time zone"},
			{Name: "voidedById", Type: "text"},
			{Name: "voidReason", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmEquipmentUse_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmEquipmentUse_costId_key", Def: "UNIQUE (\"costId\")"},
			{Name: "PmEquipmentUse_equipmentId_fkey", Def: "FOREIGN KEY (\"equipmentId\") REFERENCES \"PmEquipment\"(id)"},
			{Name: "PmEquipmentUse_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmEquipmentUse_costId_fkey", Def: "FOREIGN KEY (\"costId\") REFERENCES \"PmCost\"(id)"},
			{Name: "PmEquipmentUse_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmEquipmentUse_voidedById_fkey", Def: "FOREIGN KEY (\"voidedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmEquipmentUse_hours_check", Def: "CHECK (((hours > (0)::numeric) AND (hours <= (24)::numeric)))"},
			{Name: "PmEquipmentUse_amount_check", Def: "CHECK (((rate >= (0)::numeric) AND (amount >= (0)::numeric) AND ((amount = (0)::numeric) = (\"costId\" IS NULL))))"},
			{Name: "PmEquipmentUse_void_check", Def: "CHECK (((\"voidedAt\" IS NULL) OR ((\"voidedById\" IS NOT NULL) AND (COALESCE(char_length(\"voidReason\"), 0) >= 3))))"},
		},
		Indexes: []string{
			"CREATE INDEX \"PmEquipmentUse_equip_idx\" ON public.\"PmEquipmentUse\" USING btree (\"equipmentId\", \"useDate\")",
			"CREATE INDEX \"PmEquipmentUse_project_idx\" ON public.\"PmEquipmentUse\" USING btree (\"projectId\", \"useDate\")",
		},
	})
}
