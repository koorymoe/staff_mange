// موديل جدول "ReTicket" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🔧 مركز القيادة ← طلبات صيانة العقارات المُدارة (12-10، المرحلة ز): تذكرة ← معالجة ← تسكير بكلفتها على المالك أو الشركة (مصروف) أو المستأجر (مطالبة على عقده).

package models

func init() {
	register(Table{
		Name: "ReTicket",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "propertyId", Type: "text", NotNull: true},
			{Name: "unitId", Type: "text"},
			{Name: "leaseId", Type: "text"},
			{Name: "seq", Type: "integer", NotNull: true},
			{Name: "title", Type: "text", NotNull: true},
			{Name: "description", Type: "text"},
			{Name: "reportedBy", Type: "text"},
			{Name: "priority", Type: "text", NotNull: true, Default: "'normal'::text"},
			{Name: "status", Type: "text", NotNull: true, Default: "'open'::text"},
			{Name: "assignee", Type: "text"},
			{Name: "chargeTo", Type: "text"},
			{Name: "cost", Type: "numeric(14,0)"},
			{Name: "expenseId", Type: "text"},
			{Name: "chargeId", Type: "text"},
			{Name: "closedAt", Type: "timestamp with time zone"},
			{Name: "closedById", Type: "text"},
			{Name: "closeNote", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "updatedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "ReTicket_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "ReTicket_propertyId_fkey", Def: "FOREIGN KEY (\"propertyId\") REFERENCES \"ReProperty\"(id)"},
			{Name: "ReTicket_unitId_fkey", Def: "FOREIGN KEY (\"unitId\") REFERENCES \"ReUnit\"(id)"},
			{Name: "ReTicket_leaseId_fkey", Def: "FOREIGN KEY (\"leaseId\") REFERENCES \"ReLease\"(id)"},
			{Name: "ReTicket_expenseId_fkey", Def: "FOREIGN KEY (\"expenseId\") REFERENCES \"ReExpense\"(id)"},
			{Name: "ReTicket_chargeId_fkey", Def: "FOREIGN KEY (\"chargeId\") REFERENCES \"ReCharge\"(id)"},
			{Name: "ReTicket_closedById_fkey", Def: "FOREIGN KEY (\"closedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "ReTicket_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "ReTicket_title_check", Def: "CHECK (((char_length(title) >= 3) AND (char_length(title) <= 200)))"},
			{Name: "ReTicket_priority_check", Def: "CHECK ((priority = ANY (ARRAY['low'::text, 'normal'::text, 'urgent'::text])))"},
			{Name: "ReTicket_status_check", Def: "CHECK ((status = ANY (ARRAY['open'::text, 'in_progress'::text, 'done'::text, 'cancelled'::text])))"},
			{Name: "ReTicket_charge_to_check", Def: "CHECK (((\"chargeTo\" IS NULL) OR (\"chargeTo\" = ANY (ARRAY['owner'::text, 'company'::text, 'tenant'::text]))))"},
			{Name: "ReTicket_cost_check", Def: "CHECK (((cost IS NULL) OR (cost >= (0)::numeric)))"},
			{Name: "ReTicket_closed_check", Def: "CHECK (((status = ANY (ARRAY['open'::text, 'in_progress'::text])) OR ((\"closedAt\" IS NOT NULL) AND (\"closedById\" IS NOT NULL) AND (char_length(\"closeNote\") >= 3))))"},
			{Name: "ReTicket_tenant_check", Def: "CHECK (((\"chargeTo\" IS DISTINCT FROM 'tenant'::text) OR (\"leaseId\" IS NOT NULL)))"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"ReTicket_seq_uq\" ON public.\"ReTicket\" USING btree (\"propertyId\", seq)",
			"CREATE INDEX \"ReTicket_open_idx\" ON public.\"ReTicket\" USING btree (\"propertyId\", status)",
		},
	})
}
