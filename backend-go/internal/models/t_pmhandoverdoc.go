// موديل جدول "PmHandoverDoc" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 📦 مركز القيادة ← ملف التسليم والضمانات (12-11، الموجة الثانية ٢٤): كل ما يُسلَّم للزبون مع المشروع
// برقم HD-001: المخططات كما نُفذت، أدلة التشغيل، تقارير الفحص، ضمانات المصنّع (بالأرقام التسلسلية
// وتاريخ البداية والنهاية)، التدريب، المفاتيح، المواد الاحتياطية. الحالة: بالانتظار ← استُلم من
// المورد أو المقاول ← سُلّم للزبون (لمن وبأي تاريخ)، أو أُعفي باتفاق (بسبب). ماكو حذف: إلغاء بسبب.

package models

func init() {
	register(Table{
		Name: "PmHandoverDoc",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "seq", Type: "integer", NotNull: true},
			{Name: "kind", Type: "text", NotNull: true},
			{Name: "title", Type: "text", NotNull: true},
			{Name: "required", Type: "boolean", NotNull: true, Default: "true"},
			{Name: "source", Type: "text"},
			{Name: "status", Type: "text", NotNull: true, Default: "'pending'::text"},
			{Name: "receivedOn", Type: "date"},
			{Name: "deliveredOn", Type: "date"},
			{Name: "deliveredTo", Type: "text"},
			{Name: "waiveNote", Type: "text"},
			{Name: "serials", Type: "text"},
			{Name: "warrantyFrom", Type: "date"},
			{Name: "warrantyUntil", Type: "date"},
			{Name: "note", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "voidedAt", Type: "timestamp with time zone"},
			{Name: "voidedById", Type: "text"},
			{Name: "voidReason", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmHandoverDoc_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmHandoverDoc_seq_key", Def: "UNIQUE (\"projectId\", seq)"},
			{Name: "PmHandoverDoc_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmHandoverDoc_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmHandoverDoc_voidedById_fkey", Def: "FOREIGN KEY (\"voidedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmHandoverDoc_kind_check", Def: "CHECK ((kind = ANY (ARRAY['as_built'::text, 'om_manual'::text, 'test_report'::text, 'warranty'::text, 'certificate'::text, 'training'::text, 'keys'::text, 'spares'::text, 'other'::text])))"},
			{Name: "PmHandoverDoc_status_check", Def: "CHECK ((status = ANY (ARRAY['pending'::text, 'received'::text, 'delivered'::text, 'waived'::text])))"},
			{Name: "PmHandoverDoc_text_check", Def: "CHECK (((seq >= 1) AND (char_length(title) >= 3) AND (char_length(title) <= 200) AND ((source IS NULL) OR (char_length(source) <= 160))))"},
			{Name: "PmHandoverDoc_flow_check", Def: "CHECK ((((status = 'received'::text) <= (\"receivedOn\" IS NOT NULL)) AND ((status = 'delivered'::text) = (\"deliveredOn\" IS NOT NULL)) AND ((status <> 'delivered'::text) OR (COALESCE(char_length(\"deliveredTo\"), 0) >= 2)) AND ((status <> 'pending'::text) OR ((\"receivedOn\" IS NULL) AND (\"deliveredOn\" IS NULL))) AND ((\"deliveredOn\" IS NULL) OR (\"receivedOn\" IS NULL) OR (\"deliveredOn\" >= \"receivedOn\"))))"},
			{Name: "PmHandoverDoc_waive_check", Def: "CHECK (((status <> 'waived'::text) OR (COALESCE(char_length(\"waiveNote\"), 0) >= 3)))"},
			{Name: "PmHandoverDoc_warranty_check", Def: "CHECK ((((kind = 'warranty'::text) OR ((\"warrantyFrom\" IS NULL) AND (\"warrantyUntil\" IS NULL))) AND ((\"warrantyUntil\" IS NULL) OR (\"warrantyFrom\" IS NULL) OR (\"warrantyUntil\" > \"warrantyFrom\"))))"},
			{Name: "PmHandoverDoc_void_check", Def: "CHECK (((\"voidedAt\" IS NULL) OR ((\"voidedById\" IS NOT NULL) AND (COALESCE(char_length(\"voidReason\"), 0) >= 3))))"},
		},
		Indexes: []string{
			"CREATE INDEX \"PmHandoverDoc_project_idx\" ON public.\"PmHandoverDoc\" USING btree (\"projectId\", status)",
			"CREATE INDEX \"PmHandoverDoc_warranty_idx\" ON public.\"PmHandoverDoc\" USING btree (\"warrantyUntil\") WHERE (kind = 'warranty'::text)",
		},
	})
}
