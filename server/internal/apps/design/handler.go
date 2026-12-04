package design

import (
	"io"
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
	serve := func(w http.ResponseWriter, r *http.Request, all bool) {
		id, err := s.FileFor(r.Context(), actor(r), r.PathValue("id"), all)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		s.Files.Serve(w, r, id, "design")
	}

	// ── المسؤول: الصيتات والتكليف ──
	rt.Handle("GET /api/v1/design/sets", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Sets(r.Context(), r.URL.Query().Get("archived") == "1")
		reply(w, err, 200, list(v))
	})
	rt.Handle("GET /api/v1/design/options", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Options(r.Context())
		reply(w, err, 200, v)
	})
	rt.Handle("POST /api/v1/design/sets", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in SetIn
		if decode(w, r, &in) {
			id, err := s.CreateSet(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("GET /api/v1/design/sets/{id}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Set(r.Context(), r.PathValue("id"))
		reply(w, err, 200, v)
	})
	rt.Handle("POST /api/v1/design/sets/{id}/disciplines", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Code string `json:"code"`
		}
		if decode(w, r, &in) {
			reply(w, s.AddDiscipline(r.Context(), actor(r), r.PathValue("id"), in.Code), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/design/sets/{id}/archive", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.Archive(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/design/sections/{id}/assign", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in AssignIn
		if decode(w, r, &in) {
			reply(w, s.Assign(r.Context(), actor(r), r.PathValue("id"), in), 200, ok)
		}
	})
	rt.Handle("GET /api/v1/design/files/{id}", ActManage, func(w http.ResponseWriter, r *http.Request) { serve(w, r, true) })

	// ── رئيس التصميم: المراجعة ──
	rt.Handle("GET /api/v1/design/review", ActReview, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.ForReview(r.Context())
		reply(w, err, 200, list(v))
	})
	rt.Handle("POST /api/v1/design/review/{id}", ActReview, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Decision string `json:"decision"`
			Note     string `json:"note"`
		}
		if decode(w, r, &in) {
			reply(w, s.Review(r.Context(), actor(r), r.PathValue("id"), in.Decision, in.Note), 200, ok)
		}
	})
	rt.Handle("GET /api/v1/design/review/files/{id}", ActReview, func(w http.ResponseWriter, r *http.Request) { serve(w, r, true) })

	// ── المصمم: تخصصاته ──
	rt.Handle("GET /api/v1/me/designs", ActWork, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Mine(r.Context(), actor(r))
		reply(w, err, 200, map[string]any{"list": v, "disciplines": Disciplines})
	})
	rt.Handle("POST /api/v1/me/designs/{id}/link", ActWork, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Title string `json:"title"`
			URL   string `json:"url"`
		}
		if decode(w, r, &in) {
			id, err := s.AddLink(r.Context(), actor(r), r.PathValue("id"), in.Title, in.URL)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("POST /api/v1/me/designs/{id}/file", ActWork, func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 21<<20)
		f, hdr, err := r.FormFile("file")
		if err != nil {
			httpx.Error(w, 400, "الملف ناقص (file)")
			return
		}
		defer f.Close()
		var body io.Reader = f
		id, err := s.Upload(r.Context(), actor(r), r.PathValue("id"), r.FormValue("title"), hdr.Filename, body)
		reply(w, err, 201, map[string]string{"id": id})
	})
	rt.Handle("POST /api/v1/me/designs/files/{id}/remove", ActWork, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.RemoveFile(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/me/designs/{id}/submit", ActWork, func(w http.ResponseWriter, r *http.Request) {
		reply(w, s.Submit(r.Context(), actor(r), r.PathValue("id")), 200, ok)
	})
	rt.Handle("GET /api/v1/me/designs/files/{id}", ActWork, func(w http.ResponseWriter, r *http.Request) { serve(w, r, false) })
}
