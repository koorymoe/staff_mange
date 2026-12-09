package orgdesk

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
	decode := func(w http.ResponseWriter, r *http.Request, dst any) bool {
		if err := httpx.Decode(r, dst); err != nil {
			httpx.Error(w, 400, err.Error())
			return false
		}
		return true
	}
	ok := map[string]bool{"ok": true}

	rt.Handle("GET /api/v1/orgdesk", ActView, func(w http.ResponseWriter, r *http.Request) {
		l, err := s.Desks(r.Context(), core.ScopeOf(r))
		reply(w, err, map[string]any{"list": l})
	})
	rt.Handle("GET /api/v1/orgdesk/units/{id}", ActView, func(w http.ResponseWriter, r *http.Request) {
		d, err := s.Desk(r.Context(), actor(r), core.ScopeOf(r), r.PathValue("id"), r.URL.Query().Get("month"))
		reply(w, err, d)
	})
	rt.Handle("POST /api/v1/orgdesk/issues", ActView, func(w http.ResponseWriter, r *http.Request) {
		sc := core.ScopeOf(r)
		var in IssueIn
		if decode(w, r, &in) {
			id, err := s.AddIssue(r.Context(), actor(r), sc, in)
			reply(w, err, map[string]string{"id": id})
		}
	})
	rt.Handle("POST /api/v1/orgdesk/issues/{id}/comments", ActView, func(w http.ResponseWriter, r *http.Request) {
		sc := core.ScopeOf(r)
		var in struct {
			Text string `json:"text"`
		}
		if decode(w, r, &in) {
			reply(w, s.Comment(r.Context(), actor(r), sc, r.PathValue("id"), in.Text), ok)
		}
	})
	rt.Handle("PUT /api/v1/orgdesk/issues/{id}/solution", ActView, func(w http.ResponseWriter, r *http.Request) {
		sc := core.ScopeOf(r)
		var in struct {
			Plan string `json:"plan"`
		}
		if decode(w, r, &in) {
			reply(w, s.SetSolution(r.Context(), actor(r), sc, r.PathValue("id"), in.Plan), ok)
		}
	})
	rt.Handle("POST /api/v1/orgdesk/issues/{id}/status", ActManage, func(w http.ResponseWriter, r *http.Request) {
		sc := core.ScopeOf(r)
		var in struct {
			Status     string `json:"status"`
			Resolution string `json:"resolution"`
		}
		if decode(w, r, &in) {
			reply(w, s.SetStatus(r.Context(), actor(r), sc, r.PathValue("id"), in.Status, in.Resolution), ok)
		}
	})
	rt.Handle("PUT /api/v1/orgdesk/units/{id}/authority", ActAuthority, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Rows []AuthorityRow `json:"rows"`
		}
		if decode(w, r, &in) {
			reply(w, s.SetAuthority(r.Context(), actor(r), r.PathValue("id"), in.Rows), ok)
		}
	})
}
