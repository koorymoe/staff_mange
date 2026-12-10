package oldui

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"

	"github.com/lib/pq"
)

// المشتريات بالشاشة القديمة ← طلبات المواد بـv2 (purchasing).
// القديم: «بانتظار» ← «تم التوفير» بخطوة وحدة. v2: بانتظار التوفير ← تسعير (مورد وسعر لكل مادة) ← موافقة ← «تم» لكل مادة ويا تقييم المورد.
// فـ«تم التوفير» بالقديم: الطلب الجديد يتسعّر ويروح للموافقة، والطلب الموافَق عليه يتأشّر «تم» بعد تقييم المورد (نافذة التقييم القديمة نفسها).

type v2MatReq struct {
	ID        string     `json:"id"`
	Code      string     `json:"code"`
	Kind      string     `json:"kind"`
	Booking   *string    `json:"booking"`
	Customer  *string    `json:"customer"`
	Requester string     `json:"requester"`
	Note      *string    `json:"note"`
	Source    string     `json:"source"`
	Status    string     `json:"status"`
	StatusAr  string     `json:"statusAr"`
	Total     *int64     `json:"total"`
	Reason    *string    `json:"reason"`
	CreatedAt time.Time  `json:"createdAt"`
	ClosedAt  *time.Time `json:"closedAt"`
}

var procStatusOld = map[string]string{"new": "PENDING", "approval": "IN_PROGRESS", "buying": "IN_PROGRESS", "done": "FULFILLED", "rejected": "REJECTED", "withdrawn": "REJECTED"}

// الطلب الموافق عليه: «تم التوفير» بالقديم ينحفظ لحد ما ينكتب التقييم (v2 يطلب تقييم المورد ويا أول «تم» منه).
type procPending struct {
	at       time.Time
	supplier string
	lines    map[string]int64 // المادة ← السعر الفعلي للقطعة
}

var procStash sync.Map // actor|request → procPending

func procKey(r *http.Request, id string) string { return core.ActorFrom(r.Context()).ID + "|" + id }

const (
	procAll  = "/api/v1/purchasing/requests"
	procMine = "/api/v1/me/purchasing"
)

