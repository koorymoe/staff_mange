package regulations

import (
	"net/http"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

func Mount(rt *core.Router, s *Service) {
	actor := func(r *http.Request) core.Actor { return core.ActorFrom(r.Context()) }
	reply := func(w http.ResponseWriter, err error, v any) {
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, v)
	}
	decode := func(w http.ResponseWriter, r *http.Request, dst any) bool {
		if err := httpx.Decode(r, dst); err != nil {
			httpx.Error(w, 400, err.Error())
			return false
		}
		return true
	}
	ok := map[string]bool{"ok": true}

	rt.Handle("GET /api/v1/me/regulations", ActRead, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Mine(r.Context(), actor(r))
		reply(w, err, v)
	})
	rt.Handle("POST /api/v1/me/regulations/accept", ActRead, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Hash string `json:"hash"`
		}
		if decode(w, r, &in) {
			reply(w, s.Accept(r.Context(), actor(r), in.Hash), ok)
		}
	})
	rt.Handle("GET /api/v1/regulations", ActManage, func(w http.ResponseWriter, r *http.Request) {
		a, h, err := s.All(r.Context())
		reply(w, err, map[string]any{"articles": a, "hash": h})
	})
	rt.Handle("GET /api/v1/regulations/signers", ActManage, func(w http.ResponseWriter, r *http.Request) {
		l, h, err := s.Signers(r.Context())
		reply(w, err, map[string]any{"list": l, "hash": h})
	})
	rt.Handle("POST /api/v1/regulations/clauses", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in ClauseIn
		if decode(w, r, &in) {
			reply(w, s.SaveClause(r.Context(), actor(r), "", in), ok)
		}
	})
	rt.Handle("PUT /api/v1/regulations/clauses/{id}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in ClauseIn
		if decode(w, r, &in) {
			reply(w, s.SaveClause(r.Context(), actor(r), r.PathValue("id"), in), ok)
		}
	})
	rt.Handle("POST /api/v1/regulations/{kind}/{id}/active", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Active bool   `json:"active"`
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.SetActive(r.Context(), actor(r), r.PathValue("kind"), r.PathValue("id"), in.Active, in.Reason), ok)
		}
	})
}
