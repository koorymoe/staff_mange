package devplans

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

	// ── مدير الوحدة ──
	rt.Handle("GET /api/v1/devplans/units", ActWrite, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Units(r.Context(), core.ScopeOf(r), r.URL.Query().Get("month"))
		reply(w, err, 200, map[string]any{"list": v})
	})
	rt.Handle("POST /api/v1/devplans", ActWrite, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			UnitID string `json:"unitId"`
			Month  string `json:"month"`
		}
		if decode(w, r, &in) {
			id, err := s.Open(r.Context(), actor(r), core.ScopeOf(r), in.UnitID, in.Month)
			reply(w, err, 200, map[string]string{"id": id})
		}
	})
	rt.Handle("GET /api/v1/devplans/{id}", ActWrite, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Get(r.Context(), core.ScopeOf(r), r.PathValue("id"))
		reply(w, err, 200, v)
	})
	rt.Handle("PUT /api/v1/devplans/{id}/diagnosis", ActWrite, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Text string `json:"text"`
		}
		if decode(w, r, &in) {
			reply(w, s.Diagnosis(r.Context(), actor(r), core.ScopeOf(r), r.PathValue("id"), in.Text), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/devplans/{id}/items", ActWrite, func(w http.ResponseWriter, r *http.Request) {
		var in ItemIn
		if decode(w, r, &in) {
			reply(w, s.AddItem(r.Context(), actor(r), core.ScopeOf(r), r.PathValue("id"), in), 201, ok)
		}
	})
	rt.Handle("POST /api/v1/devplans/items/{id}/remove", ActWrite, func(w http.ResponseWriter, r *http.Request) {
		reply(w, s.RemoveItem(r.Context(), actor(r), core.ScopeOf(r), r.PathValue("id")), 200, ok)
	})
	rt.Handle("POST /api/v1/devplans/items/{id}/progress", ActWrite, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Progress int `json:"progress"`
		}
		if decode(w, r, &in) {
			reply(w, s.Progress(r.Context(), actor(r), core.ScopeOf(r), r.PathValue("id"), in.Progress), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/devplans/{id}/submit", ActWrite, func(w http.ResponseWriter, r *http.Request) {
		reply(w, s.Submit(r.Context(), actor(r), core.ScopeOf(r), r.PathValue("id")), 200, ok)
	})
	rt.Handle("GET /api/v1/devplans/staff", ActWrite, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Staff(r.Context(), core.ScopeOf(r))
		reply(w, err, 200, map[string]any{"list": v})
	})

	// ── مدير الإدارة ──
	rt.Handle("GET /api/v1/devplans-review", ActReview, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.ForReview(r.Context(), actor(r), core.ScopeOf(r))
		reply(w, err, 200, map[string]any{"list": v})
	})
	rt.Handle("POST /api/v1/devplans-review/{id}", ActReview, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Approve bool   `json:"approve"`
			Note    string `json:"note"`
		}
		if decode(w, r, &in) {
			reply(w, s.Review(r.Context(), actor(r), core.ScopeOf(r), r.PathValue("id"), in.Approve, in.Note), 200, ok)
		}
	})
}
