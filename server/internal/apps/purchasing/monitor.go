package purchasing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"alamani/internal/apps/notifications"
	"alamani/internal/core"
	"alamani/internal/platform/clock"
	"alamani/internal/platform/httpx"
)

// ═══ ٣.٤ / ٣.١٥ رقابة الأسعار — تنبيه بلا عقوبة (ماكو غرامات ولا نقاط) ═══

const (
	window  = 90 // يوم: الستاندرد المحسوب والميل
	biasMin = 5  // أقل عدد مواد «تمّت» للشخص بالفترة قبل ما ينحسب الميل (حتى شراء واحد ما يصير «100٪»)
)

func monthOf(t time.Time) string { return t.In(clock.Baghdad).Format("2006-01") }

// Standard السعر الستاندرد لمنتج: اليدوي إذا موجود (يغلب)، وإلا أرخص سعر فعلي آخر 90 يوم (بدون المادة except).
func standard(ctx context.Context, x interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, product, except string, now time.Time) (price int64, manual, ok bool, err error) {
	var p sql.NullInt64
	err = x.QueryRowContext(ctx, `SELECT price FROM purchase_standards WHERE product_id::text = $1 ORDER BY id DESC LIMIT 1`, product).Scan(&p)
	if err == nil && p.Valid {
		return p.Int64, true, true, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, false, false, err
	}
	err = x.QueryRowContext(ctx, `SELECT min(provided_price) FROM material_lines WHERE done AND product_id::text = $1 AND id::text <> $2 AND provided_qty > 0
		AND done_at >= $3::timestamptz - interval '90 days'`, product, except, now).Scan(&p)
	return p.Int64, false, p.Valid, err
}

type alert struct {
	kind, request, line, buyer, supplier, product string
	expected, actual, diff                        int64
	pct                                           float64
	justification                                 string
}

func pctOver(actual, base int64) float64 {
	if base <= 0 {
		return 0
	}
	return math.Round(float64(actual-base)*10000/float64(base)) / 100
}

// raise يسجل التنبيه (مرة وحدة) ويبلّغ رئيس سلاسل التوريد ووحدة المراقبة (٣.١٥)، وإذا بلا تبرير يطلبه من المشتري.
func (s *Service) raise(ctx context.Context, tx *sql.Tx, a alert) error {
	var id string
	var justifiedAt any
	if a.justification != "" {
		justifiedAt = s.now()
	}
	err := tx.QueryRowContext(ctx, `INSERT INTO purchase_alerts (kind, request_id, line_id, buyer_id, supplier_id, product_id, expected, actual, diff, pct, month, justification, justified_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13) ON CONFLICT DO NOTHING RETURNING id`,
		a.kind, nz(a.request), nz(a.line), a.buyer, a.supplier, nz(a.product), a.expected, a.actual, a.diff, a.pct, monthOf(s.now()), nz(a.justification), justifiedAt).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil // منبَّه من قبل
	}
	if err != nil {
		return err
	}
	var buyer, sup string
	if err := tx.QueryRowContext(ctx, `SELECT (SELECT display_name FROM accounts WHERE id = $1), (SELECT name_ar FROM suppliers WHERE id = $2)`, a.buyer, a.supplier).Scan(&buyer, &sup); err != nil {
		return err
	}
	title := fmt.Sprintf("رقابة الشراء: %s — %s من «%s»", AlertAr[a.kind], buyer, sup)
	if a.diff > 0 {
		title += fmt.Sprintf(" · الفرق %s دينار (%s٪)", money(a.diff), trim(a.pct))
	} else {
		title += fmt.Sprintf(" (%s٪)", trim(a.pct))
	}
	to, err := s.monitors(ctx, tx)
	if err != nil {
		return err
	}
	for _, acc := range to {
		if acc == a.buyer {
			continue // ما يتبلّغ عن نفسه — رئيسه والمراقبة يشوفون
		}
		if err := notifications.Notify(ctx, tx, notifications.New{AccountID: acc, Category: "purchasing", Title: title, Link: "/admin/purchase-monitor", EventKey: "palert:" + id}); err != nil {
			return err
		}
	}
	if a.justification == "" {
		return notifications.Notify(ctx, tx, notifications.New{AccountID: a.buyer, Category: "purchasing", High: true,
			Title: "تنبيه رقابة (" + AlertAr[a.kind] + ") — اكتب التبرير", Link: "/admin/purchasing?alerts=1", EventKey: "palert-why:" + id})
	}
	return nil
}

// monitors (٣.١٥) رئيس سلاسل التوريد (أعلى كرسي بوحدة supply) وكل اللي بوحدة المراقبة (admin_monitoring). ماكو أحد = المالك.
func (s *Service) monitors(ctx context.Context, tx *sql.Tx) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `WITH e AS (SELECT e.account_id, u.code, p.authority_rank FROM org_effective_assignments($1) e
			JOIN org_positions p ON p.id = e.position_id JOIN org_units u ON u.id = e.unit_id
			JOIN org_structure_versions v ON v.id = u.version_id AND v.status = 'active' WHERE u.code IN ('supply','admin_monitoring'))
		SELECT DISTINCT account_id FROM e WHERE code = 'admin_monitoring' OR authority_rank = (SELECT max(authority_rank) FROM e WHERE code = 'supply')`, s.today())
	if err != nil {
		return nil, err
	}
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, v)
	}
	rows.Close()
	if len(out) == 0 {
		var o string
		if err := tx.QueryRowContext(ctx, `SELECT id FROM accounts WHERE is_owner AND active LIMIT 1`).Scan(&o); err == nil {
			out = append(out, o)
		}
	}
	return out, nil
}

