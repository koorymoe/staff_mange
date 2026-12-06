package customers

import (
	"net/http"
	"strconv"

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
	type reasonIn struct {
		Reason string `json:"reason"`
	}

	rt.Handle("GET /api/v1/customers", ActView, func(w http.ResponseWriter, r *http.Request) {
		qs := r.URL.Query()
		off, _ := strconv.Atoi(qs.Get("offset"))
		p, err := s.Search(r.Context(), qs.Get("q"), qs.Get("merged") == "1", off)
		reply(w, err, 200, p)
	})
	rt.Handle("GET /api/v1/customers/{id}", ActView, func(w http.ResponseWriter, r *http.Request) {
		d, err := s.Get(r.Context(), r.PathValue("id"))
		reply(w, err, 200, d)
	})
	rt.Handle("POST /api/v1/customers", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in In
		if decode(w, r, &in) {
			c, err := s.Create(r.Context(), actor(r), in)
			reply(w, err, 201, c)
		}
	})
	rt.Handle("PUT /api/v1/customers/{id}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in In
		if decode(w, r, &in) {
			c, err := s.Update(r.Context(), actor(r), r.PathValue("id"), in)
			reply(w, err, 200, c)
		}
	})
	rt.Handle("POST /api/v1/customers/{id}/active", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Active bool   `json:"active"`
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.SetActive(r.Context(), actor(r), r.PathValue("id"), in.Active, in.Reason), 200, map[string]bool{"ok": true})
		}
	})
	rt.Handle("POST /api/v1/customers/{id}/merge", ActMerge, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Into   string `json:"into"`
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			id, err := s.RequestMerge(r.Context(), actor(r), r.PathValue("id"), in.Into, in.Reason)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("POST /api/v1/customers/merges/{id}/undo", ActUnmerge, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.UndoMerge(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, map[string]bool{"ok": true})
		}
	})
	rt.Handle("POST /api/v1/customers/{id}/vip", ActVIP, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Add    bool   `json:"add"`
			Title  string `json:"title"`
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			id, err := s.RequestVIP(r.Context(), actor(r), r.PathValue("id"), in.Add, in.Title, in.Reason)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
}

// MountPicker مراجعة الهجوم C9/C17: بحث زبون ضيق (Pick) تحت فعل فورم الإنشاء نفسه —
// main يسجله لكل فورم (الحجز، العرض، المشروع)، فالفورم يشتغل بلا customers.view.
func MountPicker(rt *core.Router, s *Service, pattern string, act core.Action) {
	rt.Handle(pattern, act, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.Pick(r.Context(), r.URL.Query().Get("q"))
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, 200, map[string]any{"list": list})
	})
}
