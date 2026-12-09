package ear

import (
	"net/http"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

func Mount(rt *core.Router, s *Service) {
	actor := func(r *http.Request) core.Actor { return core.ActorFrom(r.Context()) }
	reply := func(w http.ResponseWriter, err error, v any) {
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, v)
	}
	ok := map[string]bool{"ok": true}
	rt.Handle("GET /api/v1/ear", ActManage, func(w http.ResponseWriter, r *http.Request) {
		l, err := s.List(r.Context(), r.URL.Query().Get("q"), r.URL.Query().Get("source"))
		reply(w, err, l)
	})
	rt.Handle("POST /api/v1/ear/terms", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in LearnIn
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		reply(w, s.Learn(r.Context(), actor(r), in), ok)
	})
	for _, k := range []string{"term", "fix"} {
		rt.Handle("POST /api/v1/ear/"+k+"s/stop", ActManage, func(w http.ResponseWriter, r *http.Request) {
			var in StopIn
			if err := httpx.Decode(r, &in); err != nil {
				httpx.Error(w, 400, err.Error())
				return
			}
			reply(w, s.Stop(r.Context(), actor(r), k, in), ok)
		})
	}
	rt.Handle("POST /api/v1/ear/harvest", ActManage, func(w http.ResponseWriter, r *http.Request) {
		n, err := s.Harvest(r.Context(), actor(r))
		reply(w, err, map[string]int{"added": n})
	})
}
