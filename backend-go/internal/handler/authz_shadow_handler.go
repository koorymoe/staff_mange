package handler

import (
	"net/http"

	"staffmange-api/internal/middleware"
	"staffmange-api/internal/service"
)

// AuthzShadowHandler (المرحلة ١أ — 12-10) تقرير «صلاحيات المناصب» للمالك: لو انقلب مصدر
// الصلاحيات للمنصب والمنحة المباشرة (مثل v2)، منو يخسر شنو. قراءة بس، إلا «سدّ الفجوات».
type AuthzShadowHandler struct{ svc *service.AuthzShadowService }

func NewAuthzShadowHandler(svc *service.AuthzShadowService) *AuthzShadowHandler {
	return &AuthzShadowHandler{svc: svc}
}

// GET /api/permissions/positions-shadow
func (h *AuthzShadowHandler) Report(w http.ResponseWriter, r *http.Request) {
	rep, err := h.svc.Report()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, rep)
}

// POST /api/permissions/positions-shadow/reconcile — يضيف منحة لكل صلاحية حالية ما إلها مصدر.
func (h *AuthzShadowHandler) Reconcile(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.Reconcile(middleware.EmployeeIDFromContext(r))
	if err != nil {
		WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, res)
}
