// موديل جدول "PmReservation" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 🔖 حجز وحدة: عربون ومدة — وحدة وحدة ما بيها إلا حجز فعّال واحد، والمنتهي يرجع الوحدة متاحة.

package models

func init() {
	register(Table{
		Name: "PmReservation",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "unitId", Type: "text", NotNull: true},
			{Name: "buyerName", Type: "text", NotNull: true},
			{Name: "buyerPhone", Type: "text"},
			{Name: "deposit", Type: "numeric(14,0)", NotNull: true, Default: "0"},
			{Name: "expiresOn", Type: "date", NotNull: true},
			{Name: "status", Type: "text", NotNull: true, Default: "'active'::text"},
			{Name: "closedAt", Type: "timestamp with time zone"},
			{Name: "closedById", Type: "text"},
			{Name: "closeNote", Type: "text"},
			{Name: "note", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "PmReservation_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmReservation_unitId_fkey", Def: "FOREIGN KEY (\"unitId\") REFERENCES \"PmSaleUnit\"(id)"},
			{Name: "PmReservation_closedById_fkey", Def: "FOREIGN KEY (\"closedById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "PmReservation_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmReservation_buyerName_check", Def: "CHECK (((char_length(\"buyerName\") >= 2) AND (char_length(\"buyerName\") <= 200)))"},
			{Name: "PmReservation_status_check", Def: "CHECK ((status = ANY (ARRAY['active'::text, 'converted'::text, 'expired'::text, 'cancelled'::text])))"},
			{Name: "PmReservation_deposit_check", Def: "CHECK ((deposit >= (0)::numeric))"},
			{Name: "PmReservation_closed_check", Def: "CHECK (((status = 'active'::text) OR ((\"closedAt\" IS NOT NULL) AND (\"closedById\" IS NOT NULL))))"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"PmReservation_active_uq\" ON public.\"PmReservation\" USING btree (\"unitId\") WHERE (status = 'active'::text)",
		},
	})
}
