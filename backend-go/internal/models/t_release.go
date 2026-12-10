// موديل جدول "ReLease" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 📝 عقود الإيجار: المستأجر، المدة، الإيجار الشهري ودورية الدفع، والتأمين — وحدة وحدة ما بيها إلا عقد فعّال واحد.

package models

func init() {
	register(Table{
		Name: "ReLease",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "unitId", Type: "text", NotNull: true},
			{Name: "code", Type: "text", NotNull: true},
			{Name: "tenantName", Type: "text", NotNull: true},
			{Name: "tenantPhone", Type: "text"},
			{Name: "startDate", Type: "date", NotNull: true},
			{Name: "endDate", Type: "date", NotNull: true},
			{Name: "monthlyRent", Type: "numeric(14,0)", NotNull: true},
			{Name: "cycleMonths", Type: "integer", NotNull: true, Default: "1"},
			{Name: "deposit", Type: "numeric(14,0)", NotNull: true, Default: "0"},
			{Name: "depositRefunded", Type: "numeric(14,0)", NotNull: true, Default: "0"},
			{Name: "status", Type: "text", NotNull: true, Default: "'active'::text"},
			{Name: "endedOn", Type: "date"},
			{Name: "endedById", Type: "text"},
			{Name: "endNote", Type: "text"},
			{Name: "notes", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "updatedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "ReLease_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "ReLease_code_key", Def: "UNIQUE (code)"},
			{Name: "ReLease_unitId_fkey", Def: "FOREIGN KEY (\"unitId\") REFERENCES \"ReUnit\"(id)"},
			{Name: "ReLease_endedById_fkey", Def: "FOREIGN KEY (\"endedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "ReLease_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "ReLease_tenantName_check", Def: "CHECK (((char_length(\"tenantName\") >= 2) AND (char_length(\"tenantName\") <= 200)))"},
			{Name: "ReLease_status_check", Def: "CHECK ((status = ANY (ARRAY['active'::text, 'ended'::text])))"},
			{Name: "ReLease_cycle_check", Def: "CHECK ((\"cycleMonths\" = ANY (ARRAY[1, 3, 6, 12])))"},
			{Name: "ReLease_money_check", Def: "CHECK (((\"monthlyRent\" > (0)::numeric) AND (deposit >= (0)::numeric) AND (\"depositRefunded\" >= (0)::numeric) AND (\"depositRefunded\" <= deposit)))"},
			{Name: "ReLease_dates_check", Def: "CHECK ((\"endDate\" > \"startDate\"))"},
			{Name: "ReLease_ended_check", Def: "CHECK (((status = 'active'::text) OR ((\"endedOn\" IS NOT NULL) AND (\"endedById\" IS NOT NULL) AND (char_length(\"endNote\") >= 3))))"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"ReLease_active_uq\" ON public.\"ReLease\" USING btree (\"unitId\") WHERE (status = 'active'::text)",
		},
	})
}
