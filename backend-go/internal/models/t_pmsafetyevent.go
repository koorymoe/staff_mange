// موديل جدول "PmSafetyEvent" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🦺 مركز القيادة ← سجل السلامة (12-12، الموجة الثانية ٣٣): كل حادث أو ملاحظة سلامة بالموقع برقم
// HSE-001 لكل مشروع: كاد أن يقع، تصرف أو وضع غير آمن، إسعاف أولي، علاج طبي، إصابة مع انقطاع، ضرر،
// حريق، حادث كهربائي، بيئي. ينغلق بتاريخ وبسبب جذري (إجباري للإصابات والأضرار) بعد ما تخلص إجراءاته
// التصحيحية. للتعلّم والوقاية بس — ماكو غرامات. ماكو حذف: إلغاء بسبب.

package models

func init() {
	register(Table{
		Name: "PmSafetyEvent",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "seq", Type: "integer", NotNull: true},
			{Name: "kind", Type: "text", NotNull: true},
			{Name: "severity", Type: "text", NotNull: true, Default: "'low'::text"},
			{Name: "occurredOn", Type: "date", NotNull: true},
			{Name: "place", Type: "text"},
			{Name: "description", Type: "text", NotNull: true},
			{Name: "immediateAction", Type: "text"},
			{Name: "personName", Type: "text"},
			{Name: "lostDays", Type: "integer"},
			{Name: "status", Type: "text", NotNull: true, Default: "'open'::text"},
			{Name: "rootCause", Type: "text"},
			{Name: "closedOn", Type: "date"},
			{Name: "closedById", Type: "text"},
			{Name: "closeNote", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "voidedAt", Type: "timestamp with time zone"},
			{Name: "voidedById", Type: "text"},
			{Name: "voidReason", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmSafetyEvent_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmSafetyEvent_seq_key", Def: "UNIQUE (\"projectId\", seq)"},
			{Name: "PmSafetyEvent_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmSafetyEvent_closedById_fkey", Def: "FOREIGN KEY (\"closedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmSafetyEvent_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmSafetyEvent_voidedById_fkey", Def: "FOREIGN KEY (\"voidedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmSafetyEvent_kind_check", Def: "CHECK ((kind = ANY (ARRAY['near_miss'::text, 'unsafe_act'::text, 'unsafe_condition'::text, 'first_aid'::text, 'medical'::text, 'lost_time'::text, 'property_damage'::text, 'fire'::text, 'electrical'::text, 'environment'::text])))"},
			{Name: "PmSafetyEvent_severity_check", Def: "CHECK ((severity = ANY (ARRAY['low'::text, 'medium'::text, 'high'::text])))"},
			{Name: "PmSafetyEvent_status_check", Def: "CHECK ((status = ANY (ARRAY['open'::text, 'closed'::text])))"},
			{Name: "PmSafetyEvent_text_check", Def: "CHECK (((seq >= 1) AND (char_length(description) >= 5) AND (char_length(description) <= 2000) AND ((place IS NULL) OR (char_length(place) <= 160)) AND ((\"personName\" IS NULL) OR (char_length(\"personName\") <= 120))))"},
			{Name: "PmSafetyEvent_lost_check", Def: "CHECK (((\"lostDays\" IS NULL) OR ((kind = 'lost_time'::text) AND (\"lostDays\" >= 0) AND (\"lostDays\" <= 365))))"},
			{Name: "PmSafetyEvent_close_check", Def: "CHECK ((((status = 'open'::text) = (\"closedOn\" IS NULL)) AND ((\"closedOn\" IS NULL) = (\"closedById\" IS NULL)) AND ((\"closedOn\" IS NULL) OR (\"closedOn\" >= \"occurredOn\"))))"},
			{Name: "PmSafetyEvent_root_check", Def: "CHECK (((status = 'open'::text) OR (kind = ANY (ARRAY['near_miss'::text, 'unsafe_act'::text, 'unsafe_condition'::text])) OR (COALESCE(char_length(\"rootCause\"), 0) >= 3)))"},
			{Name: "PmSafetyEvent_void_check", Def: "CHECK (((\"voidedAt\" IS NULL) OR ((\"voidedById\" IS NOT NULL) AND (COALESCE(char_length(\"voidReason\"), 0) >= 3))))"},
		},
		Indexes: []string{
			"CREATE INDEX \"PmSafetyEvent_project_idx\" ON public.\"PmSafetyEvent\" USING btree (\"projectId\", status)",
		},
	})
}
