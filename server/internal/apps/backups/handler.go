package backups

import (
	"net/http"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

func Mount(rt *core.Router, s *Service) {
	rt.Handle("GET /api/v1/owner/backups", ActView, func(w http.ResponseWriter, r *http.Request) {
		o, err := s.Overview(r.Context())
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, o)
	})
}
