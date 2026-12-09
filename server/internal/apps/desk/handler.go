package desk

import (
	"net/http"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

func Mount(rt *core.Router, s *Service) {
	rt.Handle("GET /api/v1/desk/follow", ActFollow, func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, 200, s.Follow(r.Context()))
	})
}
