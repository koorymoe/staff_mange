package projects

import (
	"io"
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
	filter := func(r *http.Request) Filter {
		q := r.URL.Query()
		st, _ := strconv.Atoi(q.Get("stage"))
		return Filter{Status: q.Get("status"), Stage: st, Q: q.Get("q"), Work: q.Get("work")}
	}
	upload := func(w http.ResponseWriter, r *http.Request, field string, fn func(name string, f io.Reader) error) {
		r.Body = http.MaxBytesReader(w, r.Body, 20<<20)
		f, hdr, err := r.FormFile(field)
		if err != nil {
			httpx.Error(w, 400, "الملف ناقص ("+field+")")
			return
		}
		defer f.Close()
		reply(w, fn(hdr.Filename, f), 200, ok)
	}

	// ── المشاريع (عضو: مشاريعه · رئيس/نائب: الكل) ──
	rt.Handle("GET /api/v1/projects", ActOwn, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.List(r.Context(), actor(r), filter(r), false)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		counts, err := s.StageCounts(r.Context(), actor(r))
		reply(w, err, 200, map[string]any{"list": list, "stages": counts, "all": s.Level(r.Context(), actor(r)) == LevelAll})
	})
	rt.Handle("POST /api/v1/projects", ActOwn, func(w http.ResponseWriter, r *http.Request) {
		var in CreateIn
		if decode(w, r, &in) {
			id, code, err := s.Create(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]string{"id": id, "code": code})
		}
	})
	rt.Handle("GET /api/v1/projects/options", ActOwn, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Options(r.Context(), actor(r), r.URL.Query().Get("project"))
		reply(w, err, 200, v)
	})
	rt.Handle("GET /api/v1/projects/inbox", ActOwn, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Inbox(r.Context())
		reply(w, err, 200, map[string]any{"list": v})
	})
	rt.Handle("POST /api/v1/projects/inbox/{booking}/receive", ActOwn, func(w http.ResponseWriter, r *http.Request) {
		var in ReceiveIn
		if decode(w, r, &in) {
			id, err := s.Receive(r.Context(), actor(r), r.PathValue("booking"), in)
			reply(w, err, 200, map[string]string{"id": id})
		}
	})
	rt.Handle("POST /api/v1/projects/{id}/media", ActOwn, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Notes string `json:"notes"`
		}
		if decode(w, r, &in) {
			reply(w, s.SendToMedia(r.Context(), actor(r), r.PathValue("id"), in.Notes), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/projects/{id}/advance", ActOwn, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.Advance(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/projects/{id}/work-type", ActOwn, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			WorkTypeID string `json:"workTypeId"`
		}
		if decode(w, r, &in) {
			reply(w, s.SetWorkType(r.Context(), actor(r), r.PathValue("id"), in.WorkTypeID), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/projects/{id}/back", ActOwn, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.Back(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	for _, a := range []string{"hold", "resume", "reject"} {
		rt.Handle("POST /api/v1/projects/{id}/"+a, ActOwn, func(w http.ResponseWriter, r *http.Request) {
			var in reasonIn
			if decode(w, r, &in) {
				reply(w, s.SetStatus(r.Context(), actor(r), r.PathValue("id"), a, in.Reason), 200, ok)
			}
		})
	}
	rt.Handle("PUT /api/v1/projects/{id}/owner", ActAll, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			AccountID string `json:"accountId"`
		}
		if decode(w, r, &in) {
			reply(w, s.Assign(r.Context(), actor(r), r.PathValue("id"), in.AccountID), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/projects/{id}/viewers", ActOwn, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			AccountID string `json:"accountId"`
			Active    bool   `json:"active"`
		}
		if decode(w, r, &in) {
			reply(w, s.SetViewer(r.Context(), actor(r), r.PathValue("id"), in.AccountID, in.Active), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/projects/{id}/quotation", ActOwn, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			QuotationID string `json:"quotationId"`
		}
		if decode(w, r, &in) {
			reply(w, s.LinkQuote(r.Context(), actor(r), r.PathValue("id"), in.QuotationID), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/projects/{id}/contract", ActOwn, func(w http.ResponseWriter, r *http.Request) {
		upload(w, r, "file", func(name string, f io.Reader) error {
			return s.SignContract(r.Context(), actor(r), r.PathValue("id"), name, f)
		})
	})
	rt.Handle("POST /api/v1/projects/{id}/contract-change", ActOwn, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Value  int64  `json:"value"`
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.ChangeContract(r.Context(), actor(r), r.PathValue("id"), in.Value, in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/projects/{id}/payments", ActOwn, func(w http.ResponseWriter, r *http.Request) {
		var in PaymentIn
		if decode(w, r, &in) {
			reply(w, s.AddPayment(r.Context(), actor(r), r.PathValue("id"), in), 201, ok)
		}
	})

	// ── المشاريع الموجّهة إلي (أي موظف — مشاريعه بس) ──
	rt.Handle("GET /api/v1/me/projects", ActAssigned, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.List(r.Context(), actor(r), filter(r), true)
		reply(w, err, 200, map[string]any{"list": v})
	})
	rt.Handle("GET /api/v1/me/projects/{id}", ActAssigned, func(w http.ResponseWriter, r *http.Request) {
		d, err := s.Get(r.Context(), actor(r), r.PathValue("id"))
		reply(w, err, 200, d)
	})
	rt.Handle("POST /api/v1/me/projects/{id}/photos", ActAssigned, func(w http.ResponseWriter, r *http.Request) {
		upload(w, r, "photo", func(name string, f io.Reader) error {
			return s.AddPhoto(r.Context(), actor(r), r.PathValue("id"), r.FormValue("caption"), name, f)
		})
	})
	rt.Handle("POST /api/v1/me/projects/{id}/reports", ActAssigned, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Kind string `json:"kind"`
			Body string `json:"body"`
		}
		if decode(w, r, &in) {
			reply(w, s.AddReport(r.Context(), actor(r), r.PathValue("id"), in.Kind, in.Body), 201, ok)
		}
	})
	rt.Handle("GET /api/v1/me/projects/{id}/photos/{photo}", ActAssigned, func(w http.ResponseWriter, r *http.Request) {
		id, err := s.PhotoFile(r.Context(), actor(r), r.PathValue("id"), r.PathValue("photo"))
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		s.Files.Serve(w, r, id, "projects")
	})
	rt.Handle("GET /api/v1/me/projects/{id}/contract", ActAssigned, func(w http.ResponseWriter, r *http.Request) {
		id, err := s.ContractFile(r.Context(), actor(r), r.PathValue("id"))
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		s.Files.Serve(w, r, id, "projects")
	})

	// ── ٤.٤ تأكيد الدفعات ──
	rt.Handle("GET /api/v1/projects/payments", ActPayments, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Payments(r.Context(), r.URL.Query().Get("all") != "1", r.URL.Query().Get("project"))
		reply(w, err, 200, map[string]any{"list": v})
	})
	// «💰 فلوس المشاريع» (نقل من القديم 12-10): كل مشروع بقيمة عقده والمؤكد واللي ينتظر التأكيد
	rt.Handle("GET /api/v1/projects/money", ActPayments, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Money(r.Context())
		reply(w, err, 200, map[string]any{"list": v})
	})
	rt.Handle("POST /api/v1/projects/payments/{id}/confirm", ActPayments, func(w http.ResponseWriter, r *http.Request) {
		reply(w, s.DecidePayment(r.Context(), actor(r), r.PathValue("id"), true, ""), 200, ok)
	})
	rt.Handle("POST /api/v1/projects/payments/{id}/cancel", ActPayments, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.DecidePayment(r.Context(), actor(r), r.PathValue("id"), false, in.Reason), 200, ok)
		}
	})

	// ── ٥.١ زيارات الكادر ──
	rt.Handle("POST /api/v1/projects/{id}/visits", ActOwn, func(w http.ResponseWriter, r *http.Request) {
		var in VisitIn
		if decode(w, r, &in) {
			id, err := s.RequestVisit(r.Context(), actor(r), r.PathValue("id"), in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	for _, a := range []string{"done", "cancel"} {
		rt.Handle("POST /api/v1/projects/visits/{id}/"+a, ActOwn, func(w http.ResponseWriter, r *http.Request) {
			var in reasonIn
			if decode(w, r, &in) {
				reply(w, s.CloseVisit(r.Context(), actor(r), r.PathValue("id"), a, in.Reason), 200, ok)
			}
		})
	}
	rt.Handle("GET /api/v1/projects/visits", ActCrew, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Visits(r.Context(), r.URL.Query().Get("which"))
		reply(w, err, 200, map[string]any{"list": v})
	})
	rt.Handle("GET /api/v1/projects/visits/{id}/crew-options", ActCrew, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.CrewOptions(r.Context(), r.PathValue("id"))
		reply(w, err, 200, map[string]any{"list": v})
	})
	rt.Handle("POST /api/v1/projects/visits/{id}/decide", ActCrew, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Approve bool     `json:"approve"`
			Crew    []string `json:"crew"`
			Reason  string   `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.DecideVisit(r.Context(), actor(r), r.PathValue("id"), in.Approve, in.Crew, in.Reason), 200, ok)
		}
	})

	// ── ٥.٢ المواد وكلفتها ──
	rt.Handle("GET /api/v1/me/projects/{id}/materials", ActAssigned, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Materials(r.Context(), actor(r), r.PathValue("id"))
		reply(w, err, 200, v)
	})

	// ── ٦ المتابعة والمراقبة (بلا نقاط) ──
	rt.Handle("GET /api/v1/projects/followup", ActMonitor, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Followup(r.Context(), actor(r), r.URL.Query().Get("stalled") == "1")
		reply(w, err, 200, map[string]any{"list": v})
	})
	rt.Handle("POST /api/v1/projects/{id}/deadline", ActMonitor, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Due  string `json:"due"`
			Note string `json:"note"`
		}
		if decode(w, r, &in) {
			reply(w, s.SetDeadline(r.Context(), actor(r), r.PathValue("id"), in.Due, in.Note), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/projects/{id}/escalate", ActMonitor, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.Escalate(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/projects/{id}/watch", ActMonitor, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			On bool `json:"on"`
		}
		if decode(w, r, &in) {
			reply(w, s.Watch(r.Context(), actor(r), r.PathValue("id"), in.On), 200, ok)
		}
	})

	// ── حدود المراحل وسبب التأخير ──
	rt.Handle("GET /api/v1/projects/stage-limits", ActSettings, func(w http.ResponseWriter, r *http.Request) {
		l, err := s.StageLimits(r.Context())
		reply(w, err, 200, map[string]any{"list": l})
	})
	rt.Handle("PUT /api/v1/projects/stage-limits", ActSettings, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Stage int  `json:"stage"`
			Days  *int `json:"days"`
		}
		if decode(w, r, &in) {
			reply(w, s.SetStageLimit(r.Context(), actor(r), in.Stage, in.Days), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/projects/{id}/delay-reason", ActOwn, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.DelayReason(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})

	// ── الإعدادات ──
	rt.Handle("GET /api/v1/projects/settings", ActSettings, func(w http.ResponseWriter, r *http.Request) {
		c, err := s.Config(r.Context())
		reply(w, err, 200, c)
	})
	rt.Handle("PUT /api/v1/projects/settings", ActSettings, func(w http.ResponseWriter, r *http.Request) {
		var c Config
		if decode(w, r, &c) {
			reply(w, s.SetConfig(r.Context(), actor(r), c), 200, ok)
		}
	})
}