// checkLine (بعد «تم») أغلى من الستاندرد · المورد رفع سعره · الميل لمورد.
func (s *Service) checkLine(ctx context.Context, tx *sql.Tx, cfg Config, req, line, buyer, supplier, product string, qty float64, price int64) error {
	if product != "" && qty > 0 {
		std, _, ok, err := standard(ctx, tx, product, line, s.now())
		if err != nil {
			return err
		}
		if ok && price*100 > std*int64(100+cfg.PctOverStandard) {
			if err := s.raise(ctx, tx, alert{kind: "over_standard", request: req, line: line, buyer: buyer, supplier: supplier, product: product,
				expected: std, actual: price, diff: int64(math.Round(float64(price-std) * qty)), pct: pctOver(price, std)}); err != nil {
				return err
			}
		}
		var prev sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT provided_price FROM material_lines WHERE done AND product_id::text = $1 AND provided_supplier::text = $2 AND id::text <> $3 AND provided_qty > 0
			ORDER BY done_at DESC LIMIT 1`, product, supplier, line).Scan(&prev); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if prev.Valid && price*100 > prev.Int64*int64(100+cfg.PctSupplierRaise) {
			if err := s.raise(ctx, tx, alert{kind: "supplier_raise", request: req, line: line, buyer: buyer, supplier: supplier, product: product,
				expected: prev.Int64, actual: price, diff: int64(math.Round(float64(price-prev.Int64) * qty)), pct: pctOver(price, prev.Int64)}); err != nil {
				return err
			}
		}
	}
	return s.checkBias(ctx, tx, cfg, buyer)
}

// checkBias (٣.٤) حصة مورد واحد ≥ النسبة من مشتريات الشخص آخر 90 يوم (بالدينار)، مرة بالشهر لكل شخص ومورد.
func (s *Service) checkBias(ctx context.Context, tx *sql.Tx, cfg Config, buyer string) error {
	rows, err := tx.QueryContext(ctx, `SELECT provided_supplier, sum(round(provided_qty * provided_price))::bigint, count(*) OVER ()
		FROM material_lines WHERE done AND done_by = $1 AND provided_qty > 0 AND done_at >= $2::timestamptz - interval '90 days'
		GROUP BY provided_supplier`, buyer, s.now())
	if err != nil {
		return err
	}
	type share struct {
		sup   string
		spend int64
	}
	var all []share
	var total int64
	for rows.Next() {
		var x share
		var n int
		if err := rows.Scan(&x.sup, &x.spend, &n); err != nil {
			rows.Close()
			return err
		}
		all = append(all, x)
		total += x.spend
	}
	rows.Close()
	var lines int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM material_lines WHERE done AND done_by = $1 AND provided_qty > 0 AND done_at >= $2::timestamptz - interval '90 days'`, buyer, s.now()).Scan(&lines); err != nil {
		return err
	}
	if lines < biasMin || total <= 0 {
		return nil
	}
	for _, x := range all {
		pct := math.Round(float64(x.spend)*10000/float64(total)) / 100
		if pct >= float64(cfg.PctBias) {
			if err := s.raise(ctx, tx, alert{kind: "bias", buyer: buyer, supplier: x.sup, actual: x.spend, expected: total, pct: pct}); err != nil {
				return err
			}
		}
	}
	return nil
}

func money(n int64) string {
	s := fmt.Sprint(n)
	out := ""
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out += ","
		}
		out += string(c)
	}
	return out
}

// ═══ القراءة والتبرير ═══

type Alert struct {
	ID            string     `json:"id"`
	Kind          string     `json:"kind"`
	KindAr        string     `json:"kindAr"`
	Request       *string    `json:"request"` // رقم الطلب
	RequestID     *string    `json:"requestId"`
	Item          *string    `json:"item"`
	Buyer         string     `json:"buyer"`
	BuyerID       string     `json:"buyerId"`
	Supplier      string     `json:"supplier"`
	Expected      *int64     `json:"expected"`
	Actual        *int64     `json:"actual"`
	Diff          int64      `json:"diff"`
	Pct           float64    `json:"pct"`
	Month         string     `json:"month"`
	Justification *string    `json:"justification"`
	JustifiedAt   *time.Time `json:"justifiedAt"`
	CreatedAt     time.Time  `json:"createdAt"`
}

