package letters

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

	rt.Handle("GET /api/v1/me/letters", ActSend, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Mine(r.Context(), actor(r))
		reply(w, err, 200, map[string]any{"list": v, "addressees": Addressees})
	})
	rt.Handle("POST /api/v1/me/letters", ActSend, func(w http.ResponseWriter, r *http.Request) {
		var in In
		if decode(w, r, &in) {
			id, err := s.Send(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("POST /api/v1/me/letters/{id}/withdraw", ActSend, func(w http.ResponseWriter, r *http.Request) {
		reply(w, s.Withdraw(r.Context(), actor(r), r.PathValue("id")), 200, ok)
	})
	rt.Handle("GET /api/v1/letters", ActDecide, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Inbox(r.Context(), actor(r))
		reply(w, err, 200, map[string]any{"list": v})
	})
	rt.Handle("POST /api/v1/letters/{id}/decide", ActDecide, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Approve bool   `json:"approve"`
			Note    string `json:"note"`
		}
		if decode(w, r, &in) {
			reply(w, s.Decide(r.Context(), actor(r), r.PathValue("id"), in.Approve, in.Note), 200, ok)
		}
	})
}
