// موديل جدول "PmPermit" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 📜 مركز القيادة ← سجل الرخص والموافقات الرسمية (12-11، الموجة الثانية ٢٣): لكل مشروع رخصه وموافقاته
// من الجهات الرسمية (بلدية، كهرباء، دفاع مدني، ماء ومجاري…) برقم PRM-001. الحالة: قيد التحضير ←
// مقدّمة ← موافَق عليها أو مرفوضة. الموافقة إلها تاريخ انتهاء اختياري، والتجديد رخصة جديدة مربوطة
// بالقديمة. «مطلوبة قبل» تاريخ ينذر إذا فات وهي بعد ما انطت. ماكو حذف: إلغاء بسبب.

package models

func init() {
	register(Table{
		Name: "PmPermit",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "seq", Type: "integer", NotNull: true},
			{Name: "kind", Type: "text", NotNull: true},
			{Name: "authority", Type: "text", NotNull: true},
			{Name: "title", Type: "text", NotNull: true},
			{Name: "status", Type: "text", NotNull: true, Default: "'preparing'::text"},
			{Name: "refNo", Type: "text"},
			{Name: "neededBy", Type: "date"},
			{Name: "submittedOn", Type: "date"},
			{Name: "decidedOn", Type: "date"},
			{Name: "expiresOn", Type: "date"},
			{Name: "fee", Type: "numeric(14,0)"},
			{Name: "note", Type: "text"},
			{Name: "decisionNote", Type: "text"},
			{Name: "renewsId", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "voidedAt", Type: "timestamp with time zone"},
			{Name: "voidedById", Type: "text"},
			{Name: "voidReason", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmPermit_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmPermit_seq_key", Def: "UNIQUE (\"projectId\", seq)"},
			{Name: "PmPermit_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmPermit_renewsId_fkey", Def: "FOREIGN KEY (\"renewsId\") REFERENCES \"PmPermit\"(id)"},
			{Name: "PmPermit_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmPermit_voidedById_fkey", Def: "FOREIGN KEY (\"voidedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmPermit_kind_check", Def: "CHECK ((kind = ANY (ARRAY['building'::text, 'excavation'::text, 'road'::text, 'power'::text, 'solar_grid'::text, 'water'::text, 'civil_defense'::text, 'environment'::text, 'municipality'::text, 'safety'::text, 'other'::text])))"},
			{Name: "PmPermit_status_check", Def: "CHECK ((status = ANY (ARRAY['preparing'::text, 'submitted'::text, 'approved'::text, 'rejected'::text])))"},
			{Name: "PmPermit_text_check", Def: "CHECK (((seq >= 1) AND (char_length(authority) >= 2) AND (char_length(authority) <= 160) AND (char_length(title) >= 3) AND (char_length(title) <= 200) AND ((fee IS NULL) OR (fee >= (0)::numeric))))"},
			{Name: "PmPermit_flow_check", Def: "CHECK ((((status = 'preparing'::text) = (\"submittedOn\" IS NULL)) AND ((status = ANY (ARRAY['approved'::text, 'rejected'::text])) = (\"decidedOn\" IS NOT NULL)) AND ((\"decidedOn\" IS NULL) OR (\"decidedOn\" >= \"submittedOn\"))))"},
			{Name: "PmPermit_expiry_check", Def: "CHECK (((\"expiresOn\" IS NULL) OR ((status = 'approved'::text) AND (\"expiresOn\" > \"decidedOn\"))))"},
			{Name: "PmPermit_reject_check", Def: "CHECK (((status <> 'rejected'::text) OR (COALESCE(char_length(\"decisionNote\"), 0) >= 3)))"},
			{Name: "PmPermit_renews_check", Def: "CHECK (((\"renewsId\" IS NULL) OR (\"renewsId\" <> id)))"},
			{Name: "PmPermit_void_check", Def: "CHECK (((\"voidedAt\" IS NULL) OR ((\"voidedById\" IS NOT NULL) AND (COALESCE(char_length(\"voidReason\"), 0) >= 3))))"},
		},
		Indexes: []string{
			"CREATE INDEX \"PmPermit_project_idx\" ON public.\"PmPermit\" USING btree (\"projectId\", status)",
			"CREATE INDEX \"PmPermit_renews_idx\" ON public.\"PmPermit\" USING btree (\"renewsId\")",
		},
	})
}
