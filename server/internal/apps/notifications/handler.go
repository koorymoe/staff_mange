package notifications

import (
	"net/http"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

func Mount(rt *core.Router, s *Service) {
	rt.Handle("GET /api/v1/me/notifications", ActInbox, func(w http.ResponseWriter, r *http.Request) {
		list, unread, err := s.Inbox(r.Context(), core.ActorFrom(r.Context()).ID, r.URL.Query().Get("unread") == "1")
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, map[string]any{"list": list, "unread": unread})
	})
	rt.Handle("POST /api/v1/me/notifications/read-all", ActRead, func(w http.ResponseWriter, r *http.Request) {
		n, err := s.ReadAll(r.Context(), core.ActorFrom(r.Context()).ID)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, map[string]int64{"marked": n})
	})
	rt.Handle("POST /api/v1/me/notifications/{id}/read", ActRead, func(w http.ResponseWriter, r *http.Request) {
		if err := s.Read(r.Context(), core.ActorFrom(r.Context()).ID, r.PathValue("id")); err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, map[string]bool{"ok": true})
	})
}
