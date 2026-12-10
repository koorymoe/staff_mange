package handler

import (
	"errors"
	"net/http"

	"staffmange-api/internal/middleware"
	"staffmange-api/internal/service"
)

// AuthzHandler (المرحلة ١أ — 12-10) تقرير «صلاحيات المناصب» للمالك: لو انقلب مصدر
// الصلاحيات للمنصب والمنحة المباشرة (مثل v2)، منو يخسر شنو. قراءة بس، إلا «سدّ الفجوات».
type AuthzHandler struct{ svc *service.AuthzService }

func NewAuthzHandler(svc *service.AuthzService) *AuthzHandler {
	return &AuthzHandler{svc: svc}
}

// GET /api/permissions/positions-shadow
func (h *AuthzHandler) Report(w http.ResponseWriter, r *http.Request) {
	rep, err := h.svc.Report()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, rep)
}

// POST /api/permissions/positions-shadow/reconcile — يضيف منحة لكل صلاحية حالية ما إلها مصدر.
func (h *AuthzHandler) Reconcile(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.Reconcile(middleware.EmployeeIDFromContext(r))
	if err != nil {
		WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

// ═══ المرحلة ١ج: الأدوار وأدوار المناصب والمنح المباشرة (للمالك) ═══

func (h *AuthzHandler) fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrAuthzNotFound):
		WriteError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, service.ErrAuthzInvalid):
		WriteError(w, http.StatusBadRequest, err.Error())
	default:
		WriteError(w, http.StatusInternalServerError, err.Error())
	}
}

// GET /api/permissions/v2/roles
func (h *AuthzHandler) Roles(w http.ResponseWriter, r *http.Request) {
	roles, err := h.svc.Roles()
	if err != nil {
		h.fail(w, err)
		return
	}
	org, err := h.svc.OrgOptions()
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"roles": roles, "org": org})
}

type roleBody struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions"`
}

// POST /api/permissions/v2/roles — وPUT /api/permissions/v2/roles/{id}
func (h *AuthzHandler) SaveRole(w http.ResponseWriter, r *http.Request) {
	var b roleBody
	if err := DecodeJSON(r, &b); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غير صالحة")
		return
	}
	id, err := h.svc.SaveRole(middleware.EmployeeIDFromContext(r), r.PathValue("id"), b.Name, b.Description, b.Permissions)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"id": id})
}

// POST /api/permissions/v2/roles/{id}/retire
func (h *AuthzHandler) RetireRole(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.RetireRole(middleware.EmployeeIDFromContext(r), r.PathValue("id")); err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// POST /api/permissions/v2/roles/{id}/positions
func (h *AuthzHandler) Attach(w http.ResponseWriter, r *http.Request) {
	var in service.AttachInput
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غير صالحة")
		return
	}
	in.RoleID = r.PathValue("id")
	id, err := h.svc.Attach(middleware.EmployeeIDFromContext(r), in)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"id": id})
}

type reasonBody struct {
	Reason string `json:"reason"`
}

// POST /api/permissions/v2/role-positions/{id}/end
func (h *AuthzHandler) Detach(w http.ResponseWriter, r *http.Request) {
	var b reasonBody
	if err := DecodeJSON(r, &b); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غير صالحة")
		return
	}
	if err := h.svc.Detach(middleware.EmployeeIDFromContext(r), r.PathValue("id"), b.Reason); err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// GET /api/permissions/v2/grants
func (h *AuthzHandler) Grants(w http.ResponseWriter, r *http.Request) {
	rows, err := h.svc.Grants()
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, rows)
}

// POST /api/permissions/v2/grants
func (h *AuthzHandler) Grant(w http.ResponseWriter, r *http.Request) {
	var in service.GrantInput
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غير صالحة")
		return
	}
	id, err := h.svc.Grant(middleware.EmployeeIDFromContext(r), in)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"id": id})
}

// POST /api/permissions/v2/grants/{id}/revoke
func (h *AuthzHandler) RevokeGrant(w http.ResponseWriter, r *http.Request) {
	var b reasonBody
	if err := DecodeJSON(r, &b); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غير صالحة")
		return
	}
	if err := h.svc.RevokeGrant(middleware.EmployeeIDFromContext(r), r.PathValue("id"), b.Reason); err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// POST /api/permissions/v2/grants/adopt-covered — المنح الي يغطيها المنصب: المنصب يصير مصدرها
func (h *AuthzHandler) AdoptCovered(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Reason string `json:"reason"`
	}
	if err := DecodeJSON(r, &in); err != nil {
		WriteError(w, http.StatusBadRequest, "طلب غير صالح")
		return
	}
	n, err := h.svc.AdoptCovered(middleware.EmployeeIDFromContext(r), in.Reason)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]int{"adopted": n})
}

// GET /api/permissions/v2/scope-report — (المرحلة ١د) منو راح ينحصر بوحدته لو تفعّل النطاق. قراءة بس.
func (h *AuthzHandler) ScopeReport(w http.ResponseWriter, r *http.Request) {
	rep, err := h.svc.ScopeReport()
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, rep)
}
