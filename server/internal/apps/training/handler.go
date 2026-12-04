package training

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
	list := func(v any) map[string]any { return map[string]any{"list": v} }

	rt.Handle("GET /api/v1/training/needs", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.List(r.Context(), actor(r), r.URL.Query().Get("done") == "1")
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/training/staff", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Staff(r.Context())
		reply(w, err, 200, list(v))
	})
	rt.Handle("POST /api/v1/training/needs", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in ManualIn
		if decode(w, r, &in) {
			id, err := s.Suggest(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("POST /api/v1/training/needs/{id}/start", ActManage, func(w http.ResponseWriter, r *http.Request) {
		reply(w, s.Start(r.Context(), actor(r), r.PathValue("id")), 200, ok)
	})
	rt.Handle("POST /api/v1/training/needs/{id}/report", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Text  string `json:"text"`
			Score int    `json:"score"`
		}
		if decode(w, r, &in) {
			reply(w, s.Report(r.Context(), actor(r), r.PathValue("id"), in.Text, in.Score), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/training/needs/{id}/dismiss", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Note string `json:"note"`
		}
		if decode(w, r, &in) {
			reply(w, s.Dismiss(r.Context(), actor(r), r.PathValue("id"), in.Note), 200, ok)
		}
	})
	rt.Handle("GET /api/v1/training/skills/{account}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Skills(r.Context(), r.PathValue("account"))
		reply(w, err, 200, list(v))
	})
	rt.Handle("PUT /api/v1/training/skills/{account}/{skill}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			CanPerform bool   `json:"canPerform"`
			Note       string `json:"note"`
		}
		if decode(w, r, &in) {
			reply(w, s.SetSkill(r.Context(), actor(r), r.PathValue("account"), r.PathValue("skill"), in.CanPerform, in.Note), 200, ok)
		}
	})
	rt.Handle("GET /api/v1/me/skills", ActMine, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Skills(r.Context(), actor(r).ID)
		for i := range v {
			v[i].Note = nil // ملاحظة وحدة التدريب تبقى عندهم (مثل سبب الحاجة)
		}
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/me/training", ActMine, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Mine(r.Context(), actor(r))
		reply(w, err, 200, list(v))
	})
}
