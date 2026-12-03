package stock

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
	list := func(w http.ResponseWriter, err error, v any) { reply(w, err, 200, map[string]any{"list": v}) }

	// ── الكتالوج (لعروض الأسعار — بلا رصيد) ──
	rt.Handle("GET /api/v1/stock/catalog", ActCatalog, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Catalog(r.Context(), r.URL.Query().Get("q"))
		list(w, err, v)
	})
	rt.Handle("GET /api/v1/stock/products/{id}/image", ActCatalog, func(w http.ResponseWriter, r *http.Request) {
		id, err := s.ImageOf(r.Context(), r.PathValue("id"))
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		s.Files.Serve(w, r, id, "stock")
	})

	// ── الرصيد والحركات ──
	rt.Handle("GET /api/v1/stock/products", ActView, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		v, err := s.Products(r.Context(), q.Get("all") == "1", q.Get("q"))
		list(w, err, v)
	})
	rt.Handle("GET /api/v1/stock/locations", ActView, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Locations(r.Context(), r.URL.Query().Get("all") == "1")
		list(w, err, v)
	})
	rt.Handle("GET /api/v1/stock/moves", ActView, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		v, err := s.Moves(r.Context(), q.Get("product"), q.Get("location"))
		list(w, err, v)
	})
	rt.Handle("GET /api/v1/stock/people", ActView, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.People(r.Context())
		list(w, err, v)
	})
	rt.Handle("POST /api/v1/stock/moves", ActMove, func(w http.ResponseWriter, r *http.Request) {
		var in MoveIn
		if decode(w, r, &in) {
			reply(w, s.Move(r.Context(), actor(r), core.ScopeOf(r), in), 201, ok)
		}
	})

	// ── الإدارة: المنتجات والمواقع ──
	rt.Handle("POST /api/v1/stock/products", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in ProductIn
		if decode(w, r, &in) {
			id, err := s.SaveProduct(r.Context(), actor(r), "", in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("PUT /api/v1/stock/products/{id}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in ProductIn
		if decode(w, r, &in) {
			_, err := s.SaveProduct(r.Context(), actor(r), r.PathValue("id"), in)
			reply(w, err, 200, ok)
		}
	})
	rt.Handle("POST /api/v1/stock/products/{id}/image", ActManage, func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
		f, hdr, err := r.FormFile("image")
		if err != nil {
			httpx.Error(w, 400, "الصورة ناقصة (image)")
			return
		}
		defer f.Close()
		reply(w, s.SetImage(r.Context(), actor(r), r.PathValue("id"), hdr.Filename, f), 200, ok)
	})
	active := func(table string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var in struct {
				Active bool   `json:"active"`
				Reason string `json:"reason"`
			}
			if decode(w, r, &in) {
				reply(w, s.SetActive(r.Context(), actor(r), table, r.PathValue("id"), in.Active, in.Reason), 200, ok)
			}
		}
	}
	rt.Handle("POST /api/v1/stock/products/{id}/active", ActManage, active("stock_products"))
	rt.Handle("POST /api/v1/stock/locations", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in LocationIn
		if decode(w, r, &in) {
			id, err := s.SaveLocation(r.Context(), actor(r), "", in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("PUT /api/v1/stock/locations/{id}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in LocationIn
		if decode(w, r, &in) {
			_, err := s.SaveLocation(r.Context(), actor(r), r.PathValue("id"), in)
			reply(w, err, 200, ok)
		}
	})
	rt.Handle("POST /api/v1/stock/locations/{id}/active", ActManage, active("stock_locations"))
}
