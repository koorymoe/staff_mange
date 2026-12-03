package bookings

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
	ok := map[string]bool{"ok": true}
	type reasonIn struct {
		Reason string `json:"reason"`
	}

	// ── القراءة ──
	rt.Handle("GET /api/v1/bookings", ActView, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		off, _ := strconv.Atoi(q.Get("offset"))
		list, err := s.List(r.Context(), Filter{Status: q.Get("status"), Q: q.Get("q"), Offset: off})
		reply(w, err, 200, list)
	})
	rt.Handle("GET /api/v1/bookings/{id}", ActView, func(w http.ResponseWriter, r *http.Request) {
		b, err := s.Get(r.Context(), r.PathValue("id"))
		reply(w, err, 200, b)
	})

	// ── التسجيل والبنود (٢) ──
	rt.Handle("POST /api/v1/bookings", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in In
		if decode(w, r, &in) {
			c, err := s.Create(r.Context(), actor(r), in)
			status := 201
			if c.Existing {
				status = 200
			}
			reply(w, err, status, c)
		}
	})
	rt.Handle("POST /api/v1/bookings/{id}/lines", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in ServiceLines
		if decode(w, r, &in) {
			reply(w, s.AddLines(r.Context(), actor(r), r.PathValue("id"), in), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/bookings/lines/{id}/remove", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.RemoveLine(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/bookings/{id}/return", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Of string `json:"of"` // فاضي = مو رجعة
		}
		if decode(w, r, &in) {
			reply(w, s.DecideReturn(r.Context(), actor(r), r.PathValue("id"), in.Of), 200, ok)
		}
	})

	// ── الحالة (١.٦، ٦) ──
	rt.Handle("POST /api/v1/bookings/{id}/wait", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.Wait(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/bookings/{id}/replied", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Note string `json:"note"`
		}
		if decode(w, r, &in) {
			reply(w, s.Replied(r.Context(), actor(r), r.PathValue("id"), in.Note), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/bookings/{id}/cancel", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.Cancel(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/bookings/{id}/duplicate", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Original string `json:"original"`
			Reason   string `json:"reason"`
		}
		if decode(w, r, &in) {
			id, err := s.RequestDuplicate(r.Context(), actor(r), r.PathValue("id"), in.Original, in.Reason)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})

	// ── التنسيق (٣) ──
	rt.Handle("GET /api/v1/bookings/crew-options", ActCoordinate, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.CrewOptions(r.Context(), r.URL.Query().Get("date"), r.URL.Query().Get("shift"))
		reply(w, err, 200, list)
	})
	rt.Handle("POST /api/v1/bookings/{id}/confirm", ActCoordinate, func(w http.ResponseWriter, r *http.Request) {
		var in ConfirmIn
		if decode(w, r, &in) {
			reply(w, s.Confirm(r.Context(), actor(r), r.PathValue("id"), in), 200, ok)
		}
	})
	rt.Handle("PUT /api/v1/bookings/{id}/crew", ActCoordinate, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Crew
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.ChangeCrew(r.Context(), actor(r), r.PathValue("id"), in.Crew, in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/bookings/{id}/postpone", ActCoordinate, func(w http.ResponseWriter, r *http.Request) {
		var in PostponeIn
		if decode(w, r, &in) {
			res, err := s.Postpone(r.Context(), actor(r), r.PathValue("id"), in)
			reply(w, err, 200, map[string]string{"result": res})
		}
	})
}
