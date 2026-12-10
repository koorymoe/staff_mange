// موديل جدول "PmSiteItem" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🦺 مركز القيادة ← سجل الموقع (12-10، المرحلة هـ): طلبات الفحص (ITP)، عدم المطابقة (NCR)، النواقص (Punch)، السلامة (HSE، بلا غرامات)، والاستفسارات (RFI) — كل بند إله مسؤول وموعد، وما يتسكر إلا بنتيجته.

package models

func init() {
	register(Table{
		Name: "PmSiteItem",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "kind", Type: "text", NotNull: true},
			{Name: "seq", Type: "integer", NotNull: true},
			{Name: "title", Type: "text", NotNull: true},
			{Name: "description", Type: "text"},
			{Name: "location", Type: "text"},
			{Name: "taskId", Type: "text"},
			{Name: "unitId", Type: "text"},
			{Name: "subcontractId", Type: "text"},
			{Name: "parentId", Type: "text"},
			{Name: "responsible", Type: "text"},
			{Name: "severity", Type: "text", NotNull: true, Default: "'medium'::text"},
			{Name: "dueDate", Type: "date"},
			{Name: "status", Type: "text", NotNull: true, Default: "'open'::text"},
			{Name: "result", Type: "text"},
			{Name: "rootCause", Type: "text"},
			{Name: "action", Type: "text"},
			{Name: "answer", Type: "text"},
			{Name: "closedAt", Type: "timestamp with time zone"},
			{Name: "closedById", Type: "text"},
			{Name: "closeNote", Type: "text"},
			{Name: "dlp", Type: "boolean", NotNull: true, Default: "false"},
			{Name: "raisedById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "updatedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "PmSiteItem_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmSiteItem_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmSiteItem_taskId_fkey", Def: "FOREIGN KEY (\"taskId\") REFERENCES \"PmTask\"(id)"},
			{Name: "PmSiteItem_unitId_fkey", Def: "FOREIGN KEY (\"unitId\") REFERENCES \"PmSaleUnit\"(id)"},
			{Name: "PmSiteItem_subcontractId_fkey", Def: "FOREIGN KEY (\"subcontractId\") REFERENCES \"PmSubcontract\"(id)"},
			{Name: "PmSiteItem_parentId_fkey", Def: "FOREIGN KEY (\"parentId\") REFERENCES \"PmSiteItem\"(id)"},
			{Name: "PmSiteItem_closedById_fkey", Def: "FOREIGN KEY (\"closedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "PmSiteItem_raisedById_fkey", Def: "FOREIGN KEY (\"raisedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmSiteItem_title_check", Def: "CHECK (((char_length(title) >= 3) AND (char_length(title) <= 200)))"},
			{Name: "PmSiteItem_kind_check", Def: "CHECK ((kind = ANY (ARRAY['inspection'::text, 'ncr'::text, 'punch'::text, 'hse'::text, 'rfi'::text])))"},
			{Name: "PmSiteItem_severity_check", Def: "CHECK ((severity = ANY (ARRAY['low'::text, 'medium'::text, 'high'::text, 'critical'::text])))"},
			{Name: "PmSiteItem_status_check", Def: "CHECK ((status = ANY (ARRAY['open'::text, 'in_progress'::text, 'closed'::text, 'cancelled'::text])))"},
			{Name: "PmSiteItem_result_check", Def: "CHECK (((result IS NULL) OR ((kind = 'inspection'::text) AND (result = ANY (ARRAY['pass'::text, 'fail'::text])))))"},
			{Name: "PmSiteItem_dlp_check", Def: "CHECK (((NOT dlp) OR (kind = 'punch'::text)))"},
			{Name: "PmSiteItem_closed_check", Def: "CHECK (((status = ANY (ARRAY['open'::text, 'in_progress'::text])) OR ((\"closedAt\" IS NOT NULL) AND (\"closedById\" IS NOT NULL))))"},
			{Name: "PmSiteItem_close_rules_check", Def: "CHECK (((status <> 'closed'::text) OR (((kind <> 'inspection'::text) OR (result IS NOT NULL)) AND ((kind <> 'ncr'::text) OR (char_length(action) >= 3)) AND ((kind <> 'rfi'::text) OR (char_length(answer) >= 3)))))"},
			{Name: "PmSiteItem_cancel_check", Def: "CHECK (((status <> 'cancelled'::text) OR (char_length(\"closeNote\") >= 3)))"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"PmSiteItem_seq_uq\" ON public.\"PmSiteItem\" USING btree (\"projectId\", kind, seq)",
			"CREATE INDEX \"PmSiteItem_open_idx\" ON public.\"PmSiteItem\" USING btree (\"projectId\", status)",
		},
	})
}
