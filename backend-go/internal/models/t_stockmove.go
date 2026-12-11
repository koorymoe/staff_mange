// موديل جدول "StockMove" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
//
// (المرحلة ٧ — 12-11) حركات المخزن على قواعد v2 (INVENTORY ٢.٢): الرصيد من الحركات بس —
// استلام، صرف (لحجز/مشروع/موظف/غيره)، إرجاع، نقل بين مواقع (سطرين بنفس transferId)،
// وتسوية جرد بسبب. الحركة ما تتعدل ولا تنحذف، والرصيد ما ينزل تحت الصفر بأي موقع
// (stock_move_guard بـt__stock_objects.go).

package models

func init() {
	register(Table{
		Name: "StockMove",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "productId", Type: "text", NotNull: true},
			{Name: "locationId", Type: "text", NotNull: true},
			{Name: "qty", Type: "numeric(14,2)", NotNull: true},
			{Name: "kind", Type: "text", NotNull: true},
			{Name: "target", Type: "text"},
			{Name: "bookingId", Type: "text"},
			{Name: "employeeId", Type: "text"},
			{Name: "ref", Type: "text"},
			{Name: "transferId", Type: "text"},
			{Name: "unitCost", Type: "bigint"},
			{Name: "reason", Type: "text"},
			{Name: "byId", Type: "text", NotNull: true},
			{Name: "at", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "StockMove_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "StockMove_productId_fkey", Def: "FOREIGN KEY (\"productId\") REFERENCES \"Product\"(id)"},
			{Name: "StockMove_locationId_fkey", Def: "FOREIGN KEY (\"locationId\") REFERENCES \"StockLocation\"(id)"},
			{Name: "StockMove_bookingId_fkey", Def: "FOREIGN KEY (\"bookingId\") REFERENCES \"Booking\"(id)"},
			{Name: "StockMove_employeeId_fkey", Def: "FOREIGN KEY (\"employeeId\") REFERENCES \"Employee\"(id)"},
			{Name: "StockMove_byId_fkey", Def: "FOREIGN KEY (\"byId\") REFERENCES \"Employee\"(id)"},
			{Name: "StockMove_qty_check", Def: "CHECK ((qty <> (0)::numeric))"},
			{Name: "StockMove_kind_check", Def: "CHECK ((kind = ANY (ARRAY['receive'::text, 'issue'::text, 'return'::text, 'transfer_out'::text, 'transfer_in'::text, 'adjust'::text])))"},
			{Name: "StockMove_target_check", Def: "CHECK ((target = ANY (ARRAY['booking'::text, 'project'::text, 'employee'::text, 'other'::text])))"},
			{Name: "StockMove_sign_check", Def: "CHECK ((((kind = ANY (ARRAY['receive'::text, 'return'::text, 'transfer_in'::text])) AND (qty > (0)::numeric)) OR ((kind = ANY (ARRAY['issue'::text, 'transfer_out'::text])) AND (qty < (0)::numeric)) OR (kind = 'adjust'::text)))"},
			{Name: "StockMove_adjust_reason_check", Def: "CHECK (((kind <> 'adjust'::text) OR (length(btrim(COALESCE(reason, ''::text))) >= 3)))"},
			{Name: "StockMove_transfer_check", Def: "CHECK (((kind = ANY (ARRAY['transfer_out'::text, 'transfer_in'::text])) = (\"transferId\" IS NOT NULL)))"},
			{Name: "StockMove_issue_target_check", Def: "CHECK (((kind = 'issue'::text) = (target IS NOT NULL)))"},
			{Name: "StockMove_booking_check", Def: "CHECK (((target IS DISTINCT FROM 'booking'::text) OR (\"bookingId\" IS NOT NULL)))"},
			{Name: "StockMove_employee_check", Def: "CHECK (((target IS DISTINCT FROM 'employee'::text) OR (\"employeeId\" IS NOT NULL)))"},
			{Name: "StockMove_ref_check", Def: "CHECK (((target IS NULL) OR (target = ANY (ARRAY['booking'::text, 'employee'::text])) OR (length(btrim(COALESCE(ref, ''::text))) >= 2)))"},
			{Name: "StockMove_unitCost_check", Def: "CHECK (((\"unitCost\" IS NULL) OR (\"unitCost\" >= 0)))"},
		},
		Indexes: []string{
			"CREATE INDEX \"StockMove_balance_idx\" ON public.\"StockMove\" USING btree (\"productId\", \"locationId\")",
			"CREATE INDEX \"StockMove_at_idx\" ON public.\"StockMove\" USING btree (at DESC)",
		},
	})
}
