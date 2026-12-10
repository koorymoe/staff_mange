// موديل جدول "PmSale" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🤝 عقد بيع وحدة: المشتري، السعر، الوسيط وعمولته، والتسليم — وحدة وحدة ما بيها إلا بيع فعّال واحد. ماكو حذف، فسخ بسبب.

package models

func init() {
	register(Table{
		Name: "PmSale",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "unitId", Type: "text", NotNull: true},
			{Name: "code", Type: "text", NotNull: true},
			{Name: "buyerName", Type: "text", NotNull: true},
			{Name: "buyerPhone", Type: "text"},
			{Name: "customerId", Type: "text"},
			{Name: "price", Type: "numeric(14,0)", NotNull: true},
			{Name: "saleDate", Type: "date", NotNull: true},
			{Name: "brokerName", Type: "text"},
			{Name: "brokerPct", Type: "numeric(5,2)", NotNull: true, Default: "0"},
			{Name: "status", Type: "text", NotNull: true, Default: "'active'::text"},
			{Name: "deliveredOn", Type: "date"},
			{Name: "deliveryNote", Type: "text"},
			{Name: "cancelledAt", Type: "timestamp with time zone"},
			{Name: "cancelledById", Type: "text"},
			{Name: "cancelReason", Type: "text"},
			{Name: "note", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "updatedAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "brokerDuePct", Type: "numeric(5,2)", NotNull: true, Default: "30"},
			{Name: "brokerPaidAt", Type: "timestamp with time zone"},
			{Name: "brokerPaidById", Type: "text"},
			{Name: "brokerCostId", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmSale_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmSale_code_key", Def: "UNIQUE (code)"},
			{Name: "PmSale_unitId_fkey", Def: "FOREIGN KEY (\"unitId\") REFERENCES \"PmSaleUnit\"(id)"},
			{Name: "PmSale_customerId_fkey", Def: "FOREIGN KEY (\"customerId\") REFERENCES \"Customer\"(id) ON DELETE SET NULL"},
			{Name: "PmSale_cancelledById_fkey", Def: "FOREIGN KEY (\"cancelledById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "PmSale_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmSale_buyerName_check", Def: "CHECK (((char_length(\"buyerName\") >= 2) AND (char_length(\"buyerName\") <= 200)))"},
			{Name: "PmSale_status_check", Def: "CHECK ((status = ANY (ARRAY['active'::text, 'cancelled'::text])))"},
			{Name: "PmSale_money_check", Def: "CHECK (((price > (0)::numeric) AND (\"brokerPct\" >= (0)::numeric) AND (\"brokerPct\" <= (10)::numeric)))"},
			{Name: "PmSale_cancel_check", Def: "CHECK (((status = 'active'::text) OR ((\"cancelledAt\" IS NOT NULL) AND (\"cancelledById\" IS NOT NULL) AND (char_length(\"cancelReason\") >= 3))))"},
			{Name: "PmSale_brokerPaidById_fkey", Def: "FOREIGN KEY (\"brokerPaidById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "PmSale_brokerCostId_fkey", Def: "FOREIGN KEY (\"brokerCostId\") REFERENCES \"PmCost\"(id)"},
			{Name: "PmSale_broker_due_check", Def: "CHECK (((\"brokerDuePct\" >= (0)::numeric) AND (\"brokerDuePct\" <= (100)::numeric)))"},
			{Name: "PmSale_broker_paid_check", Def: "CHECK (((\"brokerPaidAt\" IS NULL) OR ((\"brokerPaidById\" IS NOT NULL) AND (\"brokerCostId\" IS NOT NULL))))"},
			{Name: "PmSale_delivered_check", Def: "CHECK (((\"deliveredOn\" IS NULL) OR (\"deliveredOn\" >= \"saleDate\")))"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"PmSale_active_uq\" ON public.\"PmSale\" USING btree (\"unitId\") WHERE (status = 'active'::text)",
		},
	})
}
