package handler

// ═══ 🏗️ مركز القيادة ← المشاريع والمقاولات — المعالجات ═══
// قراءة الطلب ← الخدمة ← الرد. الحارس (توكن مركز القيادة بس) بالراوتر: core.Rule.Check.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"staffmange-api/internal/errlog"
	"staffmange-api/internal/middleware"
	"staffmange-api/internal/service"
)

type PmHandler struct{ svc *service.PmService }

func NewPmHandler(svc *service.PmService) *PmHandler { return &PmHandler{svc: svc} }

// strictJSON يرفض أي حقل مو معروف — غلطة اسم حقل ما تمر بصمت.
func strictJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	d := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	d.DisallowUnknownFields()
	return d.Decode(dst)
}

func pmFail(w http.ResponseWriter, where string, err error) {
	var ue service.PmUserErr
	switch {
	case errors.Is(err, service.ErrPmNotFound):
		WriteError(w, http.StatusNotFound, "غير موجود")
	case errors.As(err, &ue):
		WriteError(w, http.StatusBadRequest, ue.Error())
	default:
		errlog.Err(fmt.Errorf("%s: %w", where, err))
		WriteError(w, http.StatusInternalServerError, "تعذر — جرّب مرة ثانية")
	}
}

func pmDecode[T any](w http.ResponseWriter, r *http.Request) (T, bool) {
	var in T
	if err := strictJSON(r, &in); err != nil {
		WriteError(w, http.StatusBadRequest, "بيانات غير صحيحة")
		return in, false
	}
	return in, true
}

type pmReason struct {
	Reason string `json:"reason"`
}

func (h *PmHandler) Portfolio(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Portfolio()
	if err != nil {
		pmFail(w, "pm.portfolio", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) Options(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Options()
	if err != nil {
		pmFail(w, "pm.options", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) Customers(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Customers(r.URL.Query().Get("q"))
	if err != nil {
		pmFail(w, "pm.customers", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) Get(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Get(r.PathValue("id"))
	if err != nil {
		pmFail(w, "pm.get", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func pmCreated(w http.ResponseWriter, where, id string, err error) {
	if err != nil {
		pmFail(w, where, err)
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]string{"id": id})
}

func pmDone(w http.ResponseWriter, where string, err error) {
	if err != nil {
		pmFail(w, where, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func pmMe(r *http.Request) string { return middleware.EmployeeIDFromContext(r) }

func (h *PmHandler) CreateProject(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmProjectInput](w, r); ok {
		id, err := h.svc.CreateProject(pmMe(r), in)
		pmCreated(w, "pm.project.create", id, err)
	}
}

func (h *PmHandler) UpdateProject(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmProjectInput](w, r); ok {
		pmDone(w, "pm.project.update", h.svc.UpdateProject(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *PmHandler) ArchiveProject(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.project.archive", h.svc.ArchiveProject(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *PmHandler) AddTask(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmTaskInput](w, r); ok {
		id, err := h.svc.AddTask(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.task.add", id, err)
	}
}

func (h *PmHandler) UpdateTask(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmTaskInput](w, r); ok {
		pmDone(w, "pm.task.update", h.svc.UpdateTask(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *PmHandler) ArchiveTask(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.task.archive", h.svc.ArchiveTask(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *PmHandler) AddBoq(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmBoqInput](w, r); ok {
		id, err := h.svc.AddBoq(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.boq.add", id, err)
	}
}

func (h *PmHandler) UpdateBoq(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmBoqInput](w, r); ok {
		pmDone(w, "pm.boq.update", h.svc.UpdateBoq(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *PmHandler) ArchiveBoq(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.boq.archive", h.svc.ArchiveBoq(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *PmHandler) AddCost(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmCostInput](w, r); ok {
		id, err := h.svc.AddCost(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.cost.add", id, err)
	}
}

func (h *PmHandler) VoidCost(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.cost.void", h.svc.VoidCost(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *PmHandler) AddBilling(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmBillingInput](w, r); ok {
		id, err := h.svc.AddBilling(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.billing.add", id, err)
	}
}

func (h *PmHandler) StepBilling(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmBillingStep](w, r); ok {
		pmDone(w, "pm.billing.step", h.svc.StepBilling(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *PmHandler) AddChange(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmChangeInput](w, r); ok {
		id, err := h.svc.AddChange(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.change.add", id, err)
	}
}

func (h *PmHandler) DecideChange(w http.ResponseWriter, r *http.Request) {
	in, ok := pmDecode[struct {
		Decision string `json:"decision"`
		Note     string `json:"note"`
	}](w, r)
	if ok {
		role := middleware.RoleFromContext(r)
		pmDone(w, "pm.change.decide", h.svc.DecideChange(pmMe(r), role, role == "OWNER", r.PathValue("id"), in.Decision, in.Note))
	}
}

func (h *PmHandler) AddRisk(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmRiskInput](w, r); ok {
		id, err := h.svc.AddRisk(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.risk.add", id, err)
	}
}

func (h *PmHandler) UpdateRisk(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmRiskInput](w, r); ok {
		pmDone(w, "pm.risk.update", h.svc.UpdateRisk(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *PmHandler) CloseRisk(w http.ResponseWriter, r *http.Request) {
	in, ok := pmDecode[struct {
		Note string `json:"note"`
	}](w, r)
	if ok {
		pmDone(w, "pm.risk.close", h.svc.CloseRisk(pmMe(r), r.PathValue("id"), in.Note))
	}
}

func (h *PmHandler) SaveLog(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmLogInput](w, r); ok {
		pmDone(w, "pm.log.save", h.svc.SaveLog(pmMe(r), r.PathValue("id"), in))
	}
}
