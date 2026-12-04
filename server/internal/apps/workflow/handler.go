package workflow

import (
	"net/http"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

func Mount(rt *core.Router, s *Service) {
	mountPaths(rt, s)
	actor := func(r *http.Request) core.Actor { return core.ActorFrom(r.Context()) }
	reply := func(w http.ResponseWriter, err error, status int, v any) {
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, status, v)
	}
	type noteIn struct {
		Decision Decision `json:"decision"`
		Note     string   `json:"note"`
	}

	rt.Handle("GET /api/v1/me/approvals/requests", ActMine, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.Mine(r.Context(), actor(r).ID)
		reply(w, err, 200, list)
	})
	rt.Handle("POST /api/v1/me/approvals/requests/{id}/remind", ActMine, func(w http.ResponseWriter, r *http.Request) {
		if err := s.Remind(r.Context(), core.ActorFrom(r.Context()), r.PathValue("id")); err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, map[string]bool{"ok": true})
	})
	rt.Handle("POST /api/v1/me/approvals/requests/{id}/withdraw", ActMine, func(w http.ResponseWriter, r *http.Request) {
		var in noteIn
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		reply(w, s.Withdraw(r.Context(), actor(r), r.PathValue("id"), in.Note), 200, map[string]bool{"ok": true})
	})
	rt.Handle("GET /api/v1/me/approvals/tasks", ActDecide, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.Tasks(r.Context(), actor(r))
		reply(w, err, 200, list)
	})
	rt.Handle("POST /api/v1/me/approvals/tasks/{id}/decide", ActDecide, func(w http.ResponseWriter, r *http.Request) {
		var in noteIn
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		st, err := s.Decide(r.Context(), actor(r), r.PathValue("id"), in.Decision, in.Note)
		reply(w, err, 200, map[string]string{"status": st})
	})

	rt.Handle("GET /api/v1/workflow/requests", ActMonitor, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.Monitor(r.Context(), core.ScopeOf(r), actor(r).ID, r.URL.Query().Get("status"))
		reply(w, err, 200, list)
	})

	rt.Handle("GET /api/v1/workflow/flows", ActLimits, func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, 200, Flows())
	})
	rt.Handle("GET /api/v1/workflow/limits", ActLimits, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.Limits(r.Context())
		reply(w, err, 200, list)
	})
	rt.Handle("POST /api/v1/workflow/limits", ActLimits, func(w http.ResponseWriter, r *http.Request) {
		var in NewLimit
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		id, err := s.AddLimit(r.Context(), actor(r), in)
		reply(w, err, 201, map[string]string{"id": id})
	})
	rt.Handle("POST /api/v1/workflow/limits/{id}/stop", ActLimits, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Reason string `json:"reason"`
		}
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		reply(w, s.StopLimit(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, map[string]bool{"ok": true})
	})
}
