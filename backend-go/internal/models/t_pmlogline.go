// موديل جدول "PmLogLine" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 📋 مركز القيادة ← التقرير اليومي الكامل (12-11، الموجة الثانية ١٦): يومية الموقع صار بيها
// تفاصيل: العمالة حسب المهنة (كادرنا أو مقاول باطن) وساعاتها، والمعدات (مملوكة أو مؤجرة) وساعات
// تشغيلها، والتوقفات وأسبابها ومدتها. منها ينرسم مخطط الموارد (رجل·ساعة، معدة·ساعة). ماكو حذف: إلغاء بسبب.

package models

func init() {
	register(Table{
		Name: "PmLogLine",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "logId", Type: "text", NotNull: true},
			{Name: "kind", Type: "text", NotNull: true},
			{Name: "category", Type: "text", NotNull: true},
			{Name: "label", Type: "text", NotNull: true},
			{Name: "partyId", Type: "text"},
			{Name: "qty", Type: "integer"},
			{Name: "hours", Type: "numeric(4,1)", NotNull: true},
			{Name: "note", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "voidedAt", Type: "timestamp with time zone"},
			{Name: "voidedById", Type: "text"},
			{Name: "voidReason", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmLogLine_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmLogLine_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmLogLine_logId_fkey", Def: "FOREIGN KEY (\"logId\") REFERENCES \"PmDailyLog\"(id)"},
			{Name: "PmLogLine_partyId_fkey", Def: "FOREIGN KEY (\"partyId\") REFERENCES \"PmParty\"(id)"},
			{Name: "PmLogLine_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmLogLine_voidedById_fkey", Def: "FOREIGN KEY (\"voidedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmLogLine_kind_check", Def: "CHECK ((((kind = 'crew'::text) AND (category = ANY (ARRAY['own'::text, 'sub'::text])) AND (COALESCE(qty, 0) >= 1) AND (qty <= 2000)) OR ((kind = 'equipment'::text) AND (category = ANY (ARRAY['owned'::text, 'rented'::text])) AND (COALESCE(qty, 0) >= 1) AND (qty <= 500)) OR ((kind = 'stoppage'::text) AND (category = ANY (ARRAY['weather'::text, 'materials'::text, 'design'::text, 'client'::text, 'permits'::text, 'safety'::text, 'equipment'::text, 'labour'::text, 'power'::text, 'other'::text])) AND (qty IS NULL))))"},
			{Name: "PmLogLine_hours_check", Def: "CHECK (((hours > (0)::numeric) AND (hours <= (24)::numeric)))"},
			{Name: "PmLogLine_label_check", Def: "CHECK (((char_length(label) >= 2) AND (char_length(label) <= 120)))"},
			{Name: "PmLogLine_party_check", Def: "CHECK (((\"partyId\" IS NULL) OR (category = ANY (ARRAY['sub'::text, 'rented'::text]))))"},
			{Name: "PmLogLine_void_check", Def: "CHECK (((\"voidedAt\" IS NULL) OR ((\"voidedById\" IS NOT NULL) AND (COALESCE(char_length(\"voidReason\"), 0) >= 3))))"},
		},
		Indexes: []string{
			"CREATE INDEX \"PmLogLine_log_idx\" ON public.\"PmLogLine\" USING btree (\"logId\")",
			"CREATE INDEX \"PmLogLine_project_idx\" ON public.\"PmLogLine\" USING btree (\"projectId\", kind)",
		},
	})
}