// procOld يبني شكل القديم لطلبات وصلت من قائمة v2 (يعني الشخص يشوفها) — البنود والأسماء تنقرا لهالطلبات بس.
func (s *Service) procOld(ctx context.Context, rs []v2MatReq) ([]map[string]any, error) {
	ids := make([]string, 0, len(rs))
	for _, x := range rs {
		ids = append(ids, x.ID)
	}
	type extra struct {
		requesterID                string
		bookingID, customerID, ph  *string
		fulfilledBy, fulfilledName *string
		supplierID, supplierName   *string
	}
	ex := map[string]extra{}
	rows, err := s.DB.QueryContext(ctx, `SELECT r.id::text, r.requester_id::text, r.booking_id::text, c.id::text, c.phone,
			(SELECT l.done_by::text FROM material_lines l WHERE l.request_id = r.id AND l.done ORDER BY l.done_at DESC LIMIT 1),
			(SELECT a.display_name FROM material_lines l JOIN accounts a ON a.id = l.done_by WHERE l.request_id = r.id AND l.done ORDER BY l.done_at DESC LIMIT 1),
			(SELECT COALESCE(l.provided_supplier, l.supplier_id)::text FROM material_lines l WHERE l.request_id = r.id AND COALESCE(l.provided_supplier, l.supplier_id) IS NOT NULL ORDER BY l.sort LIMIT 1),
			(SELECT sp.name_ar FROM material_lines l JOIN suppliers sp ON sp.id = COALESCE(l.provided_supplier, l.supplier_id) WHERE l.request_id = r.id ORDER BY l.sort LIMIT 1)
		FROM material_requests r LEFT JOIN bookings b ON b.id = r.booking_id LEFT JOIN customers c ON c.id = b.customer_id
		WHERE r.id::text = ANY($1)`, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		var e extra
		if err := rows.Scan(&id, &e.requesterID, &e.bookingID, &e.customerID, &e.ph, &e.fulfilledBy, &e.fulfilledName, &e.supplierID, &e.supplierName); err != nil {
			rows.Close()
			return nil, err
		}
		ex[id] = e
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	items := map[string][]map[string]any{}
	lr, err := s.DB.QueryContext(ctx, `SELECT l.id::text, l.request_id::text, l.description, l.qty, COALESCE(l.provided_price, l.unit_price), l.done, COALESCE(l.provided_qty, l.qty)
		FROM material_lines l WHERE l.request_id::text = ANY($1) ORDER BY l.request_id, l.sort`, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer lr.Close()
	for lr.Next() {
		var id, req, desc string
		var qty, got float64
		var price *int64
		var done bool
		if err := lr.Scan(&id, &req, &desc, &qty, &price, &done, &got); err != nil {
			return nil, err
		}
		var total any
		if price != nil {
			total = int64(math.Round(float64(*price) * got))
		}
		items[req] = append(items[req], map[string]any{"id": id, "requestId": req, "productName": desc, "quantity": qty, "unitPrice": price, "totalPrice": total,
			"fulfilled": done, "model": nil, "spec": nil, "itemNotes": nil})
	}
	if err := lr.Err(); err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(rs))
	for _, x := range rs {
		e := ex[x.ID]
		typ, lbl := "PERSONAL_SUPPLY", "احتياج"
		if x.Kind == "customer" {
			typ, lbl = "CUSTOMER_PRODUCT", "للزبون"
		} else if x.Kind == "project" {
			typ, lbl = "MANUAL_SUPPLY", "للمشروع"
		}
		var booking any
		if e.bookingID != nil {
			var cust any
			if e.customerID != nil {
				cust = map[string]any{"id": *e.customerID, "name": sval(x.Customer), "phone": sval(e.ph)}
			}
			booking = map[string]any{"id": *e.bookingID, "code": sval(x.Booking), "customer": cust}
		}
		var sup, fb any
		if e.supplierID != nil {
			sup = map[string]any{"id": *e.supplierID, "name": sval(e.supplierName)}
		}
		if e.fulfilledBy != nil {
			fb = map[string]any{"id": *e.fulfilledBy, "name": sval(e.fulfilledName)}
		}
		notes := x.Note
		fnotes := x.Reason
		if x.Status == "approval" {
			s := "بانتظار الموافقة على الشراء"
			fnotes = &s
		}
		it := items[x.ID]
		if it == nil {
			it = []map[string]any{}
		}
		out = append(out, map[string]any{
			"id": x.ID, "code": x.Code, "remindedAt": nil,
			"requestedBy": map[string]any{"id": e.requesterID, "name": x.Requester, "role": ""}, "requestedById": e.requesterID,
			"booking": booking, "bookingId": e.bookingID, "requestType": typ, "typeLabel": lbl,
			"supplierId": e.supplierID, "supplier": sup, "notes": notes, "status": procStatusOld[x.Status], "v2Status": x.Status, "v2StatusAr": x.StatusAr,
			"fulfilledBy": fb, "fulfilledById": e.fulfilledBy, "totalCost": x.Total, "fulfillmentNotes": fnotes,
			"createdAt": x.CreatedAt, "fulfilledAt": x.ClosedAt, "items": it,
		})
	}
	return out, nil
}

// procList: مسؤول المشتريات ياخذ كل الطلبات (المفتوحة والمسكّرة)، والموظف ياخذ طلباته.
func (s *Service) procList(w http.ResponseWriter, r *http.Request) ([]v2MatReq, bool) {
	var all []v2MatReq
	if c, _ := s.fwd(r, "GET", procAll, nil); c == 200 {
		for _, st := range []string{"open", "done", "rejected", "withdrawn"} {
			var part []v2MatReq
			if !s.getList(w, r, procAll+"?status="+st, &part) {
				return nil, false
			}
			all = append(all, part...)
		}
		return all, true
	}
	if !s.getList(w, r, procMine, &all) {
		return nil, false
	}
	return all, true
}

func (s *Service) procOne(w http.ResponseWriter, r *http.Request, id string) {
	var d v2MatReq
	path := procAll + "/" + url.PathEscape(id)
	if c, _ := s.fwd(r, "GET", path, nil); c != 200 {
		path = procMine + "/" + url.PathEscape(id)
	}
	if !s.get(w, r, "GET", path, nil, &d) {
		return
	}
	out, err := s.procOld(r.Context(), []v2MatReq{d})
	if err != nil {
		httpx.Fail(w, err)
		return
	}
	httpx.JSON(w, 200, out[0])
}

func num(m map[string]any, k string) (float64, bool) {
	switch v := m[k].(type) {
	case float64:
		return v, true
	case string:
		var f float64
		if err := json.Unmarshal([]byte(v), &f); err == nil {
			return f, true
		}
	}
	return 0, false
}

func (s *Service) mountProcurement() {
	s.handle("GET /api/v1/old/procurement", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		rs, ok := s.procList(w, r)
		if !ok {
			return
		}
		out, err := s.procOld(r.Context(), rs)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, out)
	})
	s.handle("GET /api/v1/old/procurement/stats", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		rs, ok := s.procList(w, r)
		if !ok {
			return
		}
		ids := []string{}
		pending, fulfilled := 0, 0
		for _, x := range rs {
			ids = append(ids, x.ID)
			switch x.Status {
			case "new":
				pending++
			case "done":
				fulfilled++
			}
		}
		// المصروف = اللي انشرى فعلاً («تم»: الكمية المتوفرة × السعر الفعلي)، بشهر بغداد
		var spent, month, lines int64
		byMonth := map[string]int64{}
		rows, err := s.DB.QueryContext(r.Context(), `SELECT to_char(l.done_at AT TIME ZONE 'Asia/Baghdad', 'YYYY-MM'), COALESCE(sum(round(l.provided_qty * l.provided_price)), 0)::bigint
			FROM material_lines l WHERE l.request_id::text = ANY($1) AND l.done GROUP BY 1`, pq.Array(ids))
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		defer rows.Close()
		now := time.Now().In(baghdad).Format("2006-01")
		for rows.Next() {
			var m string
			var v int64
			if err := rows.Scan(&m, &v); err != nil {
				httpx.Fail(w, err)
				return
			}
			byMonth[m] = v
			spent += v
			if m == now {
				month = v
			}
		}
		if err := s.DB.QueryRowContext(r.Context(), `SELECT count(*) FROM material_lines WHERE request_id::text = ANY($1)`, pq.Array(ids)).Scan(&lines); err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, map[string]any{"totalSpent": spent, "totalItems": lines, "pendingCount": pending, "monthlySpent": month, "fulfilledCount": fulfilled, "byMonth": byMonth})
	})
	s.handle("POST /api/v1/old/procurement", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		body := map[string]any{"kind": "internal", "note": strings.TrimSpace(str(in, "notes"))}
		if str(in, "requestType") == "CUSTOMER_PRODUCT" && str(in, "bookingId") != "" {
			var code string
			if err := s.DB.QueryRowContext(r.Context(), `SELECT code FROM bookings WHERE id::text = $1`, str(in, "bookingId")).Scan(&code); err != nil {
				httpx.Error(w, 400, "الحجز مو موجود")
				return
			}
			body["kind"], body["bookingCode"] = "customer", code
		}
		lines := []map[string]any{}
		items, _ := in["items"].([]any)
		for _, it := range items {
			m, _ := it.(map[string]any)
			parts := []string{strings.TrimSpace(str(m, "productName"))}
			for _, k := range []string{"model", "spec", "itemNotes"} {
				if v := strings.TrimSpace(str(m, k)); v != "" {
					parts = append(parts, v)
				}
			}
			if p, ok := num(m, "unitPrice"); ok && p > 0 {
				parts = append(parts, "سعر تقريبي "+strings.TrimSuffix(strings.TrimSuffix(jsonNum(p), ".0"), ".00"))
			}
			q, _ := num(m, "quantity")
			lines = append(lines, map[string]any{"description": strings.Join(parts, " · "), "qty": q})
		}
		body["lines"] = lines
		var res struct {
			ID string `json:"id"`
		}
		if !s.get(w, r, "POST", procMine, body, &res) {
			return
		}
		s.procOne(w, r, res.ID)
	})
	s.handle("PUT /api/v1/old/procurement/{id}/status", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		id := url.PathEscape(r.PathValue("id"))
		in := readBody(r)
		switch str(in, "status") {
		case "REJECTED":
			reason := strings.TrimSpace(str(in, "reason"))
			if reason == "" {
				reason = "رفضه مسؤول المشتريات من الشاشة القديمة"
			}
			if !s.get(w, r, "POST", procAll+"/"+id+"/reject", map[string]any{"reason": reason}, nil) {
				return
			}
		case "PENDING", "IN_PROGRESS":
			if !s.needs(w, r, procAll+"/"+id) { // v2 ما بيه «قيد التنفيذ» يدوي — الحالة تمشي بالتسعير والموافقة
				return
			}
		default:
			httpx.Error(w, 400, "الحالة مو معروفة")
			return
		}
		s.procOne(w, r, r.PathValue("id"))
	})
	s.handle("POST /api/v1/old/procurement/{id}/remind", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		if !s.needs(w, r, procMine+"/"+url.PathEscape(r.PathValue("id"))) {
			return
		}
		httpx.Error(w, 400, "ماكو تذكير يدوي بالنظام الجديد — الطلب واصل لصندوق المشتريات")
	})
	s.handle("PUT /api/v1/old/procurement/{id}/fulfill", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		var d struct {
			Status string `json:"status"`
			Items  []struct {
				ID   string  `json:"id"`
				Qty  float64 `json:"qty"`
				Done bool    `json:"done"`
			} `json:"items"`
		}
		if !s.get(w, r, "GET", procAll+"/"+url.PathEscape(id), nil, &d) {
			return
		}
		in := readBody(r)
		sup := str(in, "supplierId")
		if sup == "" {
			httpx.Error(w, 400, "لازم تحدد المورد الي انجابت منه المادة")
			return
		}
		given := map[string]map[string]any{}
		raw, _ := in["items"].([]any)
		for _, x := range raw {
			if m, ok := x.(map[string]any); ok {
				given[str(m, "id")] = m
			}
		}
		total, hasTotal := num(in, "totalCost")
		price := func(lineID string, qty float64) (int64, bool) {
			m := given[lineID]
			if p, ok := num(m, "unitPrice"); ok && p >= 0 {
				return int64(math.Round(p)), true
			}
			if t, ok := num(m, "totalPrice"); ok && t >= 0 && qty > 0 {
				return int64(math.Round(t / qty)), true
			}
			if hasTotal && len(d.Items) == 1 && qty > 0 {
				return int64(math.Round(total / qty)), true
			}
			return 0, false
		}
		switch d.Status {
		case "new":
			pl := []map[string]any{}
			for _, l := range d.Items {
				p, ok := price(l.ID, l.Qty)
				if !ok {
					httpx.Error(w, 400, "اكتب سعر كل مادة (النظام الجديد يسعّر كل مادة قبل الموافقة)")
					return
				}
				pl = append(pl, map[string]any{"lineId": l.ID, "supplierId": sup, "unitPrice": p})
			}
			qs := []map[string]any{}
			rq, _ := in["quotes"].([]any)
			for _, x := range rq {
				m, _ := x.(map[string]any)
				t, _ := num(m, "totalPrice")
				qs = append(qs, map[string]any{"supplierId": str(m, "supplierId"), "total": int64(math.Round(t))})
			}
			if !s.get(w, r, "POST", procAll+"/"+url.PathEscape(id)+"/price", map[string]any{"lines": pl, "quotes": qs, "justification": strings.TrimSpace(str(in, "fulfillmentNotes"))}, nil) {
				return
			}
		case "buying":
			p := procPending{at: time.Now(), supplier: sup, lines: map[string]int64{}}
			for _, l := range d.Items {
				if l.Done {
					continue
				}
				if m := given[l.ID]; m != nil {
					if f, ok := m["fulfilled"].(bool); ok && !f {
						continue
					}
				}
				pr, ok := price(l.ID, l.Qty)
				if !ok {
					httpx.Error(w, 400, "اكتب السعر الفعلي لكل مادة توفّرت")
					return
				}
				p.lines[l.ID] = pr
			}
			if len(p.lines) == 0 {
				httpx.Error(w, 400, "أشّر المواد اللي توفّرت")
				return
			}
			procStash.Store(procKey(r, id), p)
		case "approval":
			httpx.Error(w, 400, "الطلب بانتظار الموافقة على الشراء — بعد ما تنوافق أشّر «تم التوفير»")
			return
		default:
			httpx.Error(w, 400, "الطلب مسكّر")
			return
		}
		var cur v2MatReq
		if !s.get(w, r, "GET", procAll+"/"+url.PathEscape(id), nil, &cur) {
			return
		}
		out, err := s.procOld(r.Context(), []v2MatReq{cur})
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		out[0]["v2NeedsReview"] = d.Status == "buying"
		httpx.JSON(w, 200, out[0])
	})
	// التقييم بعد «تم التوفير»: هنا تنكتب «تم» لكل مادة ويا تقييم المورد (v2 يطلبه).
	s.handle("POST /api/v1/old/procurement/{id}/review", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !s.needs(w, r, procAll+"/"+url.PathEscape(id)) {
			return
		}
		v, ok := procStash.Load(procKey(r, id))
		if !ok || time.Since(v.(procPending).at) > 6*time.Hour {
			httpx.Error(w, 400, "التقييم ينحفظ ويا «تم التوفير» — ارجع أشّر «تم التوفير» للطلب")
			return
		}
		p := v.(procPending)
		in := readBody(r)
		g := func(k string) int { f, _ := num(in, k); return int(f) }
		rating := map[string]any{"price": g("price"), "quality": g("quality"), "speed": g("speed"), "commitment": g("punctuality"), "dealing": g("dealing")}
		var d struct {
			Items []struct {
				ID  string  `json:"id"`
				Qty float64 `json:"qty"`
			} `json:"items"`
		}
		if !s.get(w, r, "GET", procAll+"/"+url.PathEscape(id), nil, &d) {
			return
		}
		for _, l := range d.Items {
			pr, ok := p.lines[l.ID]
			if !ok {
				continue
			}
			if !s.get(w, r, "POST", procAll+"/"+url.PathEscape(id)+"/lines/"+url.PathEscape(l.ID)+"/done",
				map[string]any{"qty": l.Qty, "unitPrice": pr, "supplierId": p.supplier, "rating": rating}, nil) {
				return
			}
			delete(p.lines, l.ID)
		}
		procStash.Delete(procKey(r, id))
		httpx.JSON(w, 200, map[string]bool{"ok": true})
	})
}

