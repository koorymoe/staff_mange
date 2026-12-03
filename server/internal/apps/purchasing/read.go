package purchasing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lib/pq"

	"alamani/internal/platform/httpx"
)

func pqArray(v []string) any { return pq.Array(v) }

type Request struct {
	ID          string     `json:"id"`
	Code        string     `json:"code"`
	Kind        string     `json:"kind"`
	Booking     *string    `json:"booking"`  // رقم الحجز (٣.١ يطلع رقمه واسم الزبون)
	Customer    *string    `json:"customer"` // اسم الزبون
	Project     *string    `json:"project"`  // رقم المشروع (المشاريع ٥.٢)
	Requester   string     `json:"requester"`
	Note        *string    `json:"note"`
	Source      string     `json:"source"`
	Status      string     `json:"status"`
	StatusAr    string     `json:"statusAr"`
	Total       *int64     `json:"total"`
	Lines       int        `json:"lines"`
	LinesDone   int        `json:"linesDone"`
	Reason      *string    `json:"reason"`
	CreatedAt   time.Time  `json:"createdAt"`
	ClosedAt    *time.Time `json:"closedAt"`
	RequesterID string     `json:"-"`
}

const reqCols = `r.id, r.code, r.kind, b.code, c.name, pj.code, a.display_name, r.note, r.source, r.status, r.priced_total,
	(SELECT count(*) FROM material_lines l WHERE l.request_id = r.id), (SELECT count(*) FROM material_lines l WHERE l.request_id = r.id AND l.done),
	r.reason, r.created_at, r.closed_at, r.requester_id
	FROM material_requests r JOIN accounts a ON a.id = r.requester_id LEFT JOIN bookings b ON b.id = r.booking_id LEFT JOIN customers c ON c.id = b.customer_id
	LEFT JOIN projects pj ON pj.id = r.project_id`

func scanReq(sc interface{ Scan(...any) error }) (Request, error) {
	var x Request
	err := sc.Scan(&x.ID, &x.Code, &x.Kind, &x.Booking, &x.Customer, &x.Project, &x.Requester, &x.Note, &x.Source, &x.Status, &x.Total, &x.Lines, &x.LinesDone, &x.Reason, &x.CreatedAt, &x.ClosedAt, &x.RequesterID)
	x.StatusAr = StatusAr[x.Status]
	return x, err
}

