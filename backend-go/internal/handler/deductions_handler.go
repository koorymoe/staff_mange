package handler

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"regexp"

	"staffmange-api/internal/middleware"
	"staffmange-api/internal/service"
)

// ═══ 📏 قواعد الخصم المرتّب (دازاي 12-12) ═══
type DeductionsHandler struct{ svc *service.DeductionService }

func NewDeductionsHandler(svc *service.DeductionService) *DeductionsHandler {
	return &DeductionsHandler{svc: svc}
}

var dedMonthRe = regexp.MustCompile(`^\d{4}-\d{2}$`)

func deductionActor(r *http.Request) service.DeductionActor {
	return service.DeductionActor{
		ID:        middleware.EmployeeIDFromContext(r),
		IsOwner:   middleware.IsOwner(r),
		IsAdmin:   middleware.RoleFromContext(r) == "ADMIN",
		IsMonitor: middleware.IsMonitor(r),
	}
}

func deductionOut[T any](w http.ResponseWriter, v T, err error) {
	if err != nil {
		log.Printf("deductions: %v", err)
		WriteError(w, http.StatusInternalServerError, "تعذر جلب البيانات")
		return
	}
	WriteJSON(w, http.StatusOK, v)
}

func deductionErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrDeductionNotFound), errors.Is(err, service.ErrDeductionNotYours):
		WriteError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, service.ErrDeductionClosed):
		WriteError(w, http.StatusConflict, err.Error())
	default:
		WriteError(w, http.StatusBadRequest, err.Error())
	}
}

func decodeOr400(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غير صحيحة")
		return false
	}
	return true
}

// GET /api/deductions/triggers
func (h *DeductionsHandler) Triggers(w http.ResponseWriter, r *http.Request) {
	WriteJSON(w, http.StatusOK, service.DeductionTriggers)
}

// GET /api/deductions/rules
func (h *DeductionsHandler) Rules(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Rules()
	deductionOut(w, v, err)
}

// POST /api/deductions/rules
func (h *DeductionsHandler) CreateRule(w http.ResponseWriter, r *http.Request) {
	var in service.DeductionRuleInput
	if !decodeOr400(w, r, &in) {
		return
	}
	id, err := h.svc.CreateRule(middleware.EmployeeIDFromContext(r), in)
	if err != nil {
		deductionErr(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]string{"id": id})
}

// PUT /api/deductions/rules/{id}
func (h *DeductionsHandler) UpdateRule(w http.ResponseWriter, r *http.Request) {
	var in service.DeductionRuleInput
	if !decodeOr400(w, r, &in) {
		return
	}
	if err := h.svc.UpdateRule(r.PathValue("id"), in); err != nil {
		deductionErr(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// POST /api/deductions/rules/{id}/active {active}
func (h *DeductionsHandler) SetRuleActive(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Active bool `json:"active"`
	}
	if !decodeOr400(w, r, &in) {
		return
	}
	if err := h.svc.SetRuleActive(r.PathValue("id"), in.Active); err != nil {
		deductionErr(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// GET /api/deductions/settings
func (h *DeductionsHandler) Settings(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Settings()
	deductionOut(w, v, err)
}

// PUT /api/deductions/settings
func (h *DeductionsHandler) SaveSettings(w http.ResponseWriter, r *http.Request) {
	var in service.DeductionSettings
	if !decodeOr400(w, r, &in) {
		return
	}
	if err := h.svc.SaveSettings(middleware.EmployeeIDFromContext(r), in); err != nil {
		deductionErr(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// GET /api/deductions?status=&month=
func (h *DeductionsHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	st, m := q.Get("status"), q.Get("month")
	switch st {
	case "", "pending", "notified", "objected", "final", "rejected", "cancelled":
	default:
		WriteError(w, http.StatusBadRequest, "حالة غير معروفة")
		return
	}
	if m != "" && !dedMonthRe.MatchString(m) {
		WriteError(w, http.StatusBadRequest, "الشهر بصيغة YYYY-MM")
		return
	}
	v, err := h.svc.List(deductionActor(r), st, m)
	deductionOut(w, v, err)
}

// GET /api/deductions/sheet?month=YYYY-MM
func (h *DeductionsHandler) Sheet(w http.ResponseWriter, r *http.Request) {
	m := r.URL.Query().Get("month")
	if !dedMonthRe.MatchString(m) {
		WriteError(w, http.StatusBadRequest, "الشهر بصيغة YYYY-MM")
		return
	}
	v, err := h.svc.Sheet(m)
	deductionOut(w, v, err)
}

// GET /api/deductions/people
func (h *DeductionsHandler) People(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.People()
	deductionOut(w, v, err)
}

// POST /api/deductions — خصم يدوي بدليل.
func (h *DeductionsHandler) CreateManual(w http.ResponseWriter, r *http.Request) {
	var in struct {
		RuleID     string                      `json:"ruleId"`
		EmployeeID string                      `json:"employeeId"`
		Reason     string                      `json:"reason"`
		Evidence   []service.DeductionEvidence `json:"evidence"`
	}
	if !decodeOr400(w, r, &in) {
		return
	}
	id, err := h.svc.CreateManual(deductionActor(r), in.RuleID, in.EmployeeID, in.Reason, in.Evidence)
	if err != nil {
		deductionErr(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]string{"id": id})
}

// POST /api/deductions/run — يكشف القواعد المفعّلة هسه.
func (h *DeductionsHandler) Run(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Run()
	deductionOut(w, v, err)
}

// POST /api/deductions/{id}/decide {approve, note}
func (h *DeductionsHandler) Decide(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Approve bool   `json:"approve"`
		Note    string `json:"note"`
	}
	if !decodeOr400(w, r, &in) {
		return
	}
	if err := h.svc.Decide(deductionActor(r), r.PathValue("id"), in.Approve, in.Note); err != nil {
		deductionErr(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// POST /api/deductions/{id}/objection-decide {accept, note}
func (h *DeductionsHandler) DecideObjection(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Accept bool   `json:"accept"`
		Note   string `json:"note"`
	}
	if !decodeOr400(w, r, &in) {
		return
	}
	if err := h.svc.DecideObjection(deductionActor(r), r.PathValue("id"), in.Accept, in.Note); err != nil {
		deductionErr(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// POST /api/deductions/{id}/cancel {note}
func (h *DeductionsHandler) Cancel(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Note string `json:"note"`
	}
	if !decodeOr400(w, r, &in) {
		return
	}
	if err := h.svc.Cancel(deductionActor(r), r.PathValue("id"), in.Note); err != nil {
		deductionErr(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// GET /api/deductions/mine
func (h *DeductionsHandler) Mine(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Mine(middleware.EmployeeIDFromContext(r))
	deductionOut(w, v, err)
}

// POST /api/deductions/{id}/object {text}
func (h *DeductionsHandler) Object(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Text string `json:"text"`
	}
	if !decodeOr400(w, r, &in) {
		return
	}
	if err := h.svc.Object(middleware.EmployeeIDFromContext(r), r.PathValue("id"), in.Text); err != nil {
		deductionErr(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
