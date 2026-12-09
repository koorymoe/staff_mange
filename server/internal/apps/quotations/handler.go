package quotations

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

	// ── العروض: الدخول بـcreate، والدرجة (عروضه/الكل) تفحصها الخدمة ──
	rt.Handle("GET /api/v1/quotations", ActCreate, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		off, _ := strconv.Atoi(q.Get("offset"))
		list, lv, err := s.List(r.Context(), actor(r), q.Get("status"), q.Get("q"), off)
		reply(w, err, 200, map[string]any{"list": list, "level": lv})
	})
	rt.Handle("GET /api/v1/quotations/{id}", ActCreate, func(w http.ResponseWriter, r *http.Request) {
		d, err := s.Get(r.Context(), actor(r), r.PathValue("id"))
		reply(w, err, 200, d)
	})
	rt.Handle("GET /api/v1/quotations/{id}/print/{n}", ActCreate, func(w http.ResponseWriter, r *http.Request) {
		n, _ := strconv.Atoi(r.PathValue("n"))
		p, err := s.Print(r.Context(), actor(r), r.PathValue("id"), n)
		reply(w, err, 200, p)
	})
	rt.Handle("GET /api/v1/quotations/terms", ActCreate, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.TermsList(r.Context(), false)
		reply(w, err, 200, list)
	})
	rt.Handle("POST /api/v1/quotations", ActCreate, func(w http.ResponseWriter, r *http.Request) {
		var in CreateIn
		if decode(w, r, &in) {
			id, code, err := s.Create(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]string{"id": id, "code": code})
		}
	})
	rt.Handle("PUT /api/v1/quotations/{id}/draft", ActCreate, func(w http.ResponseWriter, r *http.Request) {
		var in DraftIn
		if decode(w, r, &in) {
			reply(w, s.UpdateDraft(r.Context(), actor(r), r.PathValue("id"), in), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/quotations/{id}/issue", ActCreate, func(w http.ResponseWriter, r *http.Request) {
		res, err := s.Issue(r.Context(), actor(r), r.PathValue("id"))
		reply(w, err, 200, map[string]string{"result": res})
	})

	rt.Handle("PUT /api/v1/quotations/{id}/profile", ActCreate, func(w http.ResponseWriter, r *http.Request) {
		var in Profile
		if decode(w, r, &in) {
			reply(w, s.SaveProfile(r.Context(), actor(r), r.PathValue("id"), in), 200, ok)
		}
	})

	// ── بعد الإصدار: «عروضه» أو «الكل» ──
	rt.Handle("POST /api/v1/quotations/{id}/revise", ActCreate, func(w http.ResponseWriter, r *http.Request) {
		n, err := s.Revise(r.Context(), actor(r), r.PathValue("id"))
		reply(w, err, 200, map[string]int{"version": n})
	})
	rt.Handle("POST /api/v1/quotations/{id}/accept", ActCreate, func(w http.ResponseWriter, r *http.Request) {
		reply(w, s.Accept(r.Context(), actor(r), r.PathValue("id")), 200, ok)
	})
	rt.Handle("POST /api/v1/quotations/{id}/reject", ActCreate, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.Reject(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/quotations/{id}/withdraw", ActCreate, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.Withdraw(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/quotations/{id}/booking", ActCreate, func(w http.ResponseWriter, r *http.Request) {
		var in BookingIn
		if decode(w, r, &in) {
			c, err := s.ToBooking(r.Context(), actor(r), r.PathValue("id"), in)
			reply(w, err, 201, c)
		}
	})

	// ── الإعدادات وقوالب الشروط ──
	rt.Handle("GET /api/v1/quotations/settings", ActSettings, func(w http.ResponseWriter, r *http.Request) {
		c, err := s.Config(r.Context())
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		terms, err := s.TermsList(r.Context(), true)
		reply(w, err, 200, map[string]any{"config": c, "terms": terms})
	})
	rt.Handle("PUT /api/v1/quotations/settings", ActSettings, func(w http.ResponseWriter, r *http.Request) {
		var in Config
		if decode(w, r, &in) {
			reply(w, s.SetConfig(r.Context(), actor(r), in), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/quotations/settings/terms", ActSettings, func(w http.ResponseWriter, r *http.Request) {
		var in TermsIn
		if decode(w, r, &in) {
			id, err := s.SaveTerms(r.Context(), actor(r), "", in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("PUT /api/v1/quotations/settings/terms/{id}", ActSettings, func(w http.ResponseWriter, r *http.Request) {
		var in TermsIn
		if decode(w, r, &in) {
			_, err := s.SaveTerms(r.Context(), actor(r), r.PathValue("id"), in)
			reply(w, err, 200, ok)
		}
	})
	rt.Handle("POST /api/v1/quotations/settings/terms/{id}/stop", ActSettings, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.StopTerms(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
}
