package announcements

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

	rt.Handle("GET /api/v1/me/announcements", ActView, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Mine(r.Context(), actor(r))
		reply(w, err, 200, list(v))
	})
	rt.Handle("POST /api/v1/me/announcements/{id}/read", ActView, func(w http.ResponseWriter, r *http.Request) {
		reply(w, s.Read(r.Context(), actor(r), r.PathValue("id")), 200, ok)
	})
	rt.Handle("GET /api/v1/announcements", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.All(r.Context())
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/announcements/units", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Units(r.Context())
		reply(w, err, 200, list(v))
	})
	rt.Handle("POST /api/v1/announcements", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in In
		if decode(w, r, &in) {
			id, err := s.Publish(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("POST /api/v1/announcements/{id}/active", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Active bool   `json:"active"`
			Note   string `json:"note"`
		}
		if decode(w, r, &in) {
			reply(w, s.SetActive(r.Context(), actor(r), r.PathValue("id"), in.Active, in.Note), 200, ok)
		}
	})
	rt.Handle("GET /api/v1/announcements/{id}/readers", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Readers(r.Context(), r.PathValue("id"))
		reply(w, err, 200, list(v))
	})
}
