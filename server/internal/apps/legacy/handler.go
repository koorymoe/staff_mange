package legacy

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

// Mount المسارات (MIGRATION-CSV ٧.١) — كلها legacy.import (المالك بس؛ غيره 404 من الراوتر).
func Mount(rt *core.Router, s *Service) {
	actor := func(r *http.Request) core.Actor { return core.ActorFrom(r.Context()) }
	reply := func(w http.ResponseWriter, err error, status int, v any) {
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, status, v)
	}
	rt.Handle("GET /api/v1/legacy/spec", ActImport, func(w http.ResponseWriter, r *http.Request) {
		reply(w, nil, 200, map[string]any{"list": SpecList(), "todoTitles": TodoAr})
	})
	rt.Handle("POST /api/v1/legacy/check", ActImport, func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, MaxUpload)
		ct, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || !strings.HasPrefix(ct, "multipart/") || params["boundary"] == "" {
			httpx.Error(w, 400, "ارفع الملفات (ZIP أو CSV) بفورم الرفع")
			return
		}
		mr, err := r.MultipartReader()
		if err != nil {
			httpx.Error(w, 400, "ارفع الملفات (ZIP أو CSV) بفورم الرفع")
			return
		}
		var ins []Incoming
		var ups []upload
		for {
			part, err := mr.NextPart()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				httpx.Error(w, 400, "الرفع انقطع — جرب مرة ثانية")
				return
			}
			if part.FormName() != "files" || part.FileName() == "" {
				part.Close()
				continue
			}
			u, err := s.store(Incoming{Name: part.FileName(), Body: part})
			part.Close()
			if err != nil {
				httpx.Fail(w, err)
				return
			}
			ups = append(ups, u)
		}
		if len(ups) == 0 {
			httpx.Error(w, 400, "اختار ملف ZIP «كل البيانات» أو ملفات CSV")
			return
		}
		rep, err := s.CheckStored(r.Context(), actor(r), ups)
		reply(w, err, 201, rep)
		_ = ins
	})
	rt.Handle("GET /api/v1/legacy/batches", ActImport, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Batches(r.Context())
		reply(w, err, 200, map[string]any{"list": v})
	})
	rt.Handle("GET /api/v1/legacy/batches/{id}", ActImport, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Report(r.Context(), r.PathValue("id"))
		reply(w, err, 200, v)
	})
	rt.Handle("GET /api/v1/legacy/batches/{id}/issues.csv", ActImport, func(w http.ResponseWriter, r *http.Request) {
		var buf strings.Builder
		if err := s.IssuesCSV(r.Context(), r.PathValue("id"), &buf); err != nil {
			httpx.Fail(w, err)
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="legacy-issues.csv"`)
		w.Header().Set("Cache-Control", "private, no-store")
		io.WriteString(w, buf.String())
	})
	rt.Handle("POST /api/v1/legacy/batches/{id}/apply", ActImport, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Apply(r.Context(), actor(r), r.PathValue("id"))
		reply(w, err, 200, v)
	})
	rt.Handle("GET /api/v1/legacy/reconcile", ActImport, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Reconcile(r.Context())
		reply(w, err, 200, v)
	})
	rt.Handle("GET /api/v1/legacy/records", ActImport, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		v, err := s.Records(r.Context(), q.Get("entity"), q.Get("customer"), q.Get("account"), q.Get("q"))
		reply(w, err, 200, map[string]any{"list": v})
	})
	rt.Handle("GET /api/v1/legacy/find", ActImport, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Find(r.Context(), r.URL.Query().Get("q"))
		reply(w, err, 200, map[string]any{"list": v})
	})
}
