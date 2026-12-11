// موديل جدول "PmPartyRating" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// ⭐ مركز القيادة ← تقييم مقاولي الباطن والموردين (12-11، الموجة الثانية ٢٢): تقييم من 1 إلى 5 على
// الجودة والالتزام بالوقت والسلامة (أو «لا تنطبق» للمورد) والتعاون، مربوط اختيارياً بمشروع وعقد باطن.
// أي درجة 2 أو أقل تحتاج ملاحظة تبررها. تقييم فقط — ماكو غرامات. ماكو حذف: إلغاء بسبب.

package models

func init() {
	register(Table{
		Name: "PmPartyRating",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "partyId", Type: "text", NotNull: true},
			{Name: "projectId", Type: "text"},
			{Name: "subcontractId", Type: "text"},
			{Name: "ratedOn", Type: "date", NotNull: true},
			{Name: "quality", Type: "integer", NotNull: true},
			{Name: "schedule", Type: "integer", NotNull: true},
			{Name: "safety", Type: "integer"},
			{Name: "cooperation", Type: "integer", NotNull: true},
			{Name: "note", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "voidedAt", Type: "timestamp with time zone"},
			{Name: "voidedById", Type: "text"},
			{Name: "voidReason", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmPartyRating_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmPartyRating_partyId_fkey", Def: "FOREIGN KEY (\"partyId\") REFERENCES \"PmParty\"(id)"},
			{Name: "PmPartyRating_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmPartyRating_subcontractId_fkey", Def: "FOREIGN KEY (\"subcontractId\") REFERENCES \"PmSubcontract\"(id)"},
			{Name: "PmPartyRating_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmPartyRating_voidedById_fkey", Def: "FOREIGN KEY (\"voidedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmPartyRating_scores_check", Def: "CHECK (((quality >= 1) AND (quality <= 5) AND ((schedule >= 1) AND (schedule <= 5)) AND ((cooperation >= 1) AND (cooperation <= 5)) AND ((safety IS NULL) OR ((safety >= 1) AND (safety <= 5)))))"},
			{Name: "PmPartyRating_low_note_check", Def: "CHECK (((LEAST(quality, schedule, cooperation, COALESCE(safety, 5)) > 2) OR (COALESCE(char_length(note), 0) >= 3)))"},
			{Name: "PmPartyRating_sub_check", Def: "CHECK (((\"subcontractId\" IS NULL) OR (\"projectId\" IS NOT NULL)))"},
			{Name: "PmPartyRating_void_check", Def: "CHECK (((\"voidedAt\" IS NULL) OR ((\"voidedById\" IS NOT NULL) AND (COALESCE(char_length(\"voidReason\"), 0) >= 3))))"},
		},
		Indexes: []string{
			"CREATE INDEX \"PmPartyRating_party_idx\" ON public.\"PmPartyRating\" USING btree (\"partyId\", \"ratedOn\")",
		},
	})
}
