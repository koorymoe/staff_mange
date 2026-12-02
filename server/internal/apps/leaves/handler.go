package leaves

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

	// ── الموظف (من «دوامي» — ٦.١) ──
	rt.Handle("GET /api/v1/me/leaves", ActMine, func(w http.ResponseWriter, r *http.Request) {
		m, err := s.Mine(r.Context(), actor(r).ID)
		reply(w, err, 200, m)
	})
	rt.Handle("POST /api/v1/me/leaves", ActMine, func(w http.ResponseWriter, r *http.Request) {
		var in RequestIn
		if decode(w, r, &in) {
			id, st, err := s.Request(r.Context(), actor(r), actor(r).ID, in)
			reply(w, err, 201, map[string]string{"id": id, "status": st})
		}
	})
	rt.Handle("POST /api/v1/me/leaves/{id}/withdraw", ActMine, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Note string `json:"note"`
		}
		if decode(w, r, &in) {
			reply(w, s.Withdraw(r.Context(), actor(r), r.PathValue("id"), in.Note), 200, ok)
		}
	})

	// ── المسؤول بنطاقه ──
	rt.Handle("GET /api/v1/leaves", ActView, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.Team(r.Context(), core.ScopeOf(r), actor(r).ID, r.URL.Query().Get("status"))
		reply(w, err, 200, list)
	})
	rt.Handle("GET /api/v1/leaves/for/types", ActRequestFor, func(w http.ResponseWriter, r *http.Request) {
		_ = core.ScopeOf(r) // الأنواع نفسها ما مربوطة بوحدة — النطاق ينفحص على الموظف وقت التقديم
		list, err := s.Types(r.Context(), false)
		reply(w, err, 200, list)
	})
	rt.Handle("POST /api/v1/leaves/for/{account}", ActRequestFor, func(w http.ResponseWriter, r *http.Request) {
		sc := core.ScopeOf(r)
		var in RequestIn
		if !decode(w, r, &in) {
			return
		}
		acc := r.PathValue("account")
		if acc == actor(r).ID {
			httpx.Error(w, 400, "إجازتك إنت تقدمها من «دوامي»")
			return
		}
		if err := s.CoversEmployee(r.Context(), sc, acc); err != nil {
			httpx.Fail(w, err)
			return
		}
		id, st, err := s.Request(r.Context(), actor(r), acc, in)
		reply(w, err, 201, map[string]string{"id": id, "status": st})
	})

	// ── الإدارة (الشركة كلها) ──
	rt.Handle("GET /api/v1/leaves/types", ActManage, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.Types(r.Context(), true)
		if err != nil {
			httpx.Fail(w, err)
			return
		}
		paths, err := s.WF.PathsFor(r.Context(), Flow)
		reply(w, err, 200, map[string]any{"types": list, "paths": paths, "ruleKeys": RuleKeys})
	})
	rt.Handle("POST /api/v1/leaves/types", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in TypeIn
		if decode(w, r, &in) {
			id, err := s.CreateType(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("PUT /api/v1/leaves/types/{id}", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in TypeIn
		if decode(w, r, &in) {
			reply(w, s.UpdateType(r.Context(), actor(r), r.PathValue("id"), in), 200, ok)
		}
	})
	rt.Handle("POST /api/v1/leaves/types/{id}/active", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Active bool   `json:"active"`
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.SetTypeActive(r.Context(), actor(r), r.PathValue("id"), in.Active, in.Reason), 200, ok)
		}
	})
	rt.Handle("GET /api/v1/leaves/types/{id}/rules", ActManage, func(w http.ResponseWriter, r *http.Request) {
		list, err := s.Rules(r.Context(), r.PathValue("id"))
		reply(w, err, 200, list)
	})
	rt.Handle("POST /api/v1/leaves/types/{id}/rules", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in RuleIn
		if decode(w, r, &in) {
			id, err := s.AddRule(r.Context(), actor(r), r.PathValue("id"), in)
			reply(w, err, 201, map[string]string{"id": id})
		}
	})
	rt.Handle("POST /api/v1/leaves/rules/{id}/stop", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Reason string `json:"reason"`
		}
		if decode(w, r, &in) {
			reply(w, s.StopRule(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, ok)
		}
	})
	rt.Handle("GET /api/v1/leaves/balances", ActManage, func(w http.ResponseWriter, r *http.Request) {
		year, err := strconv.Atoi(r.URL.Query().Get("year"))
		if err != nil {
			year = s.today().Year()
		}
		list, err := s.Balances(r.Context(), year)
		reply(w, err, 200, list)
	})
	rt.Handle("POST /api/v1/leaves/balances", ActManage, func(w http.ResponseWriter, r *http.Request) {
		var in BalanceIn
		if decode(w, r, &in) {
			n, err := s.AddBalance(r.Context(), actor(r), in)
			reply(w, err, 201, map[string]int{"rows": n})
		}
	})
}
