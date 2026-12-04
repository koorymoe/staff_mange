package bookings

import (
	"context"
	"net/http"
	"time"

	"alamani/internal/apps/customers"
	"alamani/internal/core"
	"alamani/internal/platform/httpx"

	"github.com/lib/pq"
)

// CUSTOMERS ٢.٤ «ملف الزبون: سجل حجوزاته» + OUTPUTS «تنبيه بحجوزات الزبون المفتوحة قبل ما ينسجل له حجز ثاني».
// بلا فلوس: الرقم والنوع والحالة والموعد والخدمات والليدر بس. ويا الزبائن المدموجين بيه (customers.Family).

type Hist struct {
	ID          string     `json:"id"`
	Code        string     `json:"code"`
	Kind        string     `json:"kind"`
	Status      string     `json:"status"`
	StatusAr    string     `json:"statusAr"`
	Appointment *string    `json:"appointment"`
	Services    string     `json:"services"`
	Leader      *string    `json:"leader"`
	CreatedAt   time.Time  `json:"createdAt"`
	DoneAt      *time.Time `json:"doneAt"`
}

var openStatuses = []string{"new", "waiting", "confirmed", "in_progress"}

func (s *Service) customerBookings(ctx context.Context, customerID string, onlyOpen bool) ([]Hist, error) {
	fam, err := customers.Family(ctx, s.DB, customerID)
	if err != nil {
		return nil, err
	}
	if len(fam) == 0 {
		return nil, httpx.NotFound{Msg: "الزبون مو موجود"}
	}
	st := []string{}
	if onlyOpen {
		st = openStatuses
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT b.id, b.code, k.name_ar, b.status, to_char(b.appointment, 'YYYY-MM-DD'),
			COALESCE((SELECT string_agg(DISTINCT l.item_name, '، ') FROM booking_lines l WHERE l.booking_id = b.id AND l.removed_at IS NULL), ''),
			(SELECT a.display_name FROM booking_crew bc JOIN accounts a ON a.id = bc.account_id WHERE bc.booking_id = b.id AND bc.role = 'leader' AND bc.removed_at IS NULL LIMIT 1),
			b.created_at, b.done_at
		FROM bookings b JOIN settings_items k ON k.id = b.kind_id
		WHERE b.customer_id::text = ANY($1) AND (cardinality($2::text[]) = 0 OR b.status = ANY($2))
		ORDER BY b.created_at DESC LIMIT 200`, pq.Array(fam), pq.Array(st))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Hist{}
	for rows.Next() {
		var h Hist
		if err := rows.Scan(&h.ID, &h.Code, &h.Kind, &h.Status, &h.Appointment, &h.Services, &h.Leader, &h.CreatedAt, &h.DoneAt); err != nil {
			return nil, err
		}
		h.StatusAr = StatusAr[h.Status]
		out = append(out, h)
	}
	return out, rows.Err()
}

func mountHistory(rt *core.Router, s *Service) {
	reply := func(w http.ResponseWriter, v []Hist, err error) {
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, map[string]any{"list": v})
	}
	// ملف الزبون (صفحة الزبائن — customers.view)
	rt.Handle("GET /api/v1/customers/{id}/bookings", customers.ActView, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.customerBookings(r.Context(), r.PathValue("id"), false)
		reply(w, v, err)
	})
	// تسجيل حجز جديد: الحجوزات المفتوحة لنفس الزبون
	rt.Handle("GET /api/v1/bookings-open/{customer}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.customerBookings(r.Context(), r.PathValue("customer"), true)
		reply(w, v, err)
	})
}
