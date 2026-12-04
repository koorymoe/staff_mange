package contracts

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

	rt.Handle("GET /api/v1/contracts", ActView, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.List(r.Context(), r.URL.Query().Get("q"), r.URL.Query().Get("stopped") == "1")
		reply(w, err, 200, list)
	})
	rt.Handle("GET /api/v1/contracts/{id}", ActView, func(w http.ResponseWriter, r *http.Request) {
		c, err := s.Get(r.Context(), r.PathValue("id"))
		reply(w, err, 200, c)
	})
	rt.Handle("GET /api/v1/contracts-options", ActManage, func(w http.ResponseWriter, r *http.Request) {
		o, err := s.Options(r.Context())
		reply(w, err, 200, o)
	})
	rt.Handle("GET /api/v1/contracts-customers", ActManage, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.FindCustomer(r.Context(), r.URL.Query().Get("q"))
		reply(w, err, 200, list)
	})
	rt.Handle("POST /api/v1/contracts", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in In
		if decode(w, r, &in) {
			id, err := s.Create(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("PUT /api/v1/contracts/{id}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in In
		if decode(w, r, &in) {
			reply(w, s.Update(r.Context(), actor(r), r.PathValue("id"), in), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/contracts/{id}/stop", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.Stop(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/contracts/{id}/resume", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			NextVisit string `json:"nextVisit"`
		}
		if decode(w, r, &in) {
			reply(w, s.Resume(r.Context(), actor(r), r.PathValue("id"), in.NextVisit), 200, ok)
		}
	})
}
