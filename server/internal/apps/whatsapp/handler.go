package whatsapp

import (
	"io"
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
	ok := map[string]bool{"ok": true}

	rt.Handle("GET /api/v1/whatsapp/conversations", ActChats, func(w http.ResponseWriter, r *http.Request) {
		l, err := s.List(r.Context(), actor(r).ID, r.URL.Query().Get("status"), r.URL.Query().Get("q"))
		reply(w, err, 200, map[string]any{"list": l, "connected": s.WA.On()})
	})
	rt.Handle("GET /api/v1/whatsapp/conversations/{id}", ActChats, func(w http.ResponseWriter, r *http.Request) {
		d, err := s.Get(r.Context(), actor(r).ID, r.PathValue("id"))
		reply(w, err, 200, d)
	})
	for _, op := range []struct {
		path string
		fn   func(*Service, *http.Request) error
	}{
		{"takeover", func(s *Service, r *http.Request) error { return s.Takeover(r.Context(), actor(r), r.PathValue("id")) }},
		{"release", func(s *Service, r *http.Request) error { return s.Release(r.Context(), actor(r), r.PathValue("id")) }},
		{"close", func(s *Service, r *http.Request) error { return s.Close(r.Context(), actor(r), r.PathValue("id")) }},
	} {
		rt.Handle("POST /api/v1/whatsapp/conversations/{id}/"+op.path, ActChats, func(w http.ResponseWriter, r *http.Request) {
			reply(w, op.fn(s, r), 200, ok)
		})
	}
	rt.Handle("POST /api/v1/whatsapp/conversations/{id}/send", ActChats, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Text string `json:"text"`
		}
		if err := httpx.Decode(r, &in); err != nil {
			httpx.Error(w, 400, err.Error())
			return
		}
		reply(w, s.Send(r.Context(), actor(r), r.PathValue("id"), in.Text), 200, ok)
	})

	// ── Meta ──
	// GET: أول ربط — Meta ترسل hub.verify_token ونرجّع hub.challenge إذا يطابق.
	rt.Handle("GET /api/v1/whatsapp/webhook", ActWebhook, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("hub.mode") != "subscribe" || !s.WA.VerifyToken(q.Get("hub.verify_token")) {
			httpx.Error(w, 403, "رمز التحقق غلط")
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, q.Get("hub.challenge"))
	})
	// POST: الوارد. بلا توقيع صحيح = 401 وما ينقرا شي.
	rt.Handle("POST /api/v1/whatsapp/webhook", ActWebhook, func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil || !s.WA.ValidSignature(body, r.Header.Get("X-Hub-Signature-256")) {
			httpx.Error(w, 401, "توقيع غلط")
			return
		}
		ins, err := ParseWebhook(body)
		if err != nil {
			httpx.Error(w, 400, "جسم مو مفهوم")
			return
		}
		reply(w, s.Receive(r.Context(), ins), 200, ok)
	})
}
