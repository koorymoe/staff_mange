package finance

import (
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
		d, err := s.Detail(r.Context(), r.PathValue("booking"))
		reply(w, err, 200, d)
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

	// ── ٢ الآجل ──
	rt.Handle("GET /api/v1/finance/credits", ActAudit, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Credits(r.Context(), r.URL.Query().Get("status"))
		list(w, err, v)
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
