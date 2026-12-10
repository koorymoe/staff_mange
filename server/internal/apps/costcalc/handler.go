package costcalc

import (
	"net/http"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

func Mount(rt *core.Router, s *Service) {
	actor := func(r *http.Request) core.Actor { return core.ActorFrom(r.Context()) }
	reply := func(w http.ResponseWriter, err error, code int, v any) {
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		httpx.JSON(w, code, v)
	}
	decode := func(w http.ResponseWriter, r *http.Request, dst any) bool {
		if err := httpx.Decode(r, dst); err != nil {
			httpx.Error(w, 400, err.Error())
			return false
		}
		return true
	}
	ok := map[string]bool{"ok": true}

	rt.Handle("GET /api/v1/costcalc/network/items", ActUse, func(w http.ResponseWriter, r *http.Request) {
		l, err := s.Items(r.Context(), false)
		reply(w, err, 200, map[string]any{"list": l})
	})
	rt.Handle("POST /api/v1/costcalc/network/calc", ActUse, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Lines    []NetLine `json:"lines"`
			Discount int64     `json:"discount"`
		}
		if decode(w, r, &in) {
			res, err := s.Network(r.Context(), in.Lines, in.Discount)
			reply(w, err, 200, res)
		}
	})
	rt.Handle("GET /api/v1/costcalc/camera/options", ActUse, func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, 200, map[string]any{"placeTypes": PlaceTypes, "systemTypes": SystemTypes, "note": CamNote})
	})
	rt.Handle("POST /api/v1/costcalc/camera/calc", ActUse, func(w http.ResponseWriter, r *http.Request) {
		var in CamIn
		if decode(w, r, &in) {
			res, err := s.Camera(in)
			reply(w, err, 200, res)
		}
	})

	rt.Handle("GET /api/v1/costcalc/network/prices", ActPrices, func(w http.ResponseWriter, r *http.Request) {
		l, err := s.Items(r.Context(), true)
		reply(w, err, 200, map[string]any{"list": l})
	})
	rt.Handle("POST /api/v1/costcalc/network/prices", ActPrices, func(w http.ResponseWriter, r *http.Request) {
		var in ItemIn
		if decode(w, r, &in) {
			id, err := s.Add(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("PUT /api/v1/costcalc/network/prices/{id}", ActPrices, func(w http.ResponseWriter, r *http.Request) {
		var in ItemIn
		if decode(w, r, &in) {
			reply(w, s.Update(r.Context(), actor(r), r.PathValue("id"), in), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/costcalc/network/prices/{id}/active", ActPrices, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Active bool   `json:"active"`
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.SetActive(r.Context(), actor(r), r.PathValue("id"), in.Active, in.Reason), 200, ok)
		}
	})
}
