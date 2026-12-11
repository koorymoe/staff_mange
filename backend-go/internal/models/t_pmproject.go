// موديل جدول "PmProject" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🏗️ مركز القيادة ← المشاريع والمقاولات (12-10): المشروع نفسه — العقد والزبون والمدير والتواريخ. ماكو حذف، أرشفة بسبب.

package models

func init() {
	register(Table{
		Name: "PmProject",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "code", Type: "text", NotNull: true},
			{Name: "name", Type: "text", NotNull: true},
			{Name: "kind", Type: "text", NotNull: true, Default: "'solar'::text"},
			{Name: "status", Type: "text", NotNull: true, Default: "'lead'::text"},
			{Name: "clientName", Type: "text", NotNull: true},
			{Name: "clientPhone", Type: "text"},
			{Name: "customerId", Type: "text"},
			{Name: "companyProjectId", Type: "text"},
			{Name: "siteAddress", Type: "text"},
			{Name: "managerId", Type: "text"},
			{Name: "contractValue", Type: "numeric(14,0)", NotNull: true, Default: "0"},
			{Name: "advancePct", Type: "numeric(5,2)", NotNull: true, Default: "0"},
			{Name: "retentionPct", Type: "numeric(5,2)", NotNull: true, Default: "0"},
			{Name: "startDate", Type: "date"},
			{Name: "endDate", Type: "date"},
			{Name: "notes", Type: "text"},
			{Name: "handoverDate", Type: "date"},
			{Name: "handoverById", Type: "text"},
			{Name: "handoverNote", Type: "text"},
			{Name: "dlpMonths", Type: "integer", NotNull: true, Default: "12"},
			{Name: "disciplines", Type: "text[]", NotNull: true, Default: "'{}'::text[]"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "archivedAt", Type: "timestamp with time zone"},
			{Name: "archivedById", Type: "text"},
			{Name: "archiveReason", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "updatedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "PmProject_disciplines_check", Def: "CHECK ((cardinality(disciplines) <= 20))"},
			{Name: "PmProject_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmProject_code_key", Def: "UNIQUE (code)"},
			{Name: "PmProject_customerId_fkey", Def: "FOREIGN KEY (\"customerId\") REFERENCES \"Customer\"(id) ON DELETE SET NULL"},
			{Name: "PmProject_companyProjectId_fkey", Def: "FOREIGN KEY (\"companyProjectId\") REFERENCES \"Project\"(id) ON DELETE SET NULL"},
			{Name: "PmProject_managerId_fkey", Def: "FOREIGN KEY (\"managerId\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "PmProject_handoverById_fkey", Def: "FOREIGN KEY (\"handoverById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "PmProject_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmProject_archivedById_fkey", Def: "FOREIGN KEY (\"archivedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "PmProject_archive_check", Def: "CHECK (((\"archivedAt\" IS NULL) OR ((\"archivedById\" IS NOT NULL) AND (char_length(\"archiveReason\") >= 3))))"},
			{Name: "PmProject_name_check", Def: "CHECK (((char_length(name) >= 3) AND (char_length(name) <= 200)))"},
			{Name: "PmProject_clientName_check", Def: "CHECK (((char_length(\"clientName\") >= 2) AND (char_length(\"clientName\") <= 200)))"},
			{Name: "PmProject_kind_check", Def: "CHECK ((kind = ANY (ARRAY['solar'::text, 'electrical'::text, 'construction'::text, 'finishing'::text, 'maintenance'::text, 'real_estate'::text, 'other'::text])))"},
			{Name: "PmProject_status_check", Def: "CHECK ((status = ANY (ARRAY['lead'::text, 'tender'::text, 'contracted'::text, 'active'::text, 'on_hold'::text, 'closing'::text, 'closed'::text, 'cancelled'::text])))"},
			{Name: "PmProject_money_check", Def: "CHECK (((\"contractValue\" >= (0)::numeric) AND (\"advancePct\" >= (0)::numeric) AND (\"advancePct\" <= (100)::numeric) AND (\"retentionPct\" >= (0)::numeric) AND (\"retentionPct\" <= (30)::numeric)))"},
			{Name: "PmProject_dlp_check", Def: "CHECK (((\"dlpMonths\" >= 0) AND (\"dlpMonths\" <= 60)))"},
			{Name: "PmProject_handover_check", Def: "CHECK (((\"handoverDate\" IS NULL) OR ((\"handoverById\" IS NOT NULL) AND (\"handoverDate\" >= \"startDate\"))))"},
			{Name: "PmProject_dates_check", Def: "CHECK (((\"startDate\" IS NULL) OR (\"endDate\" IS NULL) OR (\"endDate\" >= \"startDate\")))"},
		},
		Indexes: []string{
			"CREATE INDEX \"PmProject_status_idx\" ON public.\"PmProject\" USING btree (status) WHERE (\"archivedAt\" IS NULL)",
		},
	})
}
