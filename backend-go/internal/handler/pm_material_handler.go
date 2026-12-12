package handler

// ═══ 📦 مركز القيادة ← طلبات المواد من الموقع للمخزن (الموجة الثانية ٣١) ═══

import (
	"net/http"

	"staffmange-api/internal/service"
)

func (h *PmHandler) MaterialRequests(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.MaterialRequests(r.PathValue("id"))
	if err != nil {
		pmFail(w, "pm.materials", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) AllMaterialRequests(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.MaterialRequests("")
	if err != nil {
		pmFail(w, "pm.materials.all", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) MaterialCatalog(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.MaterialCatalog()
	if err != nil {
		pmFail(w, "pm.materials.catalog", err)
		return
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h *PmHandler) AddMaterialRequest(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmMaterialRequestInput](w, r); ok {
		id, err := h.svc.AddMaterialRequest(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.material.request", id, err)
	}
}

func (h *PmHandler) DecideMaterialRequest(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmMaterialDecision](w, r); ok {
		pmDone(w, "pm.material.decide", h.svc.DecideMaterialRequest(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *PmHandler) IssueMaterials(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmMaterialIssueInput](w, r); ok {
		id, err := h.svc.IssueMaterials(pmMe(r), r.PathValue("id"), in)
		pmCreated(w, "pm.material.issue", id, err)
	}
}

func (h *PmHandler) ReceiveMaterials(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[service.PmMaterialReceipt](w, r); ok {
		pmDone(w, "pm.material.receive", h.svc.ReceiveMaterials(pmMe(r), r.PathValue("id"), in))
	}
}

func (h *PmHandler) VoidMaterialIssue(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.material.issue_void", h.svc.VoidMaterialIssue(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *PmHandler) CancelMaterialRequest(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.material.cancel", h.svc.CancelMaterialRequest(pmMe(r), r.PathValue("id"), in.Reason))
	}
}

func (h *PmHandler) CloseMaterialRequest(w http.ResponseWriter, r *http.Request) {
	if in, ok := pmDecode[pmReason](w, r); ok {
		pmDone(w, "pm.material.close", h.svc.CloseMaterialRequest(pmMe(r), r.PathValue("id"), in.Reason))
	}
}
