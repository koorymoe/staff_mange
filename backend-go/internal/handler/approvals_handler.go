package handler

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"staffmange-api/internal/middleware"
	"staffmange-api/internal/service"
)

// ═══ ✅ موافقاتي — محرّك الموافقات العام (المرحلة ٧ب — 12-12) ═══
type ApprovalsHandler struct{ svc *service.ApprovalService }

func NewApprovalsHandler(svc *service.ApprovalService) *ApprovalsHandler {
	return &ApprovalsHandler{svc: svc}
}

func approvalsList(w http.ResponseWriter, rows []service.ApprovalRequest, err error) {
	if err != nil {
		log.Printf("approvals list: %v", err)
		WriteError(w, http.StatusInternalServerError, "تعذر جلب الطلبات")
		return
	}
	WriteJSON(w, http.StatusOK, rows)
}

// GET /api/approvals/tasks — بانتظار قراري.
func (h *ApprovalsHandler) Tasks(w http.ResponseWriter, r *http.Request) {
	rows, err := h.svc.Tasks(middleware.EmployeeIDFromContext(r), middleware.IsOwner(r))
	approvalsList(w, rows, err)
}

// GET /api/approvals/mine — طلباتي.
func (h *ApprovalsHandler) Mine(w http.ResponseWriter, r *http.Request) {
	rows, err := h.svc.Mine(middleware.EmployeeIDFromContext(r))
	approvalsList(w, rows, err)
}

// GET /api/approvals?status= — الكل (للمالك والمدير).
func (h *ApprovalsHandler) All(w http.ResponseWriter, r *http.Request) {
	st := r.URL.Query().Get("status")
	switch st {
	case "", "pending", "approved", "rejected", "withdrawn":
	default:
		WriteError(w, http.StatusBadRequest, "حالة غير معروفة")
		return
	}
	rows, err := h.svc.All(st)
	approvalsList(w, rows, err)
}

// GET /api/approvals/flows — المسارات المربوطة بالمحرّك.
func (h *ApprovalsHandler) Flows(w http.ResponseWriter, r *http.Request) {
	type flow struct {
		Code  string `json:"code"`
		Label string `json:"label"`
	}
	out := []flow{}
	for _, f := range service.ApprovalFlowList() {
		out = append(out, flow{f.Code, f.LabelAr})
	}
	WriteJSON(w, http.StatusOK, out)
}

func approvalErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrApprovalNotFound), errors.Is(err, service.ErrApprovalNotYours):
		WriteError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, service.ErrApprovalClosed):
		WriteError(w, http.StatusConflict, err.Error())
	default:
		WriteError(w, http.StatusBadRequest, err.Error())
	}
}

// POST /api/approvals/{id}/decide {decision: approve|reject|raise, note}
func (h *ApprovalsHandler) Decide(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Decision string `json:"decision"`
		Note     string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غير صحيحة")
		return
	}
	if err := h.svc.Decide(middleware.EmployeeIDFromContext(r), middleware.IsOwner(r), r.PathValue("id"), in.Decision, in.Note); err != nil {
		approvalErr(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// POST /api/approvals/{id}/withdraw {note}
func (h *ApprovalsHandler) Withdraw(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Note string `json:"note"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	if err := h.svc.Withdraw(middleware.EmployeeIDFromContext(r), r.PathValue("id"), in.Note); err != nil {
		approvalErr(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
