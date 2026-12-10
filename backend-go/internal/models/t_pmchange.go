// موديل جدول "PmChange" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🔁 الأوامر التغييرية: زيادة أو نقص بالمبلغ والمدة، وما تنحسب إلا بعد الموافقة.

package models

func init() {
	register(Table{
		Name: "PmChange",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "projectId", Type: "text", NotNull: true},
			{Name: "code", Type: "text", NotNull: true},
			{Name: "title", Type: "text", NotNull: true},
			{Name: "reason", Type: "text", NotNull: true},
			{Name: "amount", Type: "numeric(14,0)", NotNull: true, Default: "0"},
			{Name: "days", Type: "integer", NotNull: true, Default: "0"},
			{Name: "status", Type: "text", NotNull: true, Default: "'pending'::text"},
			{Name: "requestedById", Type: "text", NotNull: true},
			{Name: "decidedById", Type: "text"},
			{Name: "decidedAt", Type: "timestamp with time zone"},
			{Name: "decisionNote", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "PmChange_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmChange_projectId_fkey", Def: "FOREIGN KEY (\"projectId\") REFERENCES \"PmProject\"(id)"},
			{Name: "PmChange_project_code_key", Def: "UNIQUE (\"projectId\", code)"},
			{Name: "PmChange_requestedById_fkey", Def: "FOREIGN KEY (\"requestedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmChange_decidedById_fkey", Def: "FOREIGN KEY (\"decidedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "PmChange_title_check", Def: "CHECK (((char_length(title) >= 2) AND (char_length(title) <= 200)))"},
			{Name: "PmChange_reason_check", Def: "CHECK (((char_length(reason) >= 3) AND (char_length(reason) <= 2000)))"},
			{Name: "PmChange_status_check", Def: "CHECK ((status = ANY (ARRAY['pending'::text, 'approved'::text, 'rejected'::text])))"},
			{Name: "PmChange_decided_check", Def: "CHECK ((((status = 'pending'::text) = (\"decidedAt\" IS NULL)) AND ((status = 'pending'::text) OR (\"decidedById\" IS NOT NULL))))"},
			{Name: "PmChange_days_check", Def: "CHECK (((days >= '-365'::integer) AND (days <= 3650)))"},
		},
	})
}
