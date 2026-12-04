package media

import (
	"net/http"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

func Mount(rt *core.Router, s *Service) {
	rt.Handle("GET /api/v1/media/briefs", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.List(r.Context())
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, map[string]any{"list": v})
	})
	rt.Handle("POST /api/v1/media/briefs/{id}/step", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in StepIn
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		if err := s.Step(r.Context(), core.ActorFrom(r.Context()), r.PathValue("id"), in); err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, map[string]bool{"ok": true})
	})
}
