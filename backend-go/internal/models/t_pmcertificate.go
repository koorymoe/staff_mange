// موديل جدول "PmCertificate" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🧮 المستخلصات (IPC): للزبون (بلا عقد باطن) أو لمقاول الباطن — المنجز التراكمي − السابق − المحتجز − استرداد المقدمة − الخصومات = الصافي. الأرقام تنحفظ وقت الإعداد.

package models

func init() {
	register(Table{
		Name: "PmCertificate",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "subcontractId", Type: "text"},
			{Name: "seq", Type: "integer", NotNull: true},
			{Name: "periodEnd", Type: "date", NotNull: true},
			{Name: "grossToDate", Type: "numeric(14,0)", NotNull: true},
			{Name: "prevGross", Type: "numeric(14,0)", NotNull: true},
			{Name: "thisGross", Type: "numeric(14,0)", NotNull: true},
			{Name: "retention", Type: "numeric(14,0)", NotNull: true, Default: "0"},
			{Name: "advanceRecovery", Type: "numeric(14,0)", NotNull: true, Default: "0"},
			{Name: "deductions", Type: "numeric(14,0)", NotNull: true, Default: "0"},
			{Name: "net", Type: "numeric(14,0)", NotNull: true},
			{Name: "status", Type: "text", NotNull: true, Default: "'draft'::text"},
			{Name: "note", Type: "text"},
			{Name: "approvedAt", Type: "timestamp with time zone"},
			{Name: "approvedById", Type: "text"},
			{Name: "billingId", Type: "text"},
			{Name: "paidAmount", Type: "numeric(14,0)", NotNull: true, Default: "0"},
			{Name: "paidAt", Type: "timestamp with time zone"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "voidedAt", Type: "timestamp with time zone"},
			{Name: "voidedById", Type: "text"},
			{Name: "voidReason", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "updatedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "PmCertificate_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmCertificate_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmCertificate_subcontractId_fkey", Def: "FOREIGN KEY (\"subcontractId\") REFERENCES \"PmSubcontract\"(id)"},
			{Name: "PmCertificate_billingId_fkey", Def: "FOREIGN KEY (\"billingId\") REFERENCES \"PmBilling\"(id)"},
			{Name: "PmCertificate_approvedById_fkey", Def: "FOREIGN KEY (\"approvedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "PmCertificate_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmCertificate_voidedById_fkey", Def: "FOREIGN KEY (\"voidedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "PmCertificate_void_check", Def: "CHECK (((\"voidedAt\" IS NULL) OR ((\"voidedById\" IS NOT NULL) AND (char_length(\"voidReason\") >= 3))))"},
			{Name: "PmCertificate_status_check", Def: "CHECK ((status = ANY (ARRAY['draft'::text, 'approved'::text, 'paid'::text])))"},
			{Name: "PmCertificate_math_check", Def: "CHECK (((\"thisGross\" = (\"grossToDate\" - \"prevGross\")) AND (\"thisGross\" >= (0)::numeric) AND (retention >= (0)::numeric) AND (\"advanceRecovery\" >= (0)::numeric) AND (deductions >= (0)::numeric) AND (net = (((\"thisGross\" - retention) - \"advanceRecovery\") - deductions)) AND (net >= (0)::numeric)))"},
			{Name: "PmCertificate_paid_check", Def: "CHECK (((\"paidAmount\" >= (0)::numeric) AND (\"paidAmount\" <= net) AND ((status <> 'paid'::text) OR (\"paidAt\" IS NOT NULL))))"},
			{Name: "PmCertificate_approved_check", Def: "CHECK (((status = 'draft'::text) OR ((\"approvedAt\" IS NOT NULL) AND (\"approvedById\" IS NOT NULL))))"},
			{Name: "PmCertificate_client_bill_check", Def: "CHECK (((\"subcontractId\" IS NULL) OR (\"billingId\" IS NULL)))"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"PmCertificate_seq_uq\" ON public.\"PmCertificate\" USING btree (\"projectId\", COALESCE(\"subcontractId\", ''::text), seq)",
			"CREATE INDEX \"PmCertificate_project_idx\" ON public.\"PmCertificate\" USING btree (\"projectId\") WHERE (\"voidedAt\" IS NULL)",
		},
	})
}
