// موديل جدول "PmBond" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🛡️ الضمانات (خطابات الضمان): اللي انطيناها للزبون أو استلمناها من مقاول الباطن — رقم، بنك، مبلغ، وتاريخ انتهاء ينبّه قبله.

package models

func init() {
	register(Table{
		Name: "PmBond",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "subcontractId", Type: "text"},
			{Name: "direction", Type: "text", NotNull: true, Default: "'given'::text"},
			{Name: "kind", Type: "text", NotNull: true, Default: "'performance'::text"},
			{Name: "issuer", Type: "text", NotNull: true},
			{Name: "number", Type: "text"},
			{Name: "amount", Type: "numeric(14,0)", NotNull: true},
			{Name: "issuedOn", Type: "date"},
			{Name: "expiresOn", Type: "date", NotNull: true},
			{Name: "status", Type: "text", NotNull: true, Default: "'active'::text"},
			{Name: "releasedAt", Type: "timestamp with time zone"},
			{Name: "releasedById", Type: "text"},
			{Name: "releaseNote", Type: "text"},
			{Name: "note", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "updatedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "PmBond_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmBond_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmBond_subcontractId_fkey", Def: "FOREIGN KEY (\"subcontractId\") REFERENCES \"PmSubcontract\"(id)"},
			{Name: "PmBond_releasedById_fkey", Def: "FOREIGN KEY (\"releasedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "PmBond_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmBond_issuer_check", Def: "CHECK (((char_length(issuer) >= 2) AND (char_length(issuer) <= 200)))"},
			{Name: "PmBond_direction_check", Def: "CHECK ((direction = ANY (ARRAY['given'::text, 'received'::text])))"},
			{Name: "PmBond_kind_check", Def: "CHECK ((kind = ANY (ARRAY['bid'::text, 'performance'::text, 'advance'::text, 'retention'::text, 'other'::text])))"},
			{Name: "PmBond_status_check", Def: "CHECK ((status = ANY (ARRAY['active'::text, 'released'::text])))"},
			{Name: "PmBond_amount_check", Def: "CHECK ((amount > (0)::numeric))"},
			{Name: "PmBond_dates_check", Def: "CHECK (((\"issuedOn\" IS NULL) OR (\"expiresOn\" >= \"issuedOn\")))"},
			{Name: "PmBond_released_check", Def: "CHECK (((status = 'active'::text) OR ((\"releasedAt\" IS NOT NULL) AND (\"releasedById\" IS NOT NULL) AND (char_length(\"releaseNote\") >= 3))))"},
		},
		Indexes: []string{
			"CREATE INDEX \"PmBond_project_idx\" ON public.\"PmBond\" USING btree (\"projectId\") WHERE (status = 'active'::text)",
		},
	})
}
