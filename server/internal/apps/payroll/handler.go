package payroll

import (
	"net/http"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
	"alamani/internal/platform/xlsx"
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
	type reasonIn struct {
		Reason string `json:"reason"`
	}

	// ── الموظف: «راتبي» ──
	rt.Handle("GET /api/v1/me/salary", ActMine, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Mine(r.Context(), actor(r))
		reply(w, err, 200, v)
	})
	rt.Handle("POST /api/v1/me/advances", ActMine, func(w http.ResponseWriter, r *http.Request) {
		var in AdvanceIn
		if decode(w, r, &in) {
			id, err := s.RequestAdvance(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("POST /api/v1/me/advances/{id}/withdraw", ActMine, func(w http.ResponseWriter, r *http.Request) {
		reply(w, s.WithdrawAdvance(r.Context(), actor(r), r.PathValue("id")), 200, ok)
	})

	rt.Handle("GET /api/v1/me/target", ActMine, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.MyTarget(r.Context(), actor(r), r.URL.Query().Get("month"))
		reply(w, err, 200, v)
	})
	rt.Handle("GET /api/v1/payroll/totals", ActTotals, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Totals(r.Context(), r.URL.Query().Get("month"))
		reply(w, err, 200, v)
	})

	// ── المالك ──
	rt.Handle("GET /api/v1/payroll/salaries", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Salaries(r.Context())
		list(w, err, v)
	})
	rt.Handle("GET /api/v1/payroll/salaries/{account}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.SalaryHistory(r.Context(), r.PathValue("account"))
		list(w, err, v)
	})
	rt.Handle("POST /api/v1/payroll/salaries/{account}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in SalaryIn
		if decode(w, r, &in) {
			reply(w, s.SetSalary(r.Context(), actor(r), r.PathValue("account"), in), 201, ok)
		}
	})
	rt.Handle("GET /api/v1/payroll/advances", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Advances(r.Context(), r.URL.Query().Get("status"))
		list(w, err, v)
	})
	rt.Handle("POST /api/v1/payroll/advances/{id}/decide", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in Decision
		if decode(w, r, &in) {
			reply(w, s.DecideAdvance(r.Context(), actor(r), r.PathValue("id"), in), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/payroll/adjustments", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in AdjustmentIn
		if decode(w, r, &in) {
			id, err := s.AddAdjustment(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("POST /api/v1/payroll/adjustments/{id}/void", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.VoidAdjustment(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("GET /api/v1/payroll/runs", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Runs(r.Context())
		list(w, err, v)
	})
	rt.Handle("GET /api/v1/payroll/runs/{month}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Month(r.Context(), r.PathValue("month"))
		reply(w, err, 200, v)
	})
	rt.Handle("POST /api/v1/payroll/runs/{month}/draft", ActManage, func(w http.ResponseWriter, r *http.Request) {
		reply(w, s.Draft(r.Context(), actor(r), r.PathValue("month")), 200, ok)
	})
	rt.Handle("POST /api/v1/payroll/runs/{month}/lock", ActManage, func(w http.ResponseWriter, r *http.Request) {
		reply(w, s.Lock(r.Context(), actor(r), r.PathValue("month")), 200, ok)
	})
	rt.Handle("GET /api/v1/payroll/runs/{month}/export", ActManage, func(w http.ResponseWriter, r *http.Request) {
		month := r.PathValue("month")
		sheets, err := s.Export(r.Context(), month)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", `attachment; filename="payroll-`+month+`.xlsx"`)
		w.Header().Set("Cache-Control", "no-store")
		if err := xlsx.Write(w, sheets...); err != nil {
			httpx.Fail(w, err)
		}
	})

	// ── المرحلة ب: التكاليف والأهداف، توزيع الفلوس، صافي الربح ──
	rt.Handle("GET /api/v1/payroll/config", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Config(r.Context())
		reply(w, err, 200, v)
	})
	rt.Handle("PUT /api/v1/payroll/margin", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			MarginPct float64 `json:"marginPct"`
		}
		if decode(w, r, &in) {
			reply(w, s.SetMargin(r.Context(), actor(r), in.MarginPct), 200, ok)
		}
	})
	rt.Handle("PUT /api/v1/payroll/split", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in SplitIn
		if decode(w, r, &in) {
			reply(w, s.SetSplit(r.Context(), actor(r), in), 200, ok)
		}
	})
	rt.Handle("GET /api/v1/payroll/targets", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Targets(r.Context(), r.URL.Query().Get("month"))
		reply(w, err, 200, v)
	})
	rt.Handle("PUT /api/v1/payroll/profiles/{account}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in ProfileIn
		if decode(w, r, &in) {
			reply(w, s.SetProfile(r.Context(), actor(r), r.PathValue("account"), in), 200, ok)
		}
	})
	rt.Handle("GET /api/v1/payroll/downtime", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Downtimes(r.Context())
		list(w, err, v)
	})
	rt.Handle("POST /api/v1/payroll/downtime", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			From   string `json:"from"`
			To     string `json:"to"`
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			id, err := s.AddDowntime(r.Context(), actor(r), in.From, in.To, in.Reason)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("POST /api/v1/payroll/downtime/{id}/stop", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in reasonIn
		if decode(w, r, &in) {
			reply(w, s.StopDowntime(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("GET /api/v1/payroll/fixed-costs", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.FixedCosts(r.Context())
		list(w, err, v)
	})
	rt.Handle("POST /api/v1/payroll/fixed-costs", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in FixedIn
		if decode(w, r, &in) {
			id, err := s.AddFixedCost(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("POST /api/v1/payroll/fixed-costs/{id}/stop", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Last string `json:"last"`
		}
		if decode(w, r, &in) {
			reply(w, s.StopFixedCost(r.Context(), actor(r), r.PathValue("id"), in.Last), 200, ok)
		}
	})
	rt.Handle("GET /api/v1/payroll/profit", ActManage, func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Profit(r.Context(), r.URL.Query().Get("month"))
		reply(w, err, 200, v)
	})
}
