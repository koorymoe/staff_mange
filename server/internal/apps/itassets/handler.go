package itassets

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
	list := func(v any) map[string]any { return map[string]any{"list": v} }

	rt.Handle("GET /api/v1/it/assets", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.List(r.Context())
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/it/staff", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Staff(r.Context())
		reply(w, err, 200, list(v))
	})
	rt.Handle("POST /api/v1/it/assets", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in In
		if decode(w, r, &in) {
			id, err := s.Create(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("GET /api/v1/it/assets/{id}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Get(r.Context(), r.PathValue("id"))
		reply(w, err, 200, v)
	})
	rt.Handle("PUT /api/v1/it/assets/{id}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			In
			Status string `json:"status"`
		}
		if decode(w, r, &in) {
			reply(w, s.Update(r.Context(), actor(r), r.PathValue("id"), in.In, in.Status), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/it/assets/{id}/retire", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.Retire(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/it/assets/{id}/logs", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Kind string `json:"kind"`
			Note string `json:"note"`
			Cost *int64 `json:"cost"`
		}
		if decode(w, r, &in) {
			reply(w, s.AddLog(r.Context(), actor(r), r.PathValue("id"), in.Kind, in.Note, in.Cost), 201, ok)
		}
	})
	rt.Handle("GET /api/v1/me/devices", ActMine, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Mine(r.Context(), actor(r))
		reply(w, err, 200, list(v))
	})
	rt.Handle("POST /api/v1/me/devices/{id}/fault", ActMine, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Note string `json:"note"`
		}
		if decode(w, r, &in) {
			reply(w, s.ReportFault(r.Context(), actor(r), r.PathValue("id"), in.Note), 200, ok)
		}
	})
}
