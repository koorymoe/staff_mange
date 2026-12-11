// موديل جدول "PmTender" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 📨 مركز القيادة ← المناقصات والتسعير (12-11، الموجة الثانية ١٩): مناقصة وحدة لكل مشروع بمرحلة العطاء.
// المسار: قرار الدخول (go / no_go بسبب) ← التقديم بسعر (ويا لقطة من كلفة وسعر جدول الكميات وقتها)
// ← النتيجة (فوز/خسارة بالفائز وسعره/إلغاء/انسحاب بسبب). أسعار المنافسين بمحضر الفتح (PmTenderBid).
// القاعدة تمنع: تقديم بلا قرار دخول، ونتيجة فوز/خسارة بلا تقديم، وأي إغلاق بلا سبب حيث يلزم.

package models

func init() {
	register(Table{
		Name: "PmTender",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "reference", Type: "text"},
			{Name: "issuer", Type: "text", NotNull: true},
			{Name: "method", Type: "text", NotNull: true},
			{Name: "issuedDate", Type: "date"},
			{Name: "questionsDeadline", Type: "date"},
			{Name: "siteVisitDate", Type: "date"},
			{Name: "submissionDeadline", Type: "date", NotNull: true},
			{Name: "bidBond", Type: "numeric(14,0)", NotNull: true, Default: "0"},
			{Name: "validityDays", Type: "integer"},
			{Name: "note", Type: "text"},
			{Name: "decision", Type: "text", NotNull: true, Default: "'pending'::text"},
			{Name: "decisionNote", Type: "text"},
			{Name: "decidedById", Type: "text"},
			{Name: "decidedAt", Type: "timestamp with time zone"},
			{Name: "submittedAt", Type: "timestamp with time zone"},
			{Name: "submittedById", Type: "text"},
			{Name: "submittedPrice", Type: "numeric(14,0)"},
			{Name: "boqCost", Type: "numeric(14,0)"},
			{Name: "boqPrice", Type: "numeric(14,0)"},
			{Name: "outcome", Type: "text", NotNull: true, Default: "'pending'::text"},
			{Name: "outcomeDate", Type: "date"},
			{Name: "outcomeNote", Type: "text"},
			{Name: "outcomeById", Type: "text"},
			{Name: "winnerName", Type: "text"},
			{Name: "winnerPrice", Type: "numeric(14,0)"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "updatedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "PmTender_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmTender_projectId_key", Def: "UNIQUE (\"projectId\")"},
			{Name: "PmTender_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmTender_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmTender_decidedById_fkey", Def: "FOREIGN KEY (\"decidedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmTender_submittedById_fkey", Def: "FOREIGN KEY (\"submittedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmTender_outcomeById_fkey", Def: "FOREIGN KEY (\"outcomeById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmTender_issuer_check", Def: "CHECK (((char_length(issuer) >= 2) AND (char_length(issuer) <= 160)))"},
			{Name: "PmTender_method_check", Def: "CHECK ((method = ANY (ARRAY['public'::text, 'limited'::text, 'direct'::text, 'private'::text])))"},
			{Name: "PmTender_money_check", Def: "CHECK (((\"bidBond\" >= (0)::numeric) AND ((\"validityDays\" IS NULL) OR ((\"validityDays\" >= 1) AND (\"validityDays\" <= 365)))))"},
			{Name: "PmTender_dates_check", Def: "CHECK ((((\"issuedDate\" IS NULL) OR (\"issuedDate\" <= \"submissionDeadline\")) AND ((\"questionsDeadline\" IS NULL) OR (\"questionsDeadline\" <= \"submissionDeadline\"))))"},
			{Name: "PmTender_decision_check", Def: "CHECK (((decision = ANY (ARRAY['pending'::text, 'go'::text, 'no_go'::text])) AND ((decision = 'pending'::text) = (\"decidedAt\" IS NULL)) AND ((\"decidedAt\" IS NULL) = (\"decidedById\" IS NULL)) AND ((decision <> 'no_go'::text) OR (COALESCE(char_length(\"decisionNote\"), 0) >= 3))))"},
			{Name: "PmTender_submit_check", Def: "CHECK ((((\"submittedAt\" IS NULL) = (\"submittedById\" IS NULL)) AND ((\"submittedAt\" IS NULL) = (\"submittedPrice\" IS NULL)) AND ((\"submittedAt\" IS NULL) = (\"boqCost\" IS NULL)) AND ((\"submittedAt\" IS NULL) = (\"boqPrice\" IS NULL)) AND ((\"submittedAt\" IS NULL) OR (decision = 'go'::text)) AND (COALESCE(\"submittedPrice\", (1)::numeric) > (0)::numeric) AND (COALESCE(\"boqCost\", (0)::numeric) >= (0)::numeric) AND (COALESCE(\"boqPrice\", (0)::numeric) >= (0)::numeric)))"},
			{Name: "PmTender_outcome_check", Def: "CHECK (((outcome = ANY (ARRAY['pending'::text, 'won'::text, 'lost'::text, 'cancelled'::text, 'withdrawn'::text])) AND ((outcome = 'pending'::text) = (\"outcomeDate\" IS NULL)) AND ((\"outcomeDate\" IS NULL) = (\"outcomeById\" IS NULL)) AND ((outcome <> ALL (ARRAY['won'::text, 'lost'::text])) OR (\"submittedAt\" IS NOT NULL)) AND ((outcome <> ALL (ARRAY['cancelled'::text, 'withdrawn'::text])) OR (COALESCE(char_length(\"outcomeNote\"), 0) >= 3)) AND ((outcome = 'pending'::text) OR (decision <> 'no_go'::text))))"},
			{Name: "PmTender_winner_check", Def: "CHECK ((((\"winnerName\" IS NULL) AND (\"winnerPrice\" IS NULL)) OR ((outcome = 'lost'::text) AND (COALESCE(char_length(\"winnerName\"), 0) >= 2) AND (COALESCE(\"winnerPrice\", (1)::numeric) > (0)::numeric))))"},
		},
	})
}
