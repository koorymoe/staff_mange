package handler

// ═══ 🔧 مركز القيادة ← صيانة المعدات والآليات (الموجة الثانية ٢٨) ═══

import (
	"net/http"

	"staffmange-api/internal/service"
)

func (h *PmHandler) Maintenance(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Maintenance()
	if err != nil {
		pmFail(w, "pm.maintenance", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) AddEquipmentPlan(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmEqPlanInput](w, r); ok {
		id, err := h.svc.AddEquipmentPlan(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.equipment.plan.add", id, err)
	}
}

func (h *PmHandler) RetireEquipmentPlan(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.equipment.plan.retire", h.svc.RetireEquipmentPlan(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *PmHandler) AddEquipmentService(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmEqServiceInput](w, r); ok {
		id, err := h.svc.AddEquipmentService(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.equipment.service.add", id, err)
	}
}

func (h *PmHandler) VoidEquipmentService(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.equipment.service.void", h.svc.VoidEquipmentService(pmMe(r), r.PathValue("id"), in.Reason))
	}
}
