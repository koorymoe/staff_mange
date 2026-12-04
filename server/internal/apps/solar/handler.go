package solar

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

	// ── المسجّل (١) ──
	rt.Handle("GET /api/v1/me/solar/appliances", ActInquiry, func(w http.ResponseWriter, r *http.Request) {
		st, err := s.Settings(r.Context())
		names := []string{}
		for _, a := range st.Appliances {
			names = append(names, a.Name)
		}
		reply(w, err, 200, list(names)) // الأسماء بس — الأرقام بالإعدادات
	})
	rt.Handle("POST /api/v1/me/solar/estimate", ActInquiry, func(w http.ResponseWriter, r *http.Request) {
		var in Intake
		if decode(w, r, &in) {
			e, err := s.Preview(r.Context(), in)
			reply(w, err, 200, e)
		}
	})
	rt.Handle("POST /api/v1/me/solar/inquiries", ActInquiry, func(w http.ResponseWriter, r *http.Request) {
		var in InquiryIn
		if decode(w, r, &in) {
			id, err := s.Create(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("GET /api/v1/me/solar/inquiries", ActInquiry, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Mine(r.Context(), actor(r))
		reply(w, err, 200, list(v))
	})

	// ── التقني (٢) ──
	rt.Handle("GET /api/v1/solar/inquiries", ActTech, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.All(r.Context())
		reply(w, err, 200, list(v))
	})
	rt.Handle("POST /api/v1/solar/inquiries/{id}/claim", ActTech, func(w http.ResponseWriter, r *http.Request) {
		reply(w, s.Claim(r.Context(), actor(r), r.PathValue("id")), 200, ok)
	})
	rt.Handle("POST /api/v1/solar/inquiries/{id}/contact", ActTech, func(w http.ResponseWriter, r *http.Request) {
		var in TechIn
		if decode(w, r, &in) {
			reply(w, s.TechContact(r.Context(), actor(r), r.PathValue("id"), in), 200, ok)
		}
	})

	// ── أبو الجودة (٣) ──
	rt.Handle("GET /api/v1/solar/verify", ActVerify, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.All(r.Context())
		reply(w, err, 200, list(v))
	})
	rt.Handle("POST /api/v1/solar/inquiries/{id}/verify", ActVerify, func(w http.ResponseWriter, r *http.Request) {
		var in VerifyIn
		if decode(w, r, &in) {
			reply(w, s.Verify(r.Context(), actor(r), r.PathValue("id"), in), 200, ok)
		}
	})

	// ── الإعدادات (٤) ──
	rt.Handle("GET /api/v1/solar/settings", ActSettings, func(w http.ResponseWriter, r *http.Request) {
		st, err := s.Settings(r.Context())
		reply(w, err, 200, st)
	})
	rt.Handle("PUT /api/v1/solar/settings", ActSettings, func(w http.ResponseWriter, r *http.Request) {
		var in Settings
		if decode(w, r, &in) {
			reply(w, s.SetSettings(r.Context(), actor(r), in), 200, ok)
		}
	})
}
