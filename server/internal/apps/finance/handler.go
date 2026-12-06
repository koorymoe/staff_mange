package finance

import (
	"alamani/internal/platform/clock"
	"alamani/internal/platform/xlsx"
	"fmt"
	"net/http"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

func Mount(rt *core.Router, s *Service) {
	actor := func(r *http.Request) core.Actor { return core.ActorFrom(r.Context()) }
	reply := func(w http.ResponseWriter, err error, status int, v any) {
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, status, v)
	}
	decode := func(w http.ResponseWriter, r *http.Request, dst any) bool {
		if err := httpx.Decode(r, dst); err != nil {
			httpx.Error(w, 400, err.Error())
			return false
		}
		return true
	}
	ok := map[string]bool{"ok": true}
	list := func(w http.ResponseWriter, err error, v any) { reply(w, err, 200, map[string]any{"list": v}) }
	type reasonIn struct {
		Reason string `json:"reason"`
	}

	// ── ١ التدقيق اليومي ──
	rt.Handle("GET /api/v1/finance/audits", ActAudit, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		v, err := s.Queue(r.Context(), actor(r), q.Get("list"), q.Get("from"), q.Get("to"))
		list(w, err, v)
	})
	rt.Handle("GET /api/v1/finance/audits/{booking}", ActAudit, func(w http.ResponseWriter, r *http.Request) {
		d, err := s.Detail(r.Context(), actor(r), r.PathValue("booking"))
		reply(w, err, 200, d)
	})
	rt.Handle("GET /api/v1/finance/audits/{booking}/field", ActAudit, func(w http.ResponseWriter, r *http.Request) {
		f, err := s.Field(r.Context(), r.PathValue("booking"))
		reply(w, err, 200, f)
	})
	rt.Handle("GET /api/v1/finance/audits/{booking}/photos/{file}", ActAudit, func(w http.ResponseWriter, r *http.Request) {
		if err := s.FieldPhoto(r.Context(), r.PathValue("booking"), r.PathValue("file")); err != nil {
			httpx.Fail(w, err)
			return
		}
		s.Files.Serve(w, r, r.PathValue("file"), "bookings")
	})
	rt.Handle("PUT /api/v1/finance/audits/{booking}", ActAudit, func(w http.ResponseWriter, r *http.Request) {
		var in AuditIn
		if decode(w, r, &in) {
			reply(w, s.Audit(r.Context(), actor(r), r.PathValue("booking"), in), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/finance/audits/{booking}/approve", ActApprove, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			InvoiceNo string `json:"invoiceNo"`
		}
		if decode(w, r, &in) {
			reply(w, s.Approve(r.Context(), actor(r), r.PathValue("booking"), in.InvoiceNo), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/finance/audits/{booking}/withdraw", ActApprove, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.Withdraw(r.Context(), actor(r), r.PathValue("booking"), in.Reason), 200, ok)
		}
	})
	rt.Handle("GET /api/v1/finance/monitor", ActMonitor, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.MonitorBox(r.Context())
		list(w, err, v)
	})
	// مراجعة الهجوم L39: «فتح» من صندوق البلاغات — تفاصيل الحجز المبلّغ وتقرير الليدر وصوره، قراءة بس
	rt.Handle("GET /api/v1/finance/monitor/{booking}", ActMonitor, func(w http.ResponseWriter, r *http.Request) {
		if err := s.Flagged(r.Context(), r.PathValue("booking")); err != nil {
			httpx.Fail(w, err)
			return
		}
		d, err := s.Detail(r.Context(), actor(r), r.PathValue("booking"))
		reply(w, err, 200, d)
	})
	rt.Handle("GET /api/v1/finance/monitor/{booking}/field", ActMonitor, func(w http.ResponseWriter, r *http.Request) {
		if err := s.Flagged(r.Context(), r.PathValue("booking")); err != nil {
			httpx.Fail(w, err)
			return
		}
		f, err := s.Field(r.Context(), r.PathValue("booking"))
		reply(w, err, 200, f)
	})
	rt.Handle("GET /api/v1/finance/monitor/{booking}/photos/{file}", ActMonitor, func(w http.ResponseWriter, r *http.Request) {
		if err := s.Flagged(r.Context(), r.PathValue("booking")); err != nil {
			httpx.Fail(w, err)
			return
		}
		if err := s.FieldPhoto(r.Context(), r.PathValue("booking"), r.PathValue("file")); err != nil {
			httpx.Fail(w, err)
			return
		}
		s.Files.Serve(w, r, r.PathValue("file"), "bookings")
	})

	// ── ٢ الآجل ──
	rt.Handle("GET /api/v1/finance/credits", ActAudit, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Credits(r.Context(), r.URL.Query().Get("status"))
		list(w, err, v)
	})
	// FINANCE ٢.٢ «شاشة الآجل… + إكسل»
	rt.Handle("GET /api/v1/finance/credits/export", ActAudit, func(w http.ResponseWriter, r *http.Request) {
		st := r.URL.Query().Get("status")
		v, err := s.Credits(r.Context(), st)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		sh := xlsx.Sheet{Name: "الآجل", Header: []string{"الحجز", "الزبون", "الهاتف", "المبلغ", "المدفوع", "الباقي", "العمر (يوم)", "متأخر", "الحالة", "من", "انسدّ"}}
		for _, c := range v {
			late, closed := "", ""
			if c.Overdue {
				late = "نعم"
			}
			if c.ClosedAt != nil {
				closed = clock.Format(clock.Day(*c.ClosedAt))
			}
			sh.Rows = append(sh.Rows, []any{c.Booking, c.Customer, c.Phone, c.Amount, c.Paid, c.Remaining, c.AgeDays, late, c.Status, clock.Format(clock.Day(c.OpenedAt)), closed})
		}
		if st != "paid" && st != "all" {
			st = "open" // نفس اختيار Credits — وما ندخل نص المستخدم بالهيدر
		}
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", `attachment; filename="credits-`+st+`.xlsx"`)
		w.Header().Set("Cache-Control", "no-store")
		if err := xlsx.Write(w, sh); err != nil {
			httpx.Fail(w, err)
		}
	})
	rt.Handle("GET /api/v1/finance/credits/{id}", ActAudit, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.CreditDetail(r.Context(), r.PathValue("id"))
		reply(w, err, 200, v)
	})
	rt.Handle("POST /api/v1/finance/credits/{id}/payments", ActAudit, func(w http.ResponseWriter, r *http.Request) {
		var in PayIn
		if decode(w, r, &in) {
			reply(w, s.Pay(r.Context(), actor(r), r.PathValue("id"), in), 201, ok)
		}
	})
	rt.Handle("POST /api/v1/finance/credit-payments/{id}/cancel", ActAudit, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.CancelPayment(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})

	// ── ٦.١ الإيراد ──
	rt.Handle("GET /api/v1/finance/revenue", ActRevenue, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		v, err := s.Revenue(r.Context(), q.Get("from"), q.Get("to"))
		reply(w, err, 200, v)
	})

	// ── ٣ المصاريف ──
	rt.Handle("GET /api/v1/me/expenses", ActExpenseMine, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Expenses(r.Context(), actor(r).ID, "")
		list(w, err, v)
	})
	rt.Handle("POST /api/v1/me/expenses", ActExpenseMine, func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
		f, hdr, err := r.FormFile("receipt")
		if err != nil {
			httpx.Error(w, 400, "صورة الإيصال إجبارية (receipt)")
			return
		}
		defer f.Close()
		var amount int64
		fmt.Sscan(r.FormValue("amount"), &amount)
		id, code, err := s.SubmitExpense(r.Context(), actor(r), ExpenseIn{TypeID: r.FormValue("typeId"), Amount: amount, Description: r.FormValue("description"), SpentOn: r.FormValue("spentOn")}, hdr.Filename, f)
		reply(w, err, 201, map[string]string{"id": id, "code": code})
	})
	rt.Handle("POST /api/v1/me/expenses/{id}/resubmit", ActExpenseMine, func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
		f, hdr, err := r.FormFile("receipt")
		if err != nil {
			httpx.Error(w, 400, "صورة الإيصال إجبارية (receipt)")
			return
		}
		defer f.Close()
		reply(w, s.Resubmit(r.Context(), actor(r), r.PathValue("id"), r.FormValue("note"), hdr.Filename, f), 200, ok)
	})
	rt.Handle("GET /api/v1/me/expenses/{id}/receipt", ActExpenseMine, func(w http.ResponseWriter, r *http.Request) {
		id, err := s.ReceiptOf(r.Context(), r.PathValue("id"), actor(r).ID)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		s.Files.Serve(w, r, id, "finance")
	})
	rt.Handle("GET /api/v1/finance/expenses", ActAudit, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Expenses(r.Context(), "", r.URL.Query().Get("status"))
		list(w, err, v)
	})
	rt.Handle("GET /api/v1/finance/expenses/{id}/receipt", ActAudit, func(w http.ResponseWriter, r *http.Request) {
		id, err := s.ReceiptOf(r.Context(), r.PathValue("id"), "")
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		s.Files.Serve(w, r, id, "finance")
	})
	rt.Handle("POST /api/v1/finance/expenses/{id}/check", ActAudit, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			OK     bool   `json:"ok"`
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.CheckExpense(r.Context(), actor(r), r.PathValue("id"), in.OK, in.Reason), 200, ok)
		}
	})

	// ── ٤ الدوّار ──
	rt.Handle("GET /api/v1/me/petty", ActPettyHold, func(w http.ResponseWriter, r *http.Request) {
		boxes, err := s.Boxes(r.Context(), actor(r).ID)
		if err != nil || len(boxes) == 0 {
			reply(w, err, 200, map[string]any{"box": nil})
			return
		}
		b, err := s.Box(r.Context(), boxes[0].ID, actor(r).ID)
		reply(w, err, 200, map[string]any{"box": b})
	})
	rt.Handle("POST /api/v1/me/petty/spend", ActPettyHold, func(w http.ResponseWriter, r *http.Request) {
		var in SpendIn
		if decode(w, r, &in) {
			reply(w, s.Spend(r.Context(), actor(r), in), 201, ok)
		}
	})
	rt.Handle("GET /api/v1/finance/petty", ActPetty, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Boxes(r.Context(), "")
		list(w, err, v)
	})
	rt.Handle("GET /api/v1/finance/petty-holders", ActPetty, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Holders(r.Context())
		list(w, err, v)
	})
	rt.Handle("GET /api/v1/finance/petty/{id}", ActPetty, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Box(r.Context(), r.PathValue("id"), "")
		reply(w, err, 200, v)
	})
	rt.Handle("POST /api/v1/finance/petty", ActPetty, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			NameAr   string `json:"nameAr"`
			HolderID string `json:"holderId"`
			Ceiling  int64  `json:"ceiling"`
		}
		if decode(w, r, &in) {
			id, err := s.OpenBox(r.Context(), actor(r), in.NameAr, in.HolderID, in.Ceiling)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("POST /api/v1/finance/petty/{id}/settle", ActPetty, func(w http.ResponseWriter, r *http.Request) {
		var in SettleIn
		if decode(w, r, &in) {
			n, err := s.Settle(r.Context(), actor(r), r.PathValue("id"), in)
			reply(w, err, 200, map[string]int64{"refill": n})
		}
	})
	rt.Handle("POST /api/v1/finance/petty/{id}/topup", ActPetty, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Amount int64  `json:"amount"`
			Note   string `json:"note"`
		}
		if decode(w, r, &in) {
			reply(w, s.Topup(r.Context(), actor(r), r.PathValue("id"), in.Amount, in.Note), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/finance/petty/{id}/close", ActPetty, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.RequestClose(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})

	// ── ٥ السندات ──
	rt.Handle("GET /api/v1/finance/vouchers", ActVoucher, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Vouchers(r.Context(), r.URL.Query().Get("month"))
		reply(w, err, 200, v)
	})
	rt.Handle("POST /api/v1/finance/vouchers", ActVoucher, func(w http.ResponseWriter, r *http.Request) {
		var in VoucherIn
		if decode(w, r, &in) {
			id, code, err := s.IssueVoucher(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]string{"id": id, "code": code})
		}
	})
	rt.Handle("POST /api/v1/finance/vouchers/{id}/cancel", ActVoucher, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.CancelVoucher(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})

	// ── ٦.٣ فحص الأرقام (المالك) ──
	rt.Handle("GET /api/v1/finance/checks", ActChecks, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Checks(r.Context())
		list(w, err, v)
	})

	rt.Handle("GET /api/v1/finance/settings", ActSettings, func(w http.ResponseWriter, r *http.Request) {
		c, err := s.Config(r.Context())
		reply(w, err, 200, c)
	})
	rt.Handle("PUT /api/v1/finance/settings", ActSettings, func(w http.ResponseWriter, r *http.Request) {
		var c Config
		if decode(w, r, &c) {
			reply(w, s.SetConfig(r.Context(), actor(r), c), 200, ok)
		}
	})
}
