package org

import (
	"net/http"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

type handler struct{ svc *Service }

func Mount(rt *core.Router, svc *Service) {
	h := handler{svc}
	rt.Handle("GET /api/v1/org/versions", ActView, h.versions)
	rt.Handle("POST /api/v1/org/versions", ActManage, h.createVersion)
	rt.Handle("POST /api/v1/org/versions/blueprint", ActManage, h.blueprint)
	rt.Handle("POST /api/v1/org/versions/{id}/activate", ActActivate, h.activate)
	rt.Handle("POST /api/v1/org/versions/{id}/discard", ActManage, h.discard)
	rt.Handle("GET /api/v1/org/tree", ActView, h.tree)
	rt.Handle("POST /api/v1/org/units", ActManage, h.createUnit)
	rt.Handle("PUT /api/v1/org/units/{id}", ActManage, h.updateUnit)
	rt.Handle("POST /api/v1/org/units/{id}/active", ActManage, h.unitActive)
	rt.Handle("GET /api/v1/org/position-kinds", ActView, h.kinds)
	rt.Handle("POST /api/v1/org/position-kinds", ActManage, h.createKind)
	rt.Handle("POST /api/v1/org/positions", ActManage, h.createPosition)
	rt.Handle("PUT /api/v1/org/positions/{id}", ActManage, h.updatePosition)
	rt.Handle("POST /api/v1/org/positions/{id}/active", ActManage, h.positionActive)
	rt.Handle("GET /api/v1/org/positions/{id}/assignments", ActHistory, h.history)
	rt.Handle("POST /api/v1/org/assignments", ActAssign, h.assign)
	rt.Handle("POST /api/v1/org/assignments/{id}/end", ActAssign, h.end)
	rt.Handle("POST /api/v1/org/assignments/{id}/cancel", ActAssign, h.cancel)
	rt.Handle("GET /api/v1/me/positions", ActMine, h.mine)
}

func actor(r *http.Request) core.Actor { return core.ActorFrom(r.Context()) }

// body يقرا الجسم، ولو غلط يرد ويرجع false.
func body(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := httpx.Decode(r, dst); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return false
	}
	return true
}

func reply(w http.ResponseWriter, err error, status int, v any) {
	if err != nil {
		httpx.Fail(w, err)
		return
	}
	httpx.JSON(w, status, v)
}

var okBody = map[string]bool{"ok": true}

func (h handler) versions(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Versions(r.Context())
	reply(w, err, 200, v)
}

func (h handler) createVersion(w http.ResponseWriter, r *http.Request) {
	var in NewVersion
	if body(w, r, &in) {
		v, err := h.svc.CreateVersion(r.Context(), actor(r), in)
		reply(w, err, 201, v)
	}
}

func (h handler) activate(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.Activate(r.Context(), actor(r), r.PathValue("id"))
	reply(w, err, 200, res)
}

func (h handler) tree(w http.ResponseWriter, r *http.Request) {
	root, v, err := h.svc.Tree(r.Context(), r.URL.Query().Get("version"))
	reply(w, err, 200, map[string]any{"version": v, "root": root})
}

func (h handler) createUnit(w http.ResponseWriter, r *http.Request) {
	var in NewUnit
	if body(w, r, &in) {
		id, err := h.svc.CreateUnit(r.Context(), actor(r), in)
		reply(w, err, 201, map[string]string{"id": id})
	}
}

func (h handler) updateUnit(w http.ResponseWriter, r *http.Request) {
	var in UnitUpdate
	if body(w, r, &in) {
		reply(w, h.svc.UpdateUnit(r.Context(), actor(r), r.PathValue("id"), in), 200, okBody)
	}
}

type activeBody struct {
	Active bool   `json:"active"`
	Reason string `json:"reason"`
}

func (h handler) unitActive(w http.ResponseWriter, r *http.Request) {
	var in activeBody
	if body(w, r, &in) {
		reply(w, h.svc.SetUnitActive(r.Context(), actor(r), r.PathValue("id"), in.Active, in.Reason), 200, okBody)
	}
}

func (h handler) kinds(w http.ResponseWriter, r *http.Request) {
	k, err := h.svc.Kinds(r.Context())
	reply(w, err, 200, k)
}

func (h handler) createKind(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code         string `json:"code"`
		NameAr       string `json:"nameAr"`
		IsLeadership bool   `json:"isLeadership"`
	}
	if body(w, r, &in) {
		reply(w, h.svc.CreateKind(r.Context(), actor(r), Kind{Code: in.Code, NameAr: in.NameAr, IsLeadership: in.IsLeadership}), 201, okBody)
	}
}

func (h handler) createPosition(w http.ResponseWriter, r *http.Request) {
	var in NewPosition
	if body(w, r, &in) {
		id, err := h.svc.CreatePosition(r.Context(), actor(r), in)
		reply(w, err, 201, map[string]string{"id": id})
	}
}

func (h handler) updatePosition(w http.ResponseWriter, r *http.Request) {
	var in PositionUpdate
	if body(w, r, &in) {
		reply(w, h.svc.UpdatePosition(r.Context(), actor(r), r.PathValue("id"), in), 200, okBody)
	}
}

func (h handler) positionActive(w http.ResponseWriter, r *http.Request) {
	var in activeBody
	if body(w, r, &in) {
		reply(w, h.svc.SetPositionActive(r.Context(), actor(r), r.PathValue("id"), in.Active, in.Reason), 200, okBody)
	}
}

func (h handler) history(w http.ResponseWriter, r *http.Request) {
	a, err := h.svc.PositionHistory(r.Context(), core.ScopeOf(r), actor(r).ID, r.PathValue("id"))
	reply(w, err, 200, a)
}

func (h handler) assign(w http.ResponseWriter, r *http.Request) {
	_ = core.ScopeOf(r) // النطاق والرتبة تنفحص بالخدمة (Guard.CanAssign) على وحدة المنصب نفسه
	var in NewAssignment
	if body(w, r, &in) {
		id, err := h.svc.Assign(r.Context(), actor(r), in)
		reply(w, err, 201, map[string]string{"id": id})
	}
}

func (h handler) end(w http.ResponseWriter, r *http.Request) {
	_ = core.ScopeOf(r) // النطاق والرتبة تنفحص بالخدمة (Guard.CanAssign) على وحدة المنصب نفسه
	var in struct {
		EndDate string `json:"endDate"`
	}
	if body(w, r, &in) {
		reply(w, h.svc.End(r.Context(), actor(r), r.PathValue("id"), in.EndDate), 200, okBody)
	}
}

func (h handler) cancel(w http.ResponseWriter, r *http.Request) {
	_ = core.ScopeOf(r) // النطاق والرتبة تنفحص بالخدمة (Guard.CanAssign) على وحدة المنصب نفسه
	var in struct {
		Reason string `json:"reason"`
	}
	if body(w, r, &in) {
		reply(w, h.svc.Cancel(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, okBody)
	}
}

func (h handler) mine(w http.ResponseWriter, r *http.Request) {
	a, err := h.svc.Mine(r.Context(), actor(r).ID)
	reply(w, err, 200, a)
}

// blueprint مسودة بالهيكل الجديد كامل (docs/STRUCTURE.md).
func (h handler) blueprint(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if body(w, r, &in) {
		res, err := h.svc.CreateFromBlueprint(r.Context(), actor(r), in.Name)
		reply(w, err, 201, res)
	}
}

func (h handler) discard(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Reason string `json:"reason"`
	}
	if body(w, r, &in) {
		reply(w, h.svc.Discard(r.Context(), actor(r), r.PathValue("id"), in.Reason), 200, okBody)
	}
}