// Alerts التنبيهات: month (YYYY-MM) أو فاضي = الكل · open = بلا تبرير · buyer = تنبيهات شخص.
func (s *Service) Alerts(ctx context.Context, month string, open bool, buyer string) ([]Alert, error) {
	conds, args := []string{"true"}, []any{}
	if month != "" {
		args = append(args, month)
		conds = append(conds, fmt.Sprintf("a.month = $%d", len(args)))
	}
	if open {
		conds = append(conds, "a.justification IS NULL")
	}
	if buyer != "" {
		args = append(args, buyer)
		conds = append(conds, fmt.Sprintf("a.buyer_id = $%d", len(args)))
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT a.id, a.kind, r.code, a.request_id, COALESCE(l.description, p.name_ar), u.display_name, a.buyer_id, sp.name_ar,
		a.expected, a.actual, a.diff, a.pct, a.month, a.justification, a.justified_at, a.created_at
		FROM purchase_alerts a JOIN accounts u ON u.id = a.buyer_id JOIN suppliers sp ON sp.id = a.supplier_id
		LEFT JOIN material_requests r ON r.id = a.request_id LEFT JOIN material_lines l ON l.id = a.line_id LEFT JOIN stock_products p ON p.id = a.product_id
		WHERE `+strings.Join(conds, " AND ")+` ORDER BY a.created_at DESC LIMIT 500`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Alert{}
	for rows.Next() {
		var a Alert
		if err := rows.Scan(&a.ID, &a.Kind, &a.Request, &a.RequestID, &a.Item, &a.Buyer, &a.BuyerID, &a.Supplier, &a.Expected, &a.Actual, &a.Diff, &a.Pct, &a.Month,
			&a.Justification, &a.JustifiedAt, &a.CreatedAt); err != nil {
			return nil, err
		}
		a.KindAr = AlertAr[a.Kind]
		out = append(out, a)
	}
	return out, rows.Err()
}

// Justify المشتري نفسه يكتب التبرير (مرة وحدة). تنبيه غيره = مو موجود.
func (s *Service) Justify(ctx context.Context, by core.Actor, id, text string) error {
	text = strings.TrimSpace(text)
	if l := utf8.RuneCountInString(text); l < 5 || l > 1000 {
		return uerr{Msg: "اكتب التبرير (5 أحرف على الأقل)"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE purchase_alerts SET justification = $3, justified_at = now() WHERE id::text = $1 AND buyer_id = $2 AND justification IS NULL`, id, by.ID, text)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return httpx.NotFound{Msg: "التنبيه مو موجود أو متبرَّر"}
		}
		return record(ctx, tx, by, ActHandle, "purchase_alert", id, nil, text)
	})
}

// ═══ الستاندرد ═══

type Standard struct {
	ProductID string  `json:"productId"`
	Product   string  `json:"product"`
	Unit      string  `json:"unitLabel"`
	Price     *int64  `json:"price"`  // الحالي (يدوي أو محسوب)
	Manual    bool    `json:"manual"` // اليدوي يغلب
	Note      *string `json:"note"`
	Last      *int64  `json:"last"` // آخر سعر شراء
}

func (s *Service) Standards(ctx context.Context) ([]Standard, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT p.id, p.name_ar, p.unit_label,
		(SELECT price FROM purchase_standards st WHERE st.product_id = p.id ORDER BY st.id DESC LIMIT 1),
		(SELECT note FROM purchase_standards st WHERE st.product_id = p.id ORDER BY st.id DESC LIMIT 1),
		(SELECT min(provided_price) FROM material_lines l WHERE l.done AND l.product_id = p.id AND l.provided_qty > 0 AND l.done_at >= $1::timestamptz - interval '90 days'),
		(SELECT provided_price FROM material_lines l WHERE l.done AND l.product_id = p.id AND l.provided_qty > 0 ORDER BY l.done_at DESC LIMIT 1)
		FROM stock_products p WHERE p.active ORDER BY p.name_ar`, s.now())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Standard{}
	for rows.Next() {
		var x Standard
		var manual, computed sql.NullInt64
		if err := rows.Scan(&x.ProductID, &x.Product, &x.Unit, &manual, &x.Note, &computed, &x.Last); err != nil {
			return nil, err
		}
		if manual.Valid {
			x.Price, x.Manual = &manual.Int64, true
		} else if computed.Valid {
			x.Price, x.Note = &computed.Int64, nil
		} else {
			x.Note = nil
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// SetStandard (٣.٤) السعر اليدوي يغلب المحسوب. nil = رجّع للمحسوب.
func (s *Service) SetStandard(ctx context.Context, by core.Actor, product string, price *int64, note string) error {
	note = strings.TrimSpace(note)
	if price != nil && *price < 0 {
		return uerr{Msg: "السعر ما يكون بالسالب"}
	}
	if utf8.RuneCountInString(note) > 300 {
		return uerr{Msg: "الملاحظة طويلة"}
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO purchase_standards (product_id, price, note, by_id) SELECT id, $2, $3, $4 FROM stock_products WHERE id::text = $1`, product, price, nz(note), by.ID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return httpx.NotFound{Msg: "المنتج مو موجود"}
		}
		return record(ctx, tx, by, ActSettings, "stock_product", product, map[string]any{"standard": price}, note)
	})
}
