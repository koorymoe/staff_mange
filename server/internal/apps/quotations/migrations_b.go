package quotations

import "alamani/internal/platform/db"

func init() {
	db.Register(db.Migration{Version: 33, App: "quotations", Name: "quotation_product_lines", SQL: `
-- بند المنتج يتربط بكتالوج المخزن (قواعد المخزن ٢.١) — الوصف والوحدة منه، والسعر يبقى حر
ALTER TABLE quotation_lines ADD COLUMN product_id uuid REFERENCES stock_products(id);
ALTER TABLE quotation_lines ADD CONSTRAINT quotation_lines_product_kind CHECK (product_id IS NULL OR kind = 'product');
`})
}
