package oldui

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"alamani/internal/apps/finance"
	"alamani/internal/platform/httpx"
)

// سندات الصرف والآجل بالقديم ← finance بـv2.
// السند: نفس الرقم التسلسلي، والإلغاء بسبب. فوگ السقف ينتظر موافقة الإدارة (v2) وما ينحسب بالمجموع لحد ما ينصدر.
// الآجل: ينفتح من التدقيق بس (v2 ٢.٢ — ماكو آجل يدوي بلا حجز)، والدفعات من نفس الشاشة.

const cashier = "الكاشير"

type v2Voucher struct {
	ID        string     `json:"id"`
	Code      string     `json:"code"`
	Target    string     `json:"target"`
	For       string     `json:"for"`
	Amount    int64      `json:"amount"`
	Recipient string     `json:"recipient"`
	PaidAt    time.Time  `json:"paidAt"`
	Note      *string    `json:"note"`
	Status    string     `json:"status"`
	Reason    *string    `json:"reason"`
	By        string     `json:"by"`
	IssuedAt  *time.Time `json:"issuedAt"`
}

func voucherOld(v v2Voucher) map[string]any {
	n := 0
	if i := strings.LastIndex(v.Code, "-"); i >= 0 {
		n, _ = strconv.Atoi(v.Code[i+1:])
	}
	kind := strings.ToUpper(v.Target)
	rk := "EMPLOYEE"
	if v.Recipient == cashier {
		rk = "CASHIER"
	}
	purpose := sval(v.Note)
	if v.Status == "pending" {
		purpose = "⏳ بانتظار موافقة الإدارة (فوگ السقف) — " + purpose
	}
	var cancelled any
	if v.Status == "cancelled" {
		cancelled = "ملغي"
	}
	return map[string]any{"id": v.ID, "number": n, "code": v.Code, "targetKind": kind, "targetLabel": v.For, "purpose": purpose, "amount": v.Amount, "paidAt": v.PaidAt,
		"recipientKind": rk, "recipient": v.Recipient, "note": nil, "createdBy": v.By, "cancelledAt": cancelled, "cancelReason": v.Reason, "status": v.Status}
}

type v2Credit struct {
	ID        string     `json:"id"`
	BookingID string     `json:"bookingId"`
	Booking   string     `json:"booking"`
	Customer  string     `json:"customer"`
	Phone     string     `json:"phone"`
	Amount    int64      `json:"amount"`
	Paid      int64      `json:"paid"`
	Status    string     `json:"status"`
	OpenedAt  time.Time  `json:"openedAt"`
	ClosedAt  *time.Time `json:"closedAt"`
	Payments  []struct {
		ID     string    `json:"id"`
		Amount int64     `json:"amount"`
		PaidOn time.Time `json:"paidOn"`
		Note   *string   `json:"note"`
		Status string    `json:"status"`
		By     string    `json:"by"`
	} `json:"payments"`
}

