package authz

import (
	"context"
	"net/http"

	"alamani/internal/core"
	"alamani/internal/platform/httpx"
)

type handler struct{ svc *Service }

func Mount(rt *core.Router, svc *Service) {
	// قواعد الكتالوج للقاعدة (C23/C39): استعلامات «منو ماسك الفعل» تطابق المحرك
	if svc.DB != nil {
		if err := svc.Engine.SyncRules(context.Background()); err != nil {
			panic("authz: كتابة قواعد الأفعال: " + err.Error())
		}
	}
	h := handler{svc}
	rt.Handle("GET /api/v1/me/capabilities", ActMine, h.mine)
	rt.Handle("GET /api/v1/authz/actions", ActInspect, h.actions)
	rt.Handle("GET /api/v1/authz/roles", ActInspect, h.roles)
	rt.Handle("POST /api/v1/authz/roles", ActManage, h.createRole)
	rt.Handle("POST /api/v1/authz/roles/{id}/active", ActManage, h.roleActive)
	rt.Handle("POST /api/v1/authz/roles/{id}/permissions", ActManage, h.setPermission)
	rt.Handle("POST /api/v1/authz/roles/{id}/window", ActManage, h.setWindow)
	rt.Handle("GET /api/v1/authz/position-roles", ActInspect, h.positionRoles)
	rt.Handle("POST /api/v1/authz/position-roles", ActManage, h.addPositionRole)
	rt.Handle("POST /api/v1/authz/position-roles/{id}/withdraw", ActManage, h.withdrawPositionRole)
	rt.Handle("GET /api/v1/authz/grants", ActInspect, h.grants)
	rt.Handle("POST /api/v1/authz/grants", ActManage, h.grant)
	rt.Handle("POST /api/v1/authz/grants/{id}/revoke", ActManage, h.revoke)
	rt.Handle("GET /api/v1/authz/accounts/{id}/capabilities", ActInspect, h.preview)
}

func by(r *http.Request) core.Actor { return core.ActorFrom(r.Context()) }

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

func (h handler) mine(w http.ResponseWriter, r *http.Request) {
	c, err := h.svc.Engine.Capabilities(r.Context(), by(r))
	reply(w, err, 200, c)
}

// actions الأفعال اللي تنحط بدور، ويا وصفها — شاشة بناء الأدوار تختار منها.
func (h handler) actions(w http.ResponseWriter, r *http.Request) {
	// مراجعة الهجوم C23: الشاشة لازم تعرف الفعل اللي يفتح الشركة كلها مهما كان النطاق (وسببه)، واللي بمنحة مباشرة بس
	type row struct {
		Code        string `json:"code"`
		Label       string `json:"label"`
		GlobalOnly  bool   `json:"globalOnly"`
		CompanyWide bool   `json:"companyWide"`
		Unscoped    string `json:"unscoped,omitempty"`
		DirectOnly  string `json:"directOnly,omitempty"`
	}
	out := []row{}
	for _, d := range core.Catalog() {
		if Grantable(string(d.Code)) {
			out = append(out, row{string(d.Code), d.LabelAr, d.GlobalOnly, CompanyWide(d), d.Unscoped, d.DirectOnly})
		}
	}
	httpx.JSON(w, 200, out)
}

func (h handler) roles(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Roles(r.Context())
	reply(w, err, 200, v)
}

func (h handler) createRole(w http.ResponseWriter, r *http.Request) {
	var in NewRole
	if body(w, r, &in) {
		id, err := h.svc.CreateRole(r.Context(), by(r), in)
		reply(w, err, 201, map[string]string{"id": id})
	}
}

func (h handler) roleActive(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Active bool `json:"active"`
	}
	if body(w, r, &in) {
		reply(w, h.svc.SetRoleActive(r.Context(), by(r), r.PathValue("id"), in.Active), 200, okBody)
	}
}

// setWindow {"window": {"from":"16:00","to":"24:00","days":[0,1,2,3,4]}} أو {"window": null} يشيلها.
func (h handler) setWindow(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Window *Window `json:"window"`
	}
	if body(w, r, &in) {
		reply(w, h.svc.SetRoleWindow(r.Context(), by(r), r.PathValue("id"), in.Window), 200, okBody)
	}
}

func (h handler) setPermission(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Action  string `json:"action"`
		Granted bool   `json:"granted"`
	}
	if body(w, r, &in) {
		reply(w, h.svc.SetPermission(r.Context(), by(r), r.PathValue("id"), in.Action, in.Granted), 200, okBody)
	}
}

func (h handler) positionRoles(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.PositionRoles(r.Context())
	reply(w, err, 200, v)
}

func (h handler) addPositionRole(w http.ResponseWriter, r *http.Request) {
	var in NewPositionRole
	if body(w, r, &in) {
		id, err := h.svc.AddPositionRole(r.Context(), by(r), in)
		reply(w, err, 201, map[string]string{"id": id})
	}
}

type reasonBody struct {
	Reason string `json:"reason"`
}

func (h handler) withdrawPositionRole(w http.ResponseWriter, r *http.Request) {
	var in reasonBody
	if body(w, r, &in) {
		reply(w, h.svc.WithdrawPositionRole(r.Context(), by(r), r.PathValue("id"), in.Reason), 200, okBody)
	}
}

func (h handler) grants(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Grants(r.Context())
	reply(w, err, 200, v)
}

func (h handler) grant(w http.ResponseWriter, r *http.Request) {
	var in NewGrant
	if body(w, r, &in) {
		id, err := h.svc.Grant(r.Context(), by(r), in)
		reply(w, err, 201, map[string]string{"id": id})
	}
}

func (h handler) revoke(w http.ResponseWriter, r *http.Request) {
	var in reasonBody
	if body(w, r, &in) {
		reply(w, h.svc.Revoke(r.Context(), by(r), r.PathValue("id"), in.Reason), 200, okBody)
	}
}

// preview معاينة: شنو يملك هذا الموظف اليوم (قبل/بعد ما تعيّنه أو تمنحه).
func (h handler) preview(w http.ResponseWriter, r *http.Request) {
	var kind string
	var owner bool
	if err := h.svc.DB.QueryRowContext(r.Context(), `SELECT kind, is_owner FROM accounts WHERE id = $1`, r.PathValue("id")).Scan(&kind, &owner); err != nil {
		httpx.Error(w, http.StatusNotFound, "الحساب مو موجود")
		return
	}
	c, err := h.svc.Engine.Capabilities(r.Context(), core.Actor{Kind: core.Kind(kind), ID: r.PathValue("id"), IsOwner: owner})
	reply(w, err, 200, c)
}
