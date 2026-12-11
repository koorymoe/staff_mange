// موديل جدول "PmTenderBid" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
// 📨 محضر فتح العطاءات (الموجة الثانية ١٩): سعر كل منافس بالمناقصة، حتى نعرف ترتيبنا والفرق ويا
// الأقل. ماكو حذف: إلغاء بسبب. المنافس ما يتكرر بنفس المناقصة (بين الفعّالين).

package models

func init() {
	register(Table{
		Name: "PmTenderBid",
		Columns: []Column{
			{Name: "id", Type: "text", NotNull: true, Default: "(gen_random_uuid())::text"},
			{Name: "tenderId", Type: "text", NotNull: true},
			{Name: "bidder", Type: "text", NotNull: true},
			{Name: "price", Type: "numeric(14,0)", NotNull: true},
			{Name: "note", Type: "text"},
			{Name: "createdById", Type: "text", NotNull: true},
			{Name: "createdAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
			{Name: "voidedAt", Type: "timestamp with time zone"},
			{Name: "voidedById", Type: "text"},
			{Name: "voidReason", Type: "text"},
		},
		Constraints: []Constraint{
			{Name: "PmTenderBid_pkey", Def: "PRIMARY KEY (id)"},
			{Name: "PmTenderBid_tenderId_fkey", Def: "FOREIGN KEY (\"tenderId\") REFERENCES \"PmTender\"(id)"},
			{Name: "PmTenderBid_createdById_fkey", Def: "FOREIGN KEY (\"createdById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmTenderBid_voidedById_fkey", Def: "FOREIGN KEY (\"voidedById\") REFERENCES \"Employee\"(id)"},
			{Name: "PmTenderBid_bidder_check", Def: "CHECK (((char_length(bidder) >= 2) AND (char_length(bidder) <= 120)))"},
			{Name: "PmTenderBid_price_check", Def: "CHECK ((price > (0)::numeric))"},
			{Name: "PmTenderBid_void_check", Def: "CHECK (((\"voidedAt\" IS NULL) OR ((\"voidedById\" IS NOT NULL) AND (COALESCE(char_length(\"voidReason\"), 0) >= 3))))"},
		},
		Indexes: []string{
			"CREATE UNIQUE INDEX \"PmTenderBid_bidder_uq\" ON public.\"PmTenderBid\" USING btree (\"tenderId\", bidder) WHERE (\"voidedAt\" IS NULL)",
		},
	})
}