// List طلبات المواد: open = المفتوحة (بانتظار التوفير، الموافقة، جاري التوفير)، أو حالة وحدة. requester = طلبات شخص.
func (s *Service) List(ctx context.Context, status, requester string) ([]Request, error) {
	conds, args := []string{}, []any{}
	switch {
	case status == "open" || (status == "" && requester == ""):
		conds = append(conds, `r.status IN ('new','approval','buying')`)
	case status != "":
		args = append(args, status)
		conds = append(conds, fmt.Sprintf("r.status = $%d", len(args)))
	}
	if requester != "" {
		args = append(args, requester)
		conds = append(conds, fmt.Sprintf("r.requester_id = $%d", len(args)))
	}
	if len(conds) == 0 {
		conds = append(conds, "true")
	}
	where := strings.Join(conds, " AND ")
	rows, err := s.DB.QueryContext(ctx, `SELECT `+reqCols+` WHERE `+where+` ORDER BY r.created_at DESC LIMIT 300`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Request{}
	for rows.Next() {
		x, err := scanReq(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

type Line struct {
	ID               string   `json:"id"`
	ProductID        *string  `json:"productId"`
	Description      string   `json:"description"`
	UnitLabel        *string  `json:"unitLabel"`
	Qty              float64  `json:"qty"`
	SupplierID       *string  `json:"supplierId"`
	Supplier         *string  `json:"supplier"`
	UnitPrice        *int64   `json:"unitPrice"`
	Done             bool     `json:"done"`
	ProvidedQty      *float64 `json:"providedQty"`
	ProvidedPrice    *int64   `json:"providedPrice"`
	ProvidedSupplier *string  `json:"providedSupplier"`
	Location         *string  `json:"location"`
}

type Quote struct {
	Round    int     `json:"round"`
	Supplier string  `json:"supplier"`
	Total    int64   `json:"total"`
	Chosen   bool    `json:"chosen"`
	Note     *string `json:"note"`
}

type Event struct {
	Kind string    `json:"kind"`
	From *string   `json:"from"`
	To   *string   `json:"to"`
	Note *string   `json:"note"`
	By   *string   `json:"by"`
	At   time.Time `json:"at"`
}

type Detail struct {
	Request
	Justification *string  `json:"justification"`
	Round         int      `json:"round"`
	Rated         []string `json:"rated"` // الموردين اللي انقيّموا بهالطلب
	Items         []Line   `json:"items"`
	Quotes        []Quote  `json:"quotes"`
	Events        []Event  `json:"events"`
}

// Get تفاصيل طلب. requester غير فاضي = بس إذا هو صاحبه (غيره = مو موجود).
func (s *Service) Get(ctx context.Context, id, requester string) (Detail, error) {
	var d Detail
	r, err := scanReq(s.DB.QueryRowContext(ctx, `SELECT `+reqCols+` WHERE r.id::text = $1`, id))
	if errors.Is(err, sql.ErrNoRows) || (err == nil && requester != "" && r.RequesterID != requester) {
		return d, httpx.NotFound{Msg: "الطلب مو موجود"}
	}
	if err != nil {
		return d, err
	}
	d.Request = r
	if err := s.DB.QueryRowContext(ctx, `SELECT justification, round FROM material_requests WHERE id = $1`, r.ID).Scan(&d.Justification, &d.Round); err != nil {
		return d, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT l.id, l.product_id, l.description, l.unit_label, l.qty, l.supplier_id, sp.name_ar, l.unit_price, l.done, l.provided_qty, l.provided_price, pp.name_ar, lc.name_ar
		FROM material_lines l LEFT JOIN suppliers sp ON sp.id = l.supplier_id LEFT JOIN suppliers pp ON pp.id = l.provided_supplier LEFT JOIN stock_locations lc ON lc.id = l.location_id
		WHERE l.request_id = $1 ORDER BY l.sort`, r.ID)
	if err != nil {
		return d, err
	}
	for rows.Next() {
		var l Line
		if err := rows.Scan(&l.ID, &l.ProductID, &l.Description, &l.UnitLabel, &l.Qty, &l.SupplierID, &l.Supplier, &l.UnitPrice, &l.Done, &l.ProvidedQty, &l.ProvidedPrice, &l.ProvidedSupplier, &l.Location); err != nil {
			rows.Close()
			return d, err
		}
		d.Items = append(d.Items, l)
	}
	rows.Close()
	rows, err = s.DB.QueryContext(ctx, `SELECT q.round, sp.name_ar, q.total, q.chosen, q.note FROM material_quotes q JOIN suppliers sp ON sp.id = q.supplier_id WHERE q.request_id = $1 ORDER BY q.round DESC, q.chosen DESC, q.total`, r.ID)
	if err != nil {
		return d, err
	}
	d.Quotes = []Quote{}
	for rows.Next() {
		var q Quote
		if err := rows.Scan(&q.Round, &q.Supplier, &q.Total, &q.Chosen, &q.Note); err != nil {
			rows.Close()
			return d, err
		}
		d.Quotes = append(d.Quotes, q)
	}
	rows.Close()
	rows, err = s.DB.QueryContext(ctx, `SELECT supplier_id FROM supplier_ratings WHERE request_id = $1`, r.ID)
	if err != nil {
		return d, err
	}
	d.Rated = []string{}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return d, err
		}
		d.Rated = append(d.Rated, v)
	}
	rows.Close()
	rows, err = s.DB.QueryContext(ctx, `SELECT e.kind, e.from_st, e.to_st, e.note, a.display_name, e.at FROM material_events e LEFT JOIN accounts a ON a.id = e.by_id WHERE e.request_id = $1 ORDER BY e.id`, r.ID)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	d.Events = []Event{}
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.Kind, &e.From, &e.To, &e.Note, &e.By, &e.At); err != nil {
			return d, err
		}
		d.Events = append(d.Events, e)
	}
	return d, rows.Err()
}

type Opt struct {
	ID     string `json:"id"`
	NameAr string `json:"nameAr"`
}

// Locations مواقع المخزن الفعالة (لـ«تم» مادة الكتالوج — ٣.١١).
func (s *Service) Locations(ctx context.Context) ([]Opt, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name_ar FROM stock_locations WHERE active ORDER BY name_ar`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Opt{}
	for rows.Next() {
		var o Opt
		if err := rows.Scan(&o.ID, &o.NameAr); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
