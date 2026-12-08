package purchasing

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"alamani/internal/platform/httpx"
)

// ═══ سجل أسعار لكل مادة (OUTPUTS — قبول النظام assets) ═══
//
// كل شراء «تم» للمادة بسعره الفعلي ومورده (الأحدث أول، آخر 100)، وتغييرات السعر الستاندرد اليدوي ويا منو وإمتى.
// للقراءة بس (نفس صلاحية الستاندرد — purchasing.monitor).

type PricePoint struct {
	At       time.Time `json:"at"`
	Request  string    `json:"request"`
	Supplier string    `json:"supplier"`
	Price    int64     `json:"price"`
	Qty      float64   `json:"qty"`
	Buyer    string    `json:"buyer"`
}

type StandardChange struct {
	At    time.Time `json:"at"`
	Price *int64    `json:"price"` // null = رجع للمحسوب
	Note  *string   `json:"note"`
	By    string    `json:"by"`
}

type PriceHistory struct {
	Product   string           `json:"product"`
	Unit      string           `json:"unit"`
	Purchases []PricePoint     `json:"purchases"`
	Standards []StandardChange `json:"standards"`
}

func (s *Service) PriceHistory(ctx context.Context, product string) (PriceHistory, error) {
	h := PriceHistory{Purchases: []PricePoint{}, Standards: []StandardChange{}}
	err := s.DB.QueryRowContext(ctx, `SELECT name_ar, unit_label FROM stock_products WHERE id::text = $1`, product).Scan(&h.Product, &h.Unit)
	if errors.Is(err, sql.ErrNoRows) {
		return h, httpx.NotFound{Msg: "المادة مو موجودة"}
	}
	if err != nil {
		return h, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT l.done_at, r.code, sp.name_ar, l.provided_price, l.provided_qty::float8, a.display_name
		FROM material_lines l JOIN material_requests r ON r.id = l.request_id JOIN suppliers sp ON sp.id = l.provided_supplier JOIN accounts a ON a.id = l.done_by
		WHERE l.done AND l.product_id::text = $1 AND l.provided_qty > 0 ORDER BY l.done_at DESC LIMIT 100`, product)
	if err != nil {
		return h, err
	}
	for rows.Next() {
		var p PricePoint
		if err := rows.Scan(&p.At, &p.Request, &p.Supplier, &p.Price, &p.Qty, &p.Buyer); err != nil {
			rows.Close()
			return h, err
		}
		h.Purchases = append(h.Purchases, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return h, err
	}
	rows, err = s.DB.QueryContext(ctx, `SELECT st.at, st.price, st.note, a.display_name FROM purchase_standards st JOIN accounts a ON a.id = st.by_id
		WHERE st.product_id::text = $1 ORDER BY st.id DESC LIMIT 50`, product)
	if err != nil {
		return h, err
	}
	defer rows.Close()
	for rows.Next() {
		var c StandardChange
		if err := rows.Scan(&c.At, &c.Price, &c.Note, &c.By); err != nil {
			return h, err
		}
		h.Standards = append(h.Standards, c)
	}
	return h, rows.Err()
}