func (s *Service) mountMoney() {
	s.handle("GET /api/v1/old/vouchers", finance.ActVoucher, func(w http.ResponseWriter, r *http.Request) {
		var m struct {
			Month  string      `json:"month"`
			List   []v2Voucher `json:"list"`
			Issued int64       `json:"issued"`
		}
		if !s.get(w, r, "GET", "/api/v1/finance/vouchers?month="+url.QueryEscape(r.URL.Query().Get("month")), nil, &m) {
			return
		}
		items := []map[string]any{}
		var cash, staff int64
		for _, v := range m.List {
			items = append(items, voucherOld(v))
			if v.Status == "issued" {
				if v.Recipient == cashier {
					cash += v.Amount
				} else {
					staff += v.Amount
				}
			}
		}
		httpx.JSON(w, 200, map[string]any{"month": m.Month, "items": items, "total": m.Issued, "toCashier": cash, "toStaff": staff})
	})
	s.handle("POST /api/v1/old/vouchers", finance.ActVoucher, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		kind := strings.ToLower(str(in, "targetKind"))
		body := map[string]any{"target": kind, "externalName": str(in, "externalName")}
		switch kind {
		case "project":
			body["projectCode"] = str(in, "code")
		case "booking":
			body["bookingCode"] = str(in, "code")
		}
		amt, _ := num(in, "amount")
		body["amount"] = int64(amt)
		rec := cashier
		if str(in, "recipientKind") == "EMPLOYEE" {
			if err := s.DB.QueryRowContext(r.Context(), `SELECT display_name FROM accounts WHERE id::text = $1 AND kind = 'staff'`, str(in, "recipientEmployeeId")).Scan(&rec); err != nil {
				httpx.Error(w, 400, "اختار الموظف اللي استلم")
				return
			}
		}
		body["recipient"] = rec
		paid, err := time.Parse(time.RFC3339, str(in, "paidAt"))
		if err != nil {
			httpx.Error(w, 400, "وقت الصرف غلط")
			return
		}
		body["paidAt"] = paid.In(baghdad).Format("2006-01-02T15:04")
		note := strings.TrimSpace(str(in, "purpose"))
		if n := strings.TrimSpace(str(in, "note")); n != "" {
			note = strings.TrimSpace(note + " — " + n)
		}
		body["note"] = note
		var res struct {
			ID   string `json:"id"`
			Code string `json:"code"`
		}
		if !s.get(w, r, "POST", "/api/v1/finance/vouchers", body, &res) {
			return
		}
		n := 0
		if i := strings.LastIndex(res.Code, "-"); i >= 0 {
			n, _ = strconv.Atoi(res.Code[i+1:])
		}
		httpx.JSON(w, 201, map[string]any{"id": res.ID, "number": n, "code": res.Code})
	})
	s.handle("POST /api/v1/old/vouchers/{id}/cancel", finance.ActVoucher, func(w http.ResponseWriter, r *http.Request) {
		s.pass(w, r, "POST", "/api/v1/finance/vouchers/"+url.PathEscape(r.PathValue("id"))+"/cancel", map[string]any{"reason": str(readBody(r), "reason")})
	})

	// ── الآجل ──
	s.handle("GET /api/v1/old/credits", finance.ActAudit, func(w http.ResponseWriter, r *http.Request) {
		st := map[string]string{"open": "open", "settled": "paid", "all": "all"}[r.URL.Query().Get("status")]
		if st == "" {
			st = "open"
		}
		var cs []v2Credit
		if !s.getList(w, r, "/api/v1/finance/credits?status="+st, &cs) {
			return
		}
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		out := []map[string]any{}
		for _, c := range cs {
			if q != "" && !strings.Contains(c.Booking+" "+c.Customer+" "+c.Phone, q) {
				continue
			}
			out = append(out, map[string]any{"id": c.ID, "kind": "BOOKING", "bookingId": c.BookingID, "bookingCode": c.Booking, "projectId": nil, "projectCode": nil,
				"title": "حجز " + c.Booking, "customerName": c.Customer, "phone": c.Phone, "amount": c.Amount, "paid": c.Paid, "note": nil, "dueDate": nil,
				"createdByName": nil, "createdAt": c.OpenedAt, "settledAt": c.ClosedAt, "lastPaidAt": nil})
		}
		httpx.JSON(w, 200, out)
	})
	s.handle("GET /api/v1/old/credits/{id}/payments", finance.ActAudit, func(w http.ResponseWriter, r *http.Request) {
		var c v2Credit
		if !s.get(w, r, "GET", "/api/v1/finance/credits/"+url.PathEscape(r.PathValue("id")), nil, &c) {
			return
		}
		out := []map[string]any{}
		for _, p := range c.Payments {
			if p.Status != "active" {
				continue
			}
			out = append(out, map[string]any{"id": p.ID, "amount": p.Amount, "paidAt": p.PaidOn, "note": p.Note, "byName": p.By})
		}
		httpx.JSON(w, 200, out)
	})
	s.handle("POST /api/v1/old/credits/{id}/payments", finance.ActAudit, func(w http.ResponseWriter, r *http.Request) {
		in := readBody(r)
		amt, _ := num(in, "amount")
		day := str(in, "paidAt")
		if len(day) >= 10 {
			day = day[:10]
		} else {
			day = time.Now().In(baghdad).Format("2006-01-02")
		}
		if !s.get(w, r, "POST", "/api/v1/finance/credits/"+url.PathEscape(r.PathValue("id"))+"/payments", map[string]any{"amount": int64(amt), "paidOn": day, "note": str(in, "note")}, nil) {
			return
		}
		httpx.JSON(w, 200, map[string]bool{"ok": true})
	})
	s.handle("POST /api/v1/old/credits", finance.ActAudit, func(w http.ResponseWriter, r *http.Request) {
		httpx.Error(w, 400, "الآجل ينفتح من تدقيق الحجز (نوع «آجل») — ماكو آجل يدوي بالنظام الجديد")
	})
}
