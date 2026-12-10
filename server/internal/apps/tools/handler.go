package tools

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

	// ── الموظف (لنفسه) ──
	rt.Handle("GET /api/v1/me/tools", ActMine, func(w http.ResponseWriter, r *http.Request) {
		m, err := s.Mine(r.Context(), actor(r).ID)
		reply(w, err, 200, m)
	})
	rt.Handle("POST /api/v1/me/tools/check", ActMine, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Lines []CheckLine `json:"lines"`
		}
		if decode(w, r, &in) {
			n, err := s.Check(r.Context(), actor(r), in.Lines)
			reply(w, err, 200, map[string]int{"shortages": n})
		}
	})
	rt.Handle("PUT /api/v1/me/tools/personal", ActMine, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ToolID string `json:"toolId"`
			Qty    int    `json:"qty"`
		}
		if decode(w, r, &in) {
			reply(w, s.AddPersonal(r.Context(), actor(r), in.ToolID, in.Qty), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/me/tools/requests", ActMine, func(w http.ResponseWriter, r *http.Request) {
		var in RequestIn
		if decode(w, r, &in) {
			id, err := s.RequestTool(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("POST /api/v1/me/tools/custody", ActMine, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ToolID string `json:"toolId"`
			Due    string `json:"due"`
		}
		if decode(w, r, &in) {
			id, err := s.Take(r.Context(), actor(r), in.ToolID, in.Due)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("POST /api/v1/me/tools/custody/{id}/return", ActMine, func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
		f, hdr, err := r.FormFile("photo")
		if err != nil {
			httpx.Error(w, 400, "صورة الأداة ناقصة (photo)")
			return
		}
		defer f.Close()
		reply(w, s.Return(r.Context(), actor(r), r.PathValue("id"), hdr.Filename, f), 200, ok)
	})
	rt.Handle("GET /api/v1/me/tools/custody/{id}/photo", ActMine, func(w http.ResponseWriter, r *http.Request) {
		id, err := s.CustodyPhoto(r.Context(), r.PathValue("id"), actor(r).ID)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		s.Files.Serve(w, r, id, "tools")
	})

	// ── العُدد والمركبات: الأدوات، العدة القياسية، متابعة الجرد والنواقص ──
	rt.Handle("GET /api/v1/tools/kits", ActKits, func(w http.ResponseWriter, r *http.Request) {
		kits, err := s.Kits(r.Context())
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		tools, err := s.Tools(r.Context(), true)
		reply(w, err, 200, map[string]any{"kits": kits, "tools": tools})
	})
	rt.Handle("POST /api/v1/tools/items", ActKits, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Code   string `json:"code"`
			NameAr string `json:"nameAr"`
		}
		if decode(w, r, &in) {
			id, err := s.AddTool(r.Context(), actor(r), in.Code, in.NameAr)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("POST /api/v1/tools/items/{id}/active", ActKits, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Active bool   `json:"active"`
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.SetToolActive(r.Context(), actor(r), r.PathValue("id"), in.Active, in.Reason), 200, ok)
		}
	})
	rt.Handle("PUT /api/v1/tools/kits/{kind}", ActKits, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Lines []KitLine `json:"lines"`
		}
		if decode(w, r, &in) {
			reply(w, s.SetKit(r.Context(), actor(r), r.PathValue("kind"), in.Lines), 200, ok)
		}
	})
	rt.Handle("GET /api/v1/tools/overview", ActKits, func(w http.ResponseWriter, r *http.Request) {
		o, err := s.Overview(r.Context())
		reply(w, err, 200, o)
	})
	rt.Handle("GET /api/v1/tools/shortages", ActKits, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.Shortages(r.Context(), r.URL.Query().Get("status"))
		reply(w, err, 200, list)
	})
	rt.Handle("POST /api/v1/tools/shortages/{id}", ActKits, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Priority string `json:"priority"`
			Note     string `json:"note"`
			Resolve  bool   `json:"resolve"`
		}
		if decode(w, r, &in) {
			reply(w, s.ResolveShortage(r.Context(), actor(r), r.PathValue("id"), in.Priority, in.Note, in.Resolve), 200, ok)
		}
	})

	// ── المخزن: الرصيد، الصرف، تدقيق العهدة ──
	rt.Handle("GET /api/v1/tools/store", ActStore, func(w http.ResponseWriter, r *http.Request) {
		tools, err := s.Tools(r.Context(), false)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		reqs, err := s.Requests(r.Context(), r.URL.Query().Get("status"))
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		cust, err := s.CustodyOpen(r.Context())
		reply(w, err, 200, map[string]any{"tools": tools, "requests": reqs, "custody": cust})
	})
	rt.Handle("POST /api/v1/tools/store/{tool}/receive", ActStore, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Qty    int    `json:"qty"`
			Adjust bool   `json:"adjust"`
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.Receive(r.Context(), actor(r), r.PathValue("tool"), in.Qty, in.Adjust, in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/tools/requests/{id}/dispense", ActStore, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ToPurchase bool `json:"toPurchase"`
		}
		if decode(w, r, &in) {
			reply(w, s.Dispense(r.Context(), actor(r), r.PathValue("id"), in.ToPurchase), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/tools/custody/{id}/verify", ActStore, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			OK     bool   `json:"ok"`
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.Verify(r.Context(), actor(r), r.PathValue("id"), in.OK, in.Reason), 200, ok)
		}
	})
	rt.Handle("GET /api/v1/tools/custody/{id}/photo", ActStore, func(w http.ResponseWriter, r *http.Request) {
		id, err := s.CustodyPhoto(r.Context(), r.PathValue("id"), "")
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		s.Files.Serve(w, r, id, "tools")
	})
}
