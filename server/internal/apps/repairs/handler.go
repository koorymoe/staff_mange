package repairs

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
	rt.Handle("GET /api/v1/repairs", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.List(r.Context(), r.URL.Query().Get("q"))
		reply(w, err, 200, map[string]any{"list": v})
	})
	rt.Handle("GET /api/v1/repairs/customers", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Customers(r.Context(), r.URL.Query().Get("q"))
		reply(w, err, 200, map[string]any{"list": v})
	})
	rt.Handle("POST /api/v1/repairs", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in In
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		id, code, err := s.Create(r.Context(), core.ActorFrom(r.Context()), in)
		reply(w, err, 201, map[string]string{"id": id, "code": code})
	})
	rt.Handle("POST /api/v1/repairs/{id}/step", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in StepIn
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		reply(w, s.Step(r.Context(), core.ActorFrom(r.Context()), r.PathValue("id"), in), 200, map[string]bool{"ok": true})
	})
}
