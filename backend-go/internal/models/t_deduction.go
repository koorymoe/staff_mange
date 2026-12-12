// موديل جدول "Deduction" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
//
// (دازاي 12-12) خصم واحد على موظف من قاعدة: بسبب ودليل، ويمشي:
//   pending (ينتظر الموافق) ← notified (تبلّغ الموظف، وعنده مدة اعتراض) ← final
//   وبالطريق: rejected (رفضه الموافق) · objected (اعترض الموظف) · cancelled (انقبل الاعتراض أو ألغاه المالك).
// ماكو حذف، والمبلغ والموظف والقاعدة والدليل ما يتعدلون، والنهائي ما يتغيّر (deduction_guard).
// evidenceKey يمنع نفس الخصم مرتين (القاعدة الشهرية = الشهر، والشكوى = رقمها).

package models

func init() {
	register(Table{
		Name: "Deduction",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "ruleId", Type: "text", NotNull: true},
			{Name: "employeeId", Type: "text", NotNull: true},
			{Name: "month", Type: "date", NotNull: true},
			{Name: "amount", Type: "bigint", NotNull: true},
			{Name: "reason", Type: "text", NotNull: true},
			{Name: "evidence", Type: "jsonb", NotNull: true, Default: "'[]'::jsonb"},
			{Name: "evidenceKey", Type: "text", NotNull: true},
			{Name: "status", Type: "text", NotNull: true, Default: "'pending'::text"},
			{Name: "approver", Type: "text", NotNull: true},
			{Name: "decidedById", Type: "text"},
			{Name: "decidedAt", Type: "timestamp with time zone"},
			{Name: "decisionNote", Type: "text"},
			{Name: "objectionUntil", Type: "timestamp with time zone"},
			{Name: "objectionText", Type: "text"},
			{Name: "objectedAt", Type: "timestamp with time zone"},
			{Name: "objectionDecidedById", Type: "text"},
			{Name: "objectionDecidedAt", Type: "timestamp with time zone"},
			{Name: "objectionNote", Type: "text"},
			{Name: "finalAt", Type: "timestamp with time zone"},
			{Name: "createdById", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "Deduction_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "Deduction_ruleId_fkey", Def: "FOREIGN KEY (\"ruleId\") REFERENCES \"DeductionRule\"(id)"},
			{Name: "Deduction_employeeId_fkey", Def: "FOREIGN KEY (\"employeeId\") REFERENCES \"Employee\"(id)"},
			{Name: "Deduction_decidedById_fkey", Def: "FOREIGN KEY (\"decidedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "Deduction_objectionDecidedById_fkey", Def: "FOREIGN KEY (\"objectionDecidedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "Deduction_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "Deduction_amount_check", Def: "CHECK ((amount > 0))"},
			{Name: "Deduction_reason_check", Def: "CHECK (((length(btrim(reason)) >= 3) AND (length(reason) <= 1000)))"},
			{Name: "Deduction_evidence_check", Def: "CHECK ((jsonb_typeof(evidence) = 'array'::text))"},
			{Name: "Deduction_month_check", Def: "CHECK ((month = (date_trunc('month'::text, (month)::timestamp with time zone))::date))"},
			{Name: "Deduction_status_check", Def: "CHECK ((status = ANY (ARRAY['pending'::text, 'notified'::text, 'objected'::text, 'final'::text, 'rejected'::text, 'cancelled'::text])))"},
			{Name: "Deduction_approver_check", Def: "CHECK ((approver = ANY (ARRAY['monitor'::text, 'chain'::text, 'owner'::text])))"},
			{Name: "Deduction_note_check", Def: "CHECK (((status <> ALL (ARRAY['rejected'::text, 'cancelled'::text])) OR (length(btrim(COALESCE(\"decisionNote\", ''::text))) >= 3) OR (length(btrim(COALESCE(\"objectionNote\", ''::text))) >= 3)))"},
			{Name: "Deduction_objection_check", Def: "CHECK (((status <> 'notified'::text) OR (\"objectionUntil\" IS NOT NULL)))"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"Deduction_once\" ON public.\"Deduction\" USING btree (\"ruleId\", \"employeeId\", \"evidenceKey\")",
			"CREATE INDEX \"Deduction_emp_month\" ON public.\"Deduction\" USING btree (\"employeeId\", month)",
			"CREATE INDEX \"Deduction_open\" ON public.\"Deduction\" USING btree (status) WHERE (status = ANY (ARRAY['pending'::text, 'notified'::text, 'objected'::text]))",
		},
	})
}
