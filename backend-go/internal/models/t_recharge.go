// موديل جدول "ReCharge" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🧾 مطالبات الإيجار: قسط لكل فترة يتولّد من العقد، والتأمين، وأي مطالبة ثانية — والمدفوع يتجمّع من الدفعات.

package models

func init() {
	register(Table{
		Name: "ReCharge",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "leaseId", Type: "text", NotNull: true},
			{Name: "kind", Type: "text", NotNull: true, Default: "'rent'::text"},
			{Name: "periodFrom", Type: "date"},
			{Name: "periodTo", Type: "date"},
			{Name: "dueDate", Type: "date", NotNull: true},
			{Name: "amount", Type: "numeric(14,0)", NotNull: true},
			{Name: "note", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "voidedAt", Type: "timestamp with time zone"},
			{Name: "voidedById", Type: "text"},
			{Name: "voidReason", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "ReCharge_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "ReCharge_leaseId_fkey", Def: "FOREIGN KEY (\"leaseId\") REFERENCES \"ReLease\"(id)"},
			{Name: "ReCharge_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "ReCharge_voidedById_fkey", Def: "FOREIGN KEY (\"voidedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "ReCharge_void_check", Def: "CHECK (((\"voidedAt\" IS NULL) OR ((\"voidedById\" IS NOT NULL) AND (char_length(\"voidReason\") >= 3))))"},
			{Name: "ReCharge_kind_check", Def: "CHECK ((kind = ANY (ARRAY['rent'::text, 'deposit'::text, 'service'::text, 'other'::text])))"},
			{Name: "ReCharge_amount_check", Def: "CHECK ((amount > (0)::numeric))"},
			{Name: "ReCharge_period_check", Def: "CHECK (((kind <> 'rent'::text) OR ((\"periodFrom\" IS NOT NULL) AND (\"periodTo\" IS NOT NULL) AND (\"periodTo\" >= \"periodFrom\"))))"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"ReCharge_period_uq\" ON public.\"ReCharge\" USING btree (\"leaseId\", \"periodFrom\") WHERE ((kind = 'rent'::text) AND (\"voidedAt\" IS NULL))",
			"CREATE INDEX \"ReCharge_due_idx\" ON public.\"ReCharge\" USING btree (\"dueDate\") WHERE (\"voidedAt\" IS NULL)",
		},
	})
}
