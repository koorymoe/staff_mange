package employment

import (
	"net/http"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

func Mount(rt *core.Router, s *Service) {
	reply := func(w http.ResponseWriter, err error, status int, v any) {
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, status, v)
	}
	rt.Handle("GET /api/v1/employment", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.List(r.Context())
		reply(w, err, 200, map[string]any{"list": v})
	})
	rt.Handle("GET /api/v1/employment/{account}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.History(r.Context(), r.PathValue("account"))
		reply(w, err, 200, map[string]any{"list": v})
	})
	rt.Handle("POST /api/v1/employment/{account}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in In
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		id, err := s.Add(r.Context(), core.ActorFrom(r.Context()), r.PathValue("account"), in)
		reply(w, err, 201, map[string]string{"id": id})
	})
	rt.Handle("POST /api/v1/employment/contracts/{id}/void", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Reason string `json:"reason"`
		}
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		reply(w, s.Void(r.Context(), core.ActorFrom(r.Context()), r.PathValue("id"), in.Reason), 200, map[string]bool{"ok": true})
	})
}
