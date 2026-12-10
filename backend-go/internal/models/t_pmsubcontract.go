// موديل جدول "PmSubcontract" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 📑 عقود الباطن: مقاول ثانوي على جزء من المشروع — القيمة، المقدمة، ونسبة المحتجز. المستخلصات تمشي عليه.

package models

func init() {
	register(Table{
		Name: "PmSubcontract",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "partyId", Type: "text", NotNull: true},
			{Name: "code", Type: "text", NotNull: true},
			{Name: "title", Type: "text", NotNull: true},
			{Name: "scope", Type: "text"},
			{Name: "value", Type: "numeric(14,0)", NotNull: true},
			{Name: "retentionPct", Type: "numeric(5,2)", NotNull: true, Default: "0"},
			{Name: "advanceAmount", Type: "numeric(14,0)", NotNull: true, Default: "0"},
			{Name: "startDate", Type: "date"},
			{Name: "endDate", Type: "date"},
			{Name: "status", Type: "text", NotNull: true, Default: "'active'::text"},
			{Name: "retentionReleasedAt", Type: "timestamp with time zone"},
			{Name: "retentionReleasedById", Type: "text"},
			{Name: "retentionReleased", Type: "numeric(14,0)", NotNull: true, Default: "0"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "archivedAt", Type: "timestamp with time zone"},
			{Name: "archivedById", Type: "text"},
			{Name: "archiveReason", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "updatedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "PmSubcontract_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmSubcontract_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmSubcontract_partyId_fkey", Def: "FOREIGN KEY (\"partyId\") REFERENCES \"PmParty\"(id)"},
			{Name: "PmSubcontract_project_code_key", Def: "UNIQUE (\"projectId\", code)"},
			{Name: "PmSubcontract_retentionReleasedById_fkey", Def: "FOREIGN KEY (\"retentionReleasedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "PmSubcontract_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmSubcontract_archivedById_fkey", Def: "FOREIGN KEY (\"archivedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "PmSubcontract_archive_check", Def: "CHECK (((\"archivedAt\" IS NULL) OR ((\"archivedById\" IS NOT NULL) AND (char_length(\"archiveReason\") >= 3))))"},
			{Name: "PmSubcontract_title_check", Def: "CHECK (((char_length(title) >= 2) AND (char_length(title) <= 200)))"},
			{Name: "PmSubcontract_status_check", Def: "CHECK ((status = ANY (ARRAY['active'::text, 'completed'::text, 'terminated'::text])))"},
			{Name: "PmSubcontract_money_check", Def: "CHECK (((value > (0)::numeric) AND (\"advanceAmount\" >= (0)::numeric) AND (\"advanceAmount\" <= value) AND (\"retentionPct\" >= (0)::numeric) AND (\"retentionPct\" <= (30)::numeric) AND (\"retentionReleased\" >= (0)::numeric)))"},
			{Name: "PmSubcontract_dates_check", Def: "CHECK (((\"startDate\" IS NULL) OR (\"endDate\" IS NULL) OR (\"endDate\" >= \"startDate\")))"},
			{Name: "PmSubcontract_release_check", Def: "CHECK (((\"retentionReleasedAt\" IS NULL) OR (\"retentionReleasedById\" IS NOT NULL)))"},
		},
		Indexes: []string{
			"CREATE INDEX \"PmSubcontract_project_idx\" ON public.\"PmSubcontract\" USING btree (\"projectId\") WHERE (\"archivedAt\" IS NULL)",
		},
	})
}
