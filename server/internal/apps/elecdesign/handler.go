package elecdesign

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
	q := func(r *http.Request, k string) string { return r.URL.Query().Get(k) }

	// ── المصمم ──
	rt.Handle("GET /api/v1/elec/designs", ActWork, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.List(r.Context(), actor(r), false, q(r, "archived") == "1", q(r, "status"))
		reply(w, err, 200, map[string]any{"list": v})
	})
	rt.Handle("GET /api/v1/elec/options", ActWork, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Options(r.Context())
		reply(w, err, 200, v)
	})
	rt.Handle("POST /api/v1/elec/designs", ActWork, func(w http.ResponseWriter, r *http.Request) {
		var in DesignIn
		if decode(w, r, &in) {
			id, err := s.Create(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("GET /api/v1/elec/designs/{id}", ActWork, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Get(r.Context(), actor(r), r.PathValue("id"), false)
		reply(w, err, 200, v)
	})
	rt.Handle("PUT /api/v1/elec/designs/{id}", ActWork, func(w http.ResponseWriter, r *http.Request) {
		var in SaveIn
		if decode(w, r, &in) {
			v, err := s.Save(r.Context(), actor(r), r.PathValue("id"), in)
			reply(w, err, 200, v)
		}
	})
	// المعاينة: نفس المحرك بلا حفظ (الواجهة تحسب لحظياً وانت تكتب)
	rt.Handle("POST /api/v1/elec/preview", ActWork, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Inputs    Inputs    `json:"inputs"`
			Overrides Overrides `json:"overrides"`
		}
		if decode(w, r, &in) {
			if err := validate(in.Inputs, in.Overrides); err != nil {
				httpx.Fail(w, err)
				return
			}
			httpx.JSON(w, 200, Compute(in.Inputs, in.Overrides))
		}
	})
	rt.Handle("POST /api/v1/elec/designs/{id}/copilot", ActWork, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Copilot(r.Context(), actor(r), r.PathValue("id"))
		reply(w, err, 200, map[string]any{"list": v})
	})
	rt.Handle("POST /api/v1/elec/suggestions/{id}", ActWork, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Decision string `json:"decision"`
		}
		if decode(w, r, &in) {
			reply(w, s.Decide(r.Context(), actor(r), r.PathValue("id"), in.Decision), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/elec/designs/{id}/submit", ActWork, func(w http.ResponseWriter, r *http.Request) {
		reply(w, s.Submit(r.Context(), actor(r), r.PathValue("id")), 200, ok)
	})
	rt.Handle("POST /api/v1/elec/designs/{id}/archive", ActWork, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.Archive(r.Context(), actor(r), r.PathValue("id"), in.Reason, false), 200, ok)
		}
	})

	// ── رئيس التصميم ──
	rt.Handle("GET /api/v1/elec/review", ActReview, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.List(r.Context(), actor(r), true, q(r, "archived") == "1", q(r, "status"))
		reply(w, err, 200, map[string]any{"list": v})
	})
	rt.Handle("GET /api/v1/elec/review/{id}", ActReview, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Get(r.Context(), actor(r), r.PathValue("id"), true)
		reply(w, err, 200, v)
	})
	rt.Handle("POST /api/v1/elec/review/{id}", ActReview, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Decision string `json:"decision"`
			Note     string `json:"note"`
		}
		if decode(w, r, &in) {
			reply(w, s.Review(r.Context(), actor(r), r.PathValue("id"), in.Decision, in.Note), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/elec/review/{id}/archive", ActReview, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.Archive(r.Context(), actor(r), r.PathValue("id"), in.Reason, true), 200, ok)
		}
	})

	// ── حاسبة الطاقة الشمسية ──
	rt.Handle("GET /api/v1/elec/solar-calc", ActCalc, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.SolarDefaults(r.Context())
		reply(w, err, 200, map[string]any{"defaults": v, "legacy": DefaultSolar()})
	})
	rt.Handle("POST /api/v1/elec/solar-calc", ActCalc, func(w http.ResponseWriter, r *http.Request) {
		var in SolarIn
		if decode(w, r, &in) {
			v, err := s.Solar(r.Context(), in)
			reply(w, err, 200, v)
		}
	})
	rt.Handle("PUT /api/v1/elec/solar-settings", ActSettings, func(w http.ResponseWriter, r *http.Request) {
		var in SolarParams
		if decode(w, r, &in) {
			reply(w, s.SetSolarDefaults(r.Context(), actor(r), in), 200, ok)
		}
	})
}
