package remotehours

import (
	"log"
	"net/http"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
	"alamani/internal/platform/xlsx"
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
	note := func(w http.ResponseWriter, r *http.Request) (string, bool) {
		var in struct {
			Note string `json:"note"`
		}
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, 400, err.Error())
			return "", false
		}
		return in.Note, true
	}
	ok := map[string]bool{"ok": true}

	// ── الموظف (بمنحة مباشرة) ──
	rt.Handle("GET /api/v1/me/remote", ActTrack, func(w http.ResponseWriter, r *http.Request) {
		m, err := s.Mine(r.Context(), actor(r), r.URL.Query().Get("month"))
		reply(w, err, 200, m)
	})
	rt.Handle("POST /api/v1/me/remote/start", ActTrack, func(w http.ResponseWriter, r *http.Request) {
		if n, okIn := note(w, r); okIn {
			reply(w, s.Start(r.Context(), actor(r), n), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/me/remote/stop", ActTrack, func(w http.ResponseWriter, r *http.Request) {
		if n, okIn := note(w, r); okIn {
			reply(w, s.Stop(r.Context(), actor(r), n), 200, ok)
		}
	})

	// ── المالك ──
	rt.Handle("GET /api/v1/remote", ActManage, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.Overview(r.Context(), r.URL.Query().Get("month"))
		reply(w, err, 200, list)
	})
	rt.Handle("GET /api/v1/remote/accounts/{id}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		m, err := s.AccountMonth(r.Context(), r.PathValue("id"), r.URL.Query().Get("month"))
		reply(w, err, 200, m)
	})
	rt.Handle("POST /api/v1/remote/accounts/{id}/plan", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in PlanIn
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		reply(w, s.SetPlan(r.Context(), actor(r), r.PathValue("id"), in), 201, ok)
	})
	rt.Handle("POST /api/v1/remote/sessions/{id}/void", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Reason string `json:"reason"`
		}
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		reply(w, s.Void(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
	})
	rt.Handle("GET /api/v1/remote/config", ActManage, func(w http.ResponseWriter, r *http.Request) {
		c, err := s.Config(r.Context())
		reply(w, err, 200, c)
	})
	rt.Handle("PUT /api/v1/remote/config", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var c Config
		if err := httpx.Decode(r, &c); err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		reply(w, s.SetConfig(r.Context(), actor(r), c), 200, ok)
	})
	rt.Handle("GET /api/v1/remote/export", ActManage, func(w http.ResponseWriter, r *http.Request) {
		month := r.URL.Query().Get("month")
		sheets, err := s.Export(r.Context(), month)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		if month == "" {
			month = monthOf(s.now()).Format("2006-01")
		}
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", `attachment; filename="remote-hours-`+month+`.xlsx"`)
		w.Header().Set("Cache-Control", "private, no-store")
		if err := xlsx.Write(w, sheets...); err != nil {
			log.Printf("remotehours: export: %v", err)
		}
	})
}
