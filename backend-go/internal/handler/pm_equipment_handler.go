package handler

// ═══ 🚜 مركز القيادة ← سجل المعدات والآليات (الموجة الثانية ١٧) ═══

import (
	"net/http"

	"staffmange-api/internal/service"
)

func (h *PmHandler) Equipment(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Equipment()
	if err != nil {
		pmFail(w, "pm.equipment", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) AddEquipment(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmEquipmentInput](w, r); ok {
		id, err := h.svc.AddEquipment(pmMe(r), in)
		pmCreated(w, "pm.equipment.add", id, err)
	}
}

func (h *PmHandler) UpdateEquipment(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmEquipmentInput](w, r); ok {
		pmDone(w, "pm.equipment.update", h.svc.UpdateEquipment(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *PmHandler) RetireEquipment(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.equipment.retire", h.svc.RetireEquipment(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *PmHandler) EquipmentHistory(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.EquipmentUses("", r.PathValue("id"))
	if err != nil {
		pmFail(w, "pm.equipment.history", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) ProjectEquipmentUses(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.EquipmentUses(r.PathValue("id"), "")
	if err != nil {
		pmFail(w, "pm.equipment.uses", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) AddEquipmentUse(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmEquipmentUseInput](w, r); ok {
		id, err := h.svc.AddEquipmentUse(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.equipment.use", id, err)
	}
}

func (h *PmHandler) VoidEquipmentUse(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.equipment.use.void", h.svc.VoidEquipmentUse(pmMe(r), r.PathValue("id"), in.Reason))
	}
}
