package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"staffmange-api/internal/authz"
	"strconv"

	"staffmange-api/internal/middleware"
	"staffmange-api/internal/model"
	"staffmange-api/internal/service"
)

type QuotationHandler struct {
	service *service.QuotationService
}

func NewQuotationHandler(s *service.QuotationService) *QuotationHandler {
	return &QuotationHandler{service: s}
}

// GET /api/quotations?search=...
func (h *QuotationHandler) List(w http.ResponseWriter, r *http.Request) {
	// ?page= — القائمة المقسّمة الخفيفة (بلا بنود ولا صور).
	if p := r.URL.Query().Get("page"); p != "" {
		page, _ := strconv.Atoi(p)
		if page < 1 {
			page = 1
		}
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		if limit < 1 || limit > 100 {
			limit = 50
		}
		res, err := h.service.ListPage(middleware.EmployeeIDFromContext(r), middleware.RoleFromContext(r), r.URL.Query().Get("search"), page, limit)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "تعذر جلب عروض الأسعار")
			return
		}
		WriteJSON(w, http.StatusOK, res)
		return
	}
	quotations, err := h.service.List(middleware.EmployeeIDFromContext(r), middleware.RoleFromContext(r), r.URL.Query().Get("search"))
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب عروض الأسعار")
		return
	}
	WriteJSON(w, http.StatusOK, quotations)
}

// GET /api/quotations/{id}
func (h *QuotationHandler) Get(w http.ResponseWriter, r *http.Request) {
	quotation, err := h.service.Get(r.PathValue("id"), middleware.EmployeeIDFromContext(r), middleware.RoleFromContext(r))
	if errors.Is(err, service.ErrQuotationHidden) {
		authz.Deny(w, r, authz.Quotations)
		return
	}
	if err != nil {
		WriteError(w, http.StatusNotFound, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, quotation)
}

// GET /api/quotation-by-project/{projectId} — عرض المشروع أو null
func (h *QuotationHandler) ByProject(w http.ResponseWriter, r *http.Request) {
	q, err := h.service.ByProject(r.PathValue("projectId"), middleware.EmployeeIDFromContext(r), middleware.RoleFromContext(r))
	if errors.Is(err, service.ErrQuotationHidden) {
		authz.Deny(w, r, authz.Quotations)
		return
	}
	if err != nil {
		WriteError(w, http.StatusNotFound, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, q)
}

// POST /api/quotations
func (h *QuotationHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req model.CreateQuotationRequest
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات الطلب غير صحيحة")
		return
	}
	quotation, err := h.service.Create(req, middleware.EmployeeIDFromContext(r), middleware.RoleFromContext(r))
	if errors.Is(err, service.ErrQuotationHidden) {
		authz.Deny(w, r, authz.Quotations)
		return
	}
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusCreated, quotation)
}

// PUT /api/quotations/{id}
func (h *QuotationHandler) Update(w http.ResponseWriter, r *http.Request) {
	var req model.UpdateQuotationRequest
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات الطلب غير صحيحة")
		return
	}
	quotation, err := h.service.Update(r.PathValue("id"), middleware.EmployeeIDFromContext(r), middleware.RoleFromContext(r), req)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, quotation)
}

// PUT /api/quotations/{id}/profile — (دازاي 11-30) بروشور عرض السعر الأولي
func (h *QuotationHandler) SaveProfile(w http.ResponseWriter, r *http.Request) {
	var body json.RawMessage
	if err := DecodeJSON(r, &body); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات الطلب غير صحيحة")
		return
	}
	if err := h.service.SaveProfile(r.PathValue("id"), middleware.EmployeeIDFromContext(r), middleware.RoleFromContext(r), body); err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// DELETE /api/quotations/{id}
func (h *QuotationHandler) Delete(w http.ResponseWriter, r *http.Request) {
	if err := h.service.Delete(r.PathValue("id")); err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// GET /api/quotations/{id}/versions — النسخ القديمة المؤرشفة
func (h *QuotationHandler) Versions(w http.ResponseWriter, r *http.Request) {
	// نفس حماية فتح العرض نفسه: الي ما يكدر يشوف العرض ما يشوف نسخه (فحص 10-11)
	if _, err := h.service.Get(r.PathValue("id"), middleware.EmployeeIDFromContext(r), middleware.RoleFromContext(r)); err != nil {
		if errors.Is(err, service.ErrQuotationHidden) {
			authz.Deny(w, r, authz.Quotations)
			return
		}
		WriteError(w, http.StatusNotFound, "عرض السعر غير موجود")
		return
	}
	rows, err := h.service.Versions(r.PathValue("id"))
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب النسخ القديمة")
		return
	}
	WriteJSON(w, http.StatusOK, rows)
}

// GET /api/projects/{projectId}/quotation-candidates?q= — بلاغ #33
func (h *QuotationHandler) LinkCandidates(w http.ResponseWriter, r *http.Request) {
	rows, err := h.service.LinkCandidates(r.PathValue("projectId"), r.URL.Query().Get("q"), middleware.EmployeeIDFromContext(r), middleware.RoleFromContext(r))
	if errors.Is(err, service.ErrQuotationHidden) {
		authz.Deny(w, r, authz.Quotations)
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر جلب العروض")
		return
	}
	WriteJSON(w, http.StatusOK, rows)
}

// POST /api/projects/{projectId}/link-quotation {quotationId}
func (h *QuotationHandler) LinkToProject(w http.ResponseWriter, r *http.Request) {
	var in struct {
		QuotationID string `json:"quotationId"`
	}
	if err := DecodeJSON(r, &in); err != nil || in.QuotationID == "" {
		WriteError(w, http.StatusBadRequest, "اختار العرض")
		return
	}
	q, err := h.service.LinkToProject(r.PathValue("projectId"), in.QuotationID, middleware.EmployeeIDFromContext(r), middleware.RoleFromContext(r))
	if errors.Is(err, service.ErrQuotationHidden) {
		authz.Deny(w, r, authz.Quotations)
		return
	}
	if errors.Is(err, service.ErrLinkTaken) {
		WriteError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "تعذر الربط")
		return
	}
	WriteJSON(w, http.StatusOK, q)
}
