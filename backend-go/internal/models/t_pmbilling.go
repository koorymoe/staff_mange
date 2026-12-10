// موديل جدول "PmBilling" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🧾 دفعات الزبون: المقدمة والمستخلصات والنهائية والضمان — مخطط ← مفوتر ← مستلم.

package models

func init() {
	register(Table{
		Name: "PmBilling",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "title", Type: "text", NotNull: true},
			{Name: "kind", Type: "text", NotNull: true, Default: "'progress'::text"},
			{Name: "amount", Type: "numeric(14,0)", NotNull: true},
			{Name: "dueDate", Type: "date"},
			{Name: "status", Type: "text", NotNull: true, Default: "'planned'::text"},
			{Name: "invoicedAt", Type: "timestamp with time zone"},
			{Name: "paidAt", Type: "timestamp with time zone"},
			{Name: "paidAmount", Type: "numeric(14,0)", NotNull: true, Default: "0"},
			{Name: "note", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "voidedAt", Type: "timestamp with time zone"},
			{Name: "voidedById", Type: "text"},
			{Name: "voidReason", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "updatedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "PmBilling_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmBilling_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmBilling_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmBilling_voidedById_fkey", Def: "FOREIGN KEY (\"voidedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "PmBilling_title_check", Def: "CHECK (((char_length(title) >= 2) AND (char_length(title) <= 200)))"},
			{Name: "PmBilling_kind_check", Def: "CHECK ((kind = ANY (ARRAY['advance'::text, 'progress'::text, 'final'::text, 'retention'::text, 'variation'::text])))"},
			{Name: "PmBilling_status_check", Def: "CHECK ((status = ANY (ARRAY['planned'::text, 'invoiced'::text, 'paid'::text])))"},
			{Name: "PmBilling_amount_check", Def: "CHECK (((amount > (0)::numeric) AND (\"paidAmount\" >= (0)::numeric) AND (\"paidAmount\" <= amount)))"},
			{Name: "PmBilling_paid_check", Def: "CHECK (((status <> 'paid'::text) OR ((\"paidAt\" IS NOT NULL) AND (\"paidAmount\" > (0)::numeric))))"},
			{Name: "PmBilling_invoiced_check", Def: "CHECK (((status = 'planned'::text) OR (\"invoicedAt\" IS NOT NULL)))"},
			{Name: "PmBilling_void_check", Def: "CHECK (((\"voidedAt\" IS NULL) OR ((\"voidedById\" IS NOT NULL) AND (char_length(\"voidReason\") >= 3))))"},
		},
		Indexes: []string{
			"CREATE INDEX \"PmBilling_project_idx\" ON public.\"PmBilling\" USING btree (\"projectId\") WHERE (\"voidedAt\" IS NULL)",
		},
	})
}
