// موديل جدول "StockMinimum" — عدّله هنا، والتحديث يتولّد بـ`go run ./cmd/makemigration`.
//
// (المرحلة ٧ — 12-11) الحد الأدنى لكل منتج (INVENTORY ٢.٤): المادة الي تنزل تحته تنبّه
// ماسكي «حركات المخزن» مرة باليوم (notifiedOn). جدول لحاله حتى ما يتغيّر "Product".

package models

func init() {
	register(Table{
		Name: "StockMinimum",
		Columns: []Column{
			{Name: "productId", Type: "text", NotNull: true},
			{Name: "minQty", Type: "numeric(14,2)", NotNull: true, Default: "0"},
			{Name: "notifiedOn", Type: "date"},
			{Name: "setById", Type: "text"},
			{Name: "setAt", Type: "timestamp with time zone", NotNull: true, Default: "now()"},
		},
		Constraints: []Constraint{
			{Name: "StockMinimum_pkey", Def: "PRIMARY KEY (\"productId\")"},
			{Name: "StockMinimum_productId_fkey", Def: "FOREIGN KEY (\"productId\") REFERENCES \"Product\"(id) ON DELETE CASCADE"},
			{Name: "StockMinimum_setById_fkey", Def: "FOREIGN KEY (\"setById\") REFERENCES \"Employee\"(id) ON DELETE SET NULL"},
			{Name: "StockMinimum_minQty_check", Def: "CHECK ((\"minQty\" >= (0)::numeric))"},
		},
	})
}