func jsonNum(f float64) string {
	b, _ := json.Marshal(f)
	return string(b)
}

// ── رقابة المشتريات (لوحة القديم) ← رقابة v2. اللي ما إله مقابل (تثبيت المحاسب، الانحياز، التقرير الشهري بمعادلة القديم) يبقى 404 واللوحة تخفيه.

var procAlertKind = map[string]string{"cheaper_quote": "QUOTE", "over_standard": "OVER_STD", "supplier_raise": "JUMP", "bias": "PRICIER"}

func (s *Service) mountProcurementControl() {
	s.handle("GET /api/v1/old/procurement-policy", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		if !s.needs(w, r, procMine) {
			return
		}
		var lim int64
		if err := s.DB.QueryRowContext(r.Context(), `SELECT two_quote_limit FROM purchasing_config WHERE id = 1`).Scan(&lim); err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, map[string]int64{"quoteThreshold": lim})
	})
	s.handle("PUT /api/v1/old/procurement-policy", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		var c map[string]any
		if !s.get(w, r, "GET", "/api/v1/purchasing/settings", nil, &c) {
			return
		}
		v, _ := num(readBody(r), "quoteThreshold")
		c["twoQuoteLimit"] = int64(math.Round(v))
		if !s.get(w, r, "PUT", "/api/v1/purchasing/settings", c, nil) {
			return
		}
		httpx.JSON(w, 200, map[string]int64{"quoteThreshold": int64(math.Round(v))})
	})
	s.handle("PUT /api/v1/old/procurement-policy/ceiling", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		var c map[string]any
		if !s.get(w, r, "GET", "/api/v1/purchasing/settings", nil, &c) {
			return
		}
		v, _ := num(readBody(r), "ceilingPct")
		c["pctOverStandard"] = int(math.Round(v))
		if !s.get(w, r, "PUT", "/api/v1/purchasing/settings", c, nil) {
			return
		}
		httpx.JSON(w, 200, map[string]int{"ceilingPct": int(math.Round(v))})
	})
	s.handle("GET /api/v1/old/procurement-standards", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		var st []struct {
			ProductID string  `json:"productId"`
			Product   string  `json:"product"`
			Price     *int64  `json:"price"`
			Manual    bool    `json:"manual"`
			Last      *int64  `json:"last"`
			Note      *string `json:"note"`
		}
		if !s.getList(w, r, "/api/v1/purchasing/standards", &st) {
			return
		}
		var pct int
		if err := s.DB.QueryRowContext(r.Context(), `SELECT pct_over_standard FROM purchasing_config WHERE id = 1`).Scan(&pct); err != nil {
			httpx.Fail(w, err)
			return
		}
		out := []map[string]any{}
		for _, x := range st {
			if x.Price == nil {
				continue
			}
			src := "AUTO"
			if x.Manual {
				src = "MANUAL"
			}
			out = append(out, map[string]any{"key": x.ProductID, "product": x.Product, "price": *x.Price, "source": src, "setBy": nil, "updatedAt": nil, "market": x.Last})
		}
		httpx.JSON(w, 200, map[string]any{"standards": out, "suggestions": []any{}, "ceilingPct": pct})
	})
	s.handle("PUT /api/v1/old/procurement-standards", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		p, ok := num(in, "price")
		if !ok {
			httpx.Error(w, 400, "اكتب السعر")
			return
		}
		pr := int64(math.Round(p))
		if !s.get(w, r, "PUT", "/api/v1/purchasing/standards/"+url.PathEscape(str(in, "product")), map[string]any{"price": pr, "note": "من لوحة الرقابة القديمة"}, nil) {
			return
		}
		httpx.JSON(w, 200, map[string]bool{"ok": true})
	})
	s.handle("GET /api/v1/old/procurement/alerts", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		var as []struct {
			ID            string     `json:"id"`
			Kind          string     `json:"kind"`
			Request       *string    `json:"request"`
			Item          *string    `json:"item"`
			Buyer         string     `json:"buyer"`
			Supplier      string     `json:"supplier"`
			Expected      *int64     `json:"expected"`
			Actual        *int64     `json:"actual"`
			Diff          int64      `json:"diff"`
			Justification *string    `json:"justification"`
			JustifiedAt   *time.Time `json:"justifiedAt"`
			CreatedAt     time.Time  `json:"createdAt"`
		}
		if !s.getList(w, r, s.pick(r, "/api/v1/purchasing/alerts", "/api/v1/purchasing/my-alerts"), &as) {
			return
		}
		out := []map[string]any{}
		for _, a := range as {
			var act, exp int64
			if a.Actual != nil {
				act = *a.Actual
			}
			if a.Expected != nil {
				exp = *a.Expected
			}
			k := procAlertKind[a.Kind]
			if k == "" {
				k = "PRICIER"
			}
			out = append(out, map[string]any{"id": a.ID, "kind": k, "code": sval(a.Request), "product": sval(a.Item), "supplier": a.Supplier, "unitPrice": act, "quantity": 1,
				"refSupplier": nil, "refPrice": exp, "loss": a.Diff, "buyer": a.Buyer, "createdAt": a.CreatedAt, "reviewedAt": a.JustifiedAt, "reviewNote": a.Justification})
		}
		httpx.JSON(w, 200, out)
	})
	// القديم: المراقب يكتب ملاحظة على التنبيه. v2: المشتري يبرر تنبيهه — نفس المكان بالشاشة.
	s.handle("PUT /api/v1/old/procurement-alerts/{id}", ActRelay, func(w http.ResponseWriter, r *http.Request) {
		if !s.get(w, r, "POST", "/api/v1/purchasing/alerts/"+url.PathEscape(r.PathValue("id"))+"/justify", map[string]any{"justification": str(readBody(r), "note")}, nil) {
			return
		}
		httpx.JSON(w, 200, map[string]bool{"ok": true})
	})
}
