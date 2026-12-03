package evaluation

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
	created := func(w http.ResponseWriter, id string, err error) { reply(w, err, 201, map[string]string{"id": id}) }
	type decideIn struct {
		Confirm bool   `json:"confirm"`
		Accept  bool   `json:"accept"`
		Note    string `json:"note"`
	}
	all := core.Scope{All: true}

	// ── الموظف ──
	rt.Handle("GET /api/v1/me/evaluation", ActMine, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Mine(r.Context(), actor(r))
		reply(w, err, 200, v)
	})
	rt.Handle("POST /api/v1/me/evaluation/bookings/{id}/rate", ActMine, func(w http.ResponseWriter, r *http.Request) {
		var in RateIn
		if decode(w, r, &in) {
			reply(w, s.RateBooking(r.Context(), actor(r), r.PathValue("id"), in), 201, ok)
		}
	})
	rt.Handle("POST /api/v1/me/evaluation/tasks/{id}/claim", ActMine, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Note string `json:"note"`
		}
		if decode(w, r, &in) {
			reply(w, s.ClaimTask(r.Context(), actor(r), r.PathValue("id"), in.Note), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/me/evaluation/report", ActMine, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Body string `json:"body"`
		}
		if decode(w, r, &in) {
			id, err := s.WriteReport(r.Context(), actor(r), in.Body)
			created(w, id, err)
		}
	})
	rt.Handle("POST /api/v1/me/evaluation/excuses", ActMine, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Day    string `json:"day"`
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			id, err := s.SubmitExcuse(r.Context(), actor(r), in.Day, in.Reason)
			created(w, id, err)
		}
	})
	rt.Handle("GET /api/v1/me/evaluation/people", ActMine, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.People(r.Context(), all, "")
		list(w, err, v)
	})
	rt.Handle("POST /api/v1/me/evaluation/problems", ActMine, func(w http.ResponseWriter, r *http.Request) {
		var in ProblemIn
		if decode(w, r, &in) {
			id, err := s.ReportProblem(r.Context(), actor(r), in)
			created(w, id, err)
		}
	})

	// ── المسؤول (نطاق وحداته) ──
	rt.Handle("GET /api/v1/evaluation/team/people", ActTeam, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.People(r.Context(), core.ScopeOf(r), actor(r).ID)
		list(w, err, v)
	})
	rt.Handle("POST /api/v1/evaluation/team/ratings", ActTeam, func(w http.ResponseWriter, r *http.Request) {
		var in RateIn
		if decode(w, r, &in) {
			reply(w, s.Rate(r.Context(), actor(r), core.ScopeOf(r), "manager", in), 201, ok)
		}
	})
	rt.Handle("GET /api/v1/evaluation/team/tasks", ActTeam, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.TeamTasks(r.Context(), core.ScopeOf(r), r.URL.Query().Get("status"))
		list(w, err, v)
	})
	rt.Handle("POST /api/v1/evaluation/team/tasks", ActTeam, func(w http.ResponseWriter, r *http.Request) {
		var in TaskIn
		if decode(w, r, &in) {
			id, err := s.AssignTask(r.Context(), actor(r), core.ScopeOf(r), in)
			created(w, id, err)
		}
	})
	rt.Handle("POST /api/v1/evaluation/team/tasks/{id}/confirm", ActTeam, func(w http.ResponseWriter, r *http.Request) {
		reply(w, s.ConfirmTask(r.Context(), actor(r), core.ScopeOf(r), r.PathValue("id")), 200, ok)
	})
	rt.Handle("POST /api/v1/evaluation/team/tasks/{id}/cancel", ActTeam, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.CancelTask(r.Context(), actor(r), core.ScopeOf(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("GET /api/v1/evaluation/team/reports", ActTeam, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.TeamReports(r.Context(), core.ScopeOf(r))
		list(w, err, v)
	})
	rt.Handle("POST /api/v1/evaluation/team/reports/{id}/rate", ActTeam, func(w http.ResponseWriter, r *http.Request) {
		var in RateIn
		if decode(w, r, &in) {
			reply(w, s.RateReport(r.Context(), actor(r), core.ScopeOf(r), r.PathValue("id"), in.Stars, in.Reason), 201, ok)
		}
	})
	rt.Handle("GET /api/v1/evaluation/team/excuses", ActTeam, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.TeamExcuses(r.Context(), core.ScopeOf(r))
		list(w, err, v)
	})
	rt.Handle("POST /api/v1/evaluation/team/excuses/{id}/decide", ActTeam, func(w http.ResponseWriter, r *http.Request) {
		var in decideIn
		if decode(w, r, &in) {
			reply(w, s.DecideExcuse(r.Context(), actor(r), core.ScopeOf(r), r.PathValue("id"), in.Accept, in.Note), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/evaluation/team/extra", ActTeam, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			AccountID string `json:"accountId"`
			Points    int    `json:"points"`
			Reason    string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.GrantExtra(r.Context(), actor(r), core.ScopeOf(r), in.AccountID, in.Points, in.Reason), 201, ok)
		}
	})

	// ── التأكيد (٠.٥) ──
	rt.Handle("GET /api/v1/evaluation/confirm", ActConfirm, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.ConfirmQueue(r.Context(), actor(r), core.ScopeOf(r))
		reply(w, err, 200, v)
	})
	rt.Handle("POST /api/v1/evaluation/confirm/ratings/{id}", ActConfirm, func(w http.ResponseWriter, r *http.Request) {
		var in decideIn
		if decode(w, r, &in) {
			reply(w, s.DecideRating(r.Context(), actor(r), core.ScopeOf(r), r.PathValue("id"), in.Confirm, in.Note), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/evaluation/confirm/problems/{id}", ActConfirm, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			AtFault string `json:"atFault"`
			Note    string `json:"note"`
		}
		if decode(w, r, &in) {
			reply(w, s.DecideProblem(r.Context(), actor(r), core.ScopeOf(r), r.PathValue("id"), in.AtFault, in.Note), 200, ok)
		}
	})

	// ── المراقب ──
	rt.Handle("GET /api/v1/evaluation/monitor/people", ActMonitor, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.People(r.Context(), all, actor(r).ID)
		list(w, err, v)
	})
	rt.Handle("POST /api/v1/evaluation/monitor/ratings", ActMonitor, func(w http.ResponseWriter, r *http.Request) {
		var in RateIn
		if decode(w, r, &in) {
			reply(w, s.Rate(r.Context(), actor(r), all, "monitor", in), 201, ok)
		}
	})

	// ── ٥.٦ الأوقات القياسية (المالك) ──
	rt.Handle("GET /api/v1/evaluation/standard-times", ActStandard, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.StandardTimes(r.Context())
		list(w, err, v)
	})
	rt.Handle("PUT /api/v1/evaluation/standard-times/{service}", ActStandard, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Minutes *int   `json:"minutes"`
			Reason  string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.SetStandard(r.Context(), actor(r), r.PathValue("service"), in.Minutes, in.Reason), 200, ok)
		}
	})

	// ── المرحلة ب: الحسبة ──
	rt.Handle("GET /api/v1/me/evaluation/score", ActMine, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.MyScore(r.Context(), actor(r), r.URL.Query().Get("month"))
		reply(w, err, 200, v)
	})
	rt.Handle("GET /api/v1/evaluation/results", ActView, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Results(r.Context(), actor(r), core.ScopeOf(r), r.URL.Query().Get("month"))
		list(w, err, v)
	})
	rt.Handle("GET /api/v1/evaluation/weights", ActWeights, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Weights(r.Context(), r.URL.Query().Get("month"))
		list(w, err, v)
	})
	rt.Handle("POST /api/v1/evaluation/weights/{group}", ActWeights, func(w http.ResponseWriter, r *http.Request) {
		var in WeightsIn
		if decode(w, r, &in) {
			reply(w, s.SetWeights(r.Context(), actor(r), r.PathValue("group"), in), 201, ok)
		}
	})
	rt.Handle("GET /api/v1/evaluation/members", ActWeights, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Members(r.Context())
		list(w, err, v)
	})
	rt.Handle("PUT /api/v1/evaluation/members/{account}", ActWeights, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Group string `json:"group"`
		}
		if decode(w, r, &in) {
			reply(w, s.SetMember(r.Context(), actor(r), r.PathValue("account"), in.Group), 200, ok)
		}
	})

	// ── المرحلة ج: الشهر والاعتراض ──
	rt.Handle("GET /api/v1/me/evaluation/month", ActMine, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.MonthInfo(r.Context(), r.URL.Query().Get("month"))
		reply(w, err, 200, v)
	})
	rt.Handle("GET /api/v1/me/evaluation/objections", ActMine, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.MyObjections(r.Context(), actor(r))
		list(w, err, v)
	})
	rt.Handle("POST /api/v1/me/evaluation/objections", ActMine, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Month  string `json:"month"`
			Item   string `json:"item"`
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			id, err := s.Object(r.Context(), actor(r), in.Month, in.Item, in.Reason)
			created(w, id, err)
		}
	})
	rt.Handle("POST /api/v1/evaluation/confirm/objections/{id}", ActConfirm, func(w http.ResponseWriter, r *http.Request) {
		var in decideIn
		if decode(w, r, &in) {
			reply(w, s.DecideObjection(r.Context(), actor(r), core.ScopeOf(r), r.PathValue("id"), in.Accept, in.Note), 200, ok)
		}
	})
}
