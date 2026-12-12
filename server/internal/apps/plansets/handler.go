package plansets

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

	// ── الشوف والطباعة ──
	rt.Handle("GET /api/v1/plansets", ActView, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.List(r.Context(), r.URL.Query().Get("archived") == "1", r.URL.Query().Get("q"))
		reply(w, err, 200, map[string]any{"list": v, "catalog": Catalog})
	})
	rt.Handle("GET /api/v1/plansets/{id}", ActView, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Get(r.Context(), r.PathValue("id"))
		reply(w, err, 200, v)
	})
	rt.Handle("GET /api/v1/plansets/files/{id}", ActView, func(w http.ResponseWriter, r *http.Request) {
		id, err := s.FileFor(r.Context(), r.PathValue("id"))
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		s.Files.Serve(w, r, id, "plansets")
	})

	// ── الإدارة ──
	rt.Handle("GET /api/v1/plansets-options", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Options(r.Context())
		reply(w, err, 200, v)
	})
	rt.Handle("POST /api/v1/plansets", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in SetIn
		if decode(w, r, &in) {
			id, err := s.Create(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("PUT /api/v1/plansets/{id}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in SetIn
		if decode(w, r, &in) {
			reply(w, s.Update(r.Context(), actor(r), r.PathValue("id"), in), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/plansets/{id}/archive", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.Archive(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/plansets/{id}/files", ActManage, func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 21<<20)
		f, hdr, err := r.FormFile("file")
		if err != nil {
			httpx.Error(w, 400, "الملف ناقص (file)")
			return
		}
		defer f.Close()
		id, err := s.Upload(r.Context(), actor(r), FileIn{SetID: r.PathValue("id"), Type: r.FormValue("type"), Title: r.FormValue("title"), Scale: r.FormValue("scale"), Name: hdr.Filename, Body: f})
		reply(w, err, 201, map[string]string{"id": id})
	})
	rt.Handle("POST /api/v1/plansets/files/{id}/remove", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.Remove(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
}
