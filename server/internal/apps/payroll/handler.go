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
}
