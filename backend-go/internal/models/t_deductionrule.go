// موديل جدول "DeductionRule" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
//
// (دازاي 12-12 «ابنيها، والقواعد مطفية لحد ما أفعّلها») قواعد الخصم المرتّب: كل قاعدة = سبب من
// بيانات النظام (trigger) وحد (threshold) ومقدار (مبلغ ثابت أو نسبة من الراتب) وموافق.
// تبدأ مطفية، والمالك بس يفعّلها؛ والتفعيل ما يحسب الي فات (activatedAt). ماكو حذف — إطفاء.

package models

func init() {
	register(Table{
		Name: "DeductionRule",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "title", Type: "text", NotNull: true},
			{Name: "trigger", Type: "text", NotNull: true},
			{Name: "threshold", Type: "integer"},
			{Name: "amountKind", Type: "text", NotNull: true, Default: "'fixed'::text"},
			{Name: "amount", Type: "numeric(14,2)", NotNull: true},
			{Name: "approver", Type: "text", NotNull: true, Default: "'monitor'::text"},
			{Name: "active", Type: "boolean", NotNull: true, Default: "false"},
			{Name: "activatedAt", Type: "timestamp with time zone"},
			{Name: "note", Type: "text"},
			{Name: "createdById", Type: "text"},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "updatedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "DeductionRule_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "DeductionRule_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "DeductionRule_title_check", Def: "CHECK (((length(btrim(title)) >= 3) AND (length(btrim(title)) <= 120)))"},
			{Name: "DeductionRule_trigger_check", Def: "CHECK ((trigger = ANY (ARRAY['kpi_points'::text, 'late_unexcused'::text, 'absent_unexcused'::text, 'complaint_proven'::text, 'discipline_below'::text, 'manual'::text])))"},
			{Name: "DeductionRule_threshold_check", Def: "CHECK (((threshold IS NULL) OR (threshold >= 0)))"},
			{Name: "DeductionRule_amountKind_check", Def: "CHECK ((\"amountKind\" = ANY (ARRAY['fixed'::text, 'salary_pct'::text])))"},
			{Name: "DeductionRule_amount_check", Def: "CHECK (((amount > (0)::numeric) AND ((\"amountKind\" <> 'salary_pct'::text) OR (amount <= (100)::numeric))))"},
			{Name: "DeductionRule_approver_check", Def: "CHECK ((approver = ANY (ARRAY['monitor'::text, 'chain'::text, 'owner'::text])))"},
			{Name: "DeductionRule_active_check", Def: "CHECK (((NOT active) OR (\"activatedAt\" IS NOT NULL)))"},
		},
	})
}
