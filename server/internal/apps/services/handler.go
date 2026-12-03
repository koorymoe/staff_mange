package services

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
	type activeIn struct {
		Active bool   `json:"active"`
		Reason string `json:"reason"`
	}

	// ── الكتالوج (بيانات مرجعية) ──
	rt.Handle("GET /api/v1/services", ActView, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.List(r.Context(), false)
		reply(w, err, 200, list)
	})
	rt.Handle("POST /api/v1/services/quote", ActView, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ServiceID string `json:"serviceId"`
			Lines     []Line `json:"lines"`
		}
		if decode(w, r, &in) {
			qt, err := s.Quote(r.Context(), in.ServiceID, in.Lines)
			reply(w, err, 200, qt)
		}
	})

	// ── الإدارة (١.٢) ──
	rt.Handle("GET /api/v1/services/manage", ActManage, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.List(r.Context(), true)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		opts, err := s.Options(r.Context())
		reply(w, err, 200, map[string]any{"services": list, "options": opts})
	})
	rt.Handle("POST /api/v1/services", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in SvcIn
		if decode(w, r, &in) {
			id, err := s.Create(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("PUT /api/v1/services/{id}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in SvcIn
		if decode(w, r, &in) {
			reply(w, s.Update(r.Context(), actor(r), r.PathValue("id"), in), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/services/{id}/active", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in activeIn
		if decode(w, r, &in) {
			reply(w, s.SetActive(r.Context(), actor(r), "services", r.PathValue("id"), in.Active, in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/services/{id}/items", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in ItemIn
		if decode(w, r, &in) {
			id, err := s.AddItem(r.Context(), actor(r), r.PathValue("id"), in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("PUT /api/v1/services/items/{id}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in ItemIn
		if decode(w, r, &in) {
			reply(w, s.UpdateItem(r.Context(), actor(r), r.PathValue("id"), in), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/services/items/{id}/active", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in activeIn
		if decode(w, r, &in) {
			reply(w, s.SetActive(r.Context(), actor(r), "service_price_items", r.PathValue("id"), in.Active, in.Reason), 200, ok)
		}
	})

	// ── الأسعار (الرئيس والنائب) ──
	rt.Handle("GET /api/v1/services/items/{id}/prices", ActPrices, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.PriceHistory(r.Context(), r.PathValue("id"))
		reply(w, err, 200, list)
	})
	rt.Handle("POST /api/v1/services/items/{id}/prices", ActPrices, func(w http.ResponseWriter, r *http.Request) {
		var in PriceIn
		if decode(w, r, &in) {
			id, err := s.SetPrice(r.Context(), actor(r), r.PathValue("id"), in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
}
